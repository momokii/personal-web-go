package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/template/html/v2"
	"github.com/momokii/personal-web-go/internal/handlers"
	"github.com/momokii/personal-web-go/pkg/github"
	"github.com/momokii/personal-web-go/pkg/lastfm"
	"github.com/momokii/personal-web-go/pkg/llm"
	"github.com/momokii/personal-web-go/pkg/medium"
	"github.com/momokii/personal-web-go/pkg/monitoring"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	_ "github.com/joho/godotenv/autoload"
)

const (
	botRateLimit  = 15
	botRateWindow = 5 * time.Minute
	// Global cap per Cloud Run instance protects the shared OpenCode Go
	// allowance even when many client IPs are involved. Cloud Run max instances
	// is set to 1 for this service so this is an effective service-wide cap.
	botGlobalRateLimit  = 30
	botGlobalRateWindow = time.Hour

	// OpenCode Go quota monitor: logs a warning when any allowance meter is at
	// or above this percentage so Cloud Logging can alert before exhaustion.
	opencodeQuotaWarnPercent   = 80
	opencodeQuotaCheckInterval = 15 * time.Minute

	// bodyLimit bounds request bodies (chat JSON payloads included).
	bodyLimit = 32 * 1024

	// shutdownGrace stays below Cloud Run's default 10s termination grace period.
	shutdownGrace = 8 * time.Second

	// contentSecurityPolicy allows self-hosted assets plus Medium cover images
	// served from their CDN and the Cloudflare Web Analytics beacon injected by
	// Cloudflare in production; everything else stays first-party.
	contentSecurityPolicy = "default-src 'self'; script-src 'self' https://static.cloudflareinsights.com; style-src 'self'; img-src 'self' data: https://cdn-images-1.medium.com; font-src 'self'; connect-src 'self' https://cloudflareinsights.com; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

// revised is the content revision date, overridable with
// -ldflags "-X main.revised=YYYY-MM-DD".
var revised = "2026-12-15"

// computeAssetVersion fingerprints the versioned public assets so HTML can
// bust browser caches whenever CSS or JS changes.
func computeAssetVersion(paths ...string) string {
	h := sha256.New()
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}

type quotaUsageProvider interface {
	Usage(ctx context.Context) (llm.Usage, error)
}

// checkOpenCodeQuota fetches the OpenCode Go usage meters and logs a warning
// line when rolling, weekly or monthly usage reaches the threshold. The line
// intentionally contains no secrets and is used by Cloud Logging alerts.
func checkOpenCodeQuota(ctx context.Context, provider quotaUsageProvider, threshold int) {
	if provider == nil {
		return
	}
	if threshold <= 0 {
		threshold = opencodeQuotaWarnPercent
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	usage, err := provider.Usage(checkCtx)
	if err != nil {
		log.Printf("opencode quota check failed: %v", err)
		return
	}
	if usage.Rolling.Percent >= threshold || usage.Weekly.Percent >= threshold || usage.Monthly.Percent >= threshold {
		log.Printf("opencode quota warning rolling=%d weekly=%d monthly=%d threshold=%d",
			usage.Rolling.Percent, usage.Weekly.Percent, usage.Monthly.Percent, threshold)
	}
}

// startOpenCodeQuotaMonitor checks the subscription allowance at startup and
// then periodically until ctx is cancelled.
func startOpenCodeQuotaMonitor(ctx context.Context, provider quotaUsageProvider, interval time.Duration, threshold int) {
	if provider == nil || interval <= 0 {
		return
	}
	go func() {
		checkOpenCodeQuota(ctx, provider, threshold)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				checkOpenCodeQuota(ctx, provider, threshold)
			}
		}
	}()
}

func botLimitReached(c *fiber.Ctx) error {
	return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
		"error":   true,
		"message": "rate limit exceeded, try again later",
	})
}

// newBotLimiter limits /api/bot requests per client IP (fixed window, in-memory
// per process).
func newBotLimiter(max int, window time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   window,
		KeyGenerator: func(c *fiber.Ctx) string { return c.IP() },
		LimitReached: botLimitReached,
	})
}

// newBotGlobalLimiter caps /api/bot across all client IPs for this process so
// rotating IPs cannot drain the shared AI allowance.
func newBotGlobalLimiter(max int, window time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   window,
		KeyGenerator: func(*fiber.Ctx) string { return "global" },
		LimitReached: botLimitReached,
	})
}

// allowedOrigins returns the comma-separated CORS allowlist. Production defaults
// to the public origins; development origins can be added with
// CORS_ALLOWED_ORIGINS (e.g. http://localhost:3002).
func allowedOrigins() string {
	if origins := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); origins != "" {
		return origins
	}
	return "https://kelanach.xyz,https://www.kelanach.xyz"
}

// trustedProxies lists proxy hops whose X-Forwarded-For header is trusted for
// c.IP(). Defaults cover Google Front End (Cloud Run) ranges plus local
// loopback; override with TRUSTED_PROXIES (comma-separated IPs or CIDRs).
func trustedProxies() []string {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if raw == "" {
		raw = "130.211.0.0/22,35.191.0.0/16,127.0.0.1,::1"
	}
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// metricsAddr is where the Prometheus exporter listens. It defaults to
// loopback so metrics are not exposed on LAN/Tailscale; set METRICS_ADDR
// (e.g. ":3001") inside a container network.
func metricsAddr() string {
	if addr := strings.TrimSpace(os.Getenv("METRICS_ADDR")); addr != "" {
		return addr
	}
	return "127.0.0.1:3001"
}

// githubTTLOverride reads an optional GITHUB_CACHE_TTL duration. Invalid or
// non-positive values are ignored so the client keeps its adaptive default
// (20 minutes with a token, 60 minutes without one).
func githubTTLOverride() time.Duration {
	raw := strings.TrimSpace(os.Getenv("GITHUB_CACHE_TTL"))
	if raw == "" {
		return 0
	}
	ttl, err := time.ParseDuration(raw)
	if err != nil || ttl <= 0 {
		return 0
	}
	return ttl
}

// newErrorHandler renders the HTML error page for pages and JSON for API routes.
func newErrorHandler(assetVer string) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError
		var fe *fiber.Error
		if errors.As(err, &fe) {
			code = fe.Code
		}
		message := err.Error()
		if code >= fiber.StatusInternalServerError {
			message = "Something went wrong while rendering this page."
		}
		if strings.HasPrefix(c.Path(), "/api/") {
			return c.Status(code).JSON(fiber.Map{
				"error":   true,
				"message": message,
			})
		}
		return c.Status(code).Render("error", fiber.Map{
			"Code":         code,
			"Message":      message,
			"AssetVersion": assetVer,
		})
	}
}

func main() {
	// Assistant LLM: OpenCode Go subscription (OpenAI-compatible endpoint).
	openCodeKey := os.Getenv("OPENCODE_API_KEY")
	if openCodeKey == "" {
		log.Fatal("Error: OPENCODE_API_KEY is required for the assistant")
	}
	chatClient := llm.NewOpenCode(openCodeKey, os.Getenv("OPENCODE_BASE_URL"), os.Getenv("OPENCODE_MODEL"))
	log.Println("Assistant client ready (OpenCode Go)")

	ctx, cancel := context.WithCancel(context.Background())
	startOpenCodeQuotaMonitor(ctx, chatClient, opencodeQuotaCheckInterval, opencodeQuotaWarnPercent)

	// lastfm client (never errors on missing creds; widget simply stays hidden)
	lastfmClient := lastfm.New(os.Getenv("LASTFM_API_KEY"), os.Getenv("LASTFM_USERNAME"))

	// medium client: 5s timeout, 10m cache, background refresh (never blocks a request).
	// Warm the cache once during startup so the very first page load already has posts
	// instead of showing the empty state while a background fetch is still in flight.
	mediumClient := medium.NewClient(medium.BASE_MEDIUM_URL, 5*time.Second, 10*time.Minute)
	if _, err := mediumClient.GetMediumProfileData("kelanach"); err != nil {
		log.Printf("medium warm-up failed: %v", err)
	}
	mediumClient.Refresh("kelanach")

	// github client: serial public metadata fetch with adaptive TTL and ETag
	// reuse; GITHUB_TOKEN stays server-side (read-only), never rendered or logged.
	githubClient := github.NewClient(github.Config{
		Username: strings.TrimSpace(os.Getenv("GITHUB_USERNAME")),
		Token:    strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		BaseURL:  strings.TrimSpace(os.Getenv("GITHUB_API_BASE")),
		TTL:      githubTTLOverride(),
	})
	githubClient.Refresh()
	log.Println("GitHub client ready")

	assetVer := computeAssetVersion("./web/public/css/site.css", "./web/public/js/site.js")

	// handler init
	dashboardHandler := handlers.NewDashboardHandler(
		chatClient,
		lastfmClient,
		mediumClient,
		githubClient,
		handlers.BuildInfo{Revised: revised, AssetVersion: assetVer},
	)

	// setup prometheus server
	promReg := prometheus.NewRegistry()
	promReg.MustRegister(collectors.NewGoCollector()) // golang monitoring metrics default using prometheus
	promMetrics := monitoring.PrometheusNewMetrics(promReg)

	// add golang version
	promMetrics.Info.WithLabelValues(runtime.Version()).Set(1)

	pMux := http.NewServeMux()
	promHandler := promhttp.HandlerFor(promReg, promhttp.HandlerOpts{})
	pMux.Handle("/metrics", promHandler)

	metricsServer := &http.Server{
		Addr:              metricsAddr(),
		Handler:           pMux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// setup fiber
	engine := html.New("./web/views", ".html")
	app := fiber.New(fiber.Config{
		Views:                   engine,
		BodyLimit:               bodyLimit,
		ReadTimeout:             10 * time.Second,
		WriteTimeout:            60 * time.Second,
		IdleTimeout:             60 * time.Second,
		EnableTrustedProxyCheck: true,
		TrustedProxies:          trustedProxies(),
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableIPValidation:      true,
		ErrorHandler:            newErrorHandler(assetVer),
	})

	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Content-Security-Policy", contentSecurityPolicy)
		switch path := c.Path(); {
		case path == "/assets/css/site.css" || path == "/assets/js/site.js":
			c.Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasPrefix(path, "/assets/"):
			c.Set("Cache-Control", "public, max-age=86400")
		default:
			c.Set("Cache-Control", "no-cache")
		}
		return c.Next()
	})
	app.Use(cors.New(cors.Config{
		AllowOrigins: allowedOrigins(),
		AllowMethods: "GET,POST,OPTIONS",
		AllowHeaders: "Content-Type",
		MaxAge:       600,
	}))
	app.Use(logger.New())
	app.Use(PromMiddleware(*promMetrics))
	app.Static("/assets", "./web/public")
	app.Get("/favicon.ico", func(c *fiber.Ctx) error {
		return c.SendFile("./web/public/images/favicon-32.png")
	})

	app.Get("/", dashboardHandler.DashboardView)
	app.Post("/api/bot",
		newBotLimiter(botRateLimit, botRateWindow),
		newBotGlobalLimiter(botGlobalRateLimit, botGlobalRateWindow),
		dashboardHandler.ChatBotMessages,
	)
	app.Get("/api/nowplaying", dashboardHandler.NowPlaying)
	app.Get("/api/github", dashboardHandler.GitHubSnapshot)
	app.Get("/health", dashboardHandler.Health)
	app.Get("/sitemap.xml", dashboardHandler.Sitemap)
	app.Get("/robots.txt", dashboardHandler.Robots)

	// setup paralel port for app and prometheus exporter
	// gracefull shutdown
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	signal.Notify(sig, syscall.SIGTERM)

	go func() {
		<-sig
		log.Println("Shutting down")
		cancel()
	}()

	// main service personal web
	go func() {
		log.Println("Starting app on port 3002")
		if err := app.Listen(":3002"); err != nil {
			log.Fatal("Error when running app, error: " + err.Error())
		}
	}()

	// prometheus exporter
	go func() {
		log.Println("Starting prometheus exporter on " + metricsServer.Addr)
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("Error when running prometheus exporter, error: " + err.Error())
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()

	if err := metricsServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("Error shutting down prometheus exporter: %v", err)
	}
	if err := app.ShutdownWithContext(shutdownCtx); err != nil {
		log.Fatal("Error when shutting down app, error: " + err.Error())
	}
	log.Println("App is down")
}

func PromMiddleware(reg monitoring.Metrics) fiber.Handler {
	return func(c *fiber.Ctx) error {
		now := time.Now()

		err := c.Next()

		respStatus := c.Response().StatusCode()
		duration := time.Since(now).Seconds()

		if err != nil {
			respStatus = fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				respStatus = e.Code
			}
		}

		// Use the matched route pattern rather than c.Path(): raw paths on 404s
		// would create unbounded Prometheus label cardinality. Unmatched requests
		// resolve to the middleware route ("/"); an empty path is bucketed.
		route := c.Route().Path
		if route == "" {
			route = "unmatched"
		}

		reg.Duration.WithLabelValues(strconv.Itoa(respStatus), c.Method(), route).Observe(duration)
		reg.RequestTotal.With(prometheus.Labels{"response_code": strconv.Itoa(respStatus), "method": c.Method()}).Inc()
		reg.DurationSummary.Observe(duration)

		return err
	}
}
