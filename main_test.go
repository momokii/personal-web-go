package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/momokii/personal-web-go/pkg/llm"
	"github.com/momokii/personal-web-go/pkg/monitoring"
	"github.com/prometheus/client_golang/prometheus"
)

func TestComputeAssetVersionChangesWithContent(t *testing.T) {
	dir := t.TempDir()
	css := filepath.Join(dir, "site.css")
	js := filepath.Join(dir, "site.js")
	if err := os.WriteFile(css, []byte("body{color:red}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(js, []byte("console.log(1)"), 0o600); err != nil {
		t.Fatal(err)
	}

	v1 := computeAssetVersion(css, js)
	if len(v1) != 10 {
		t.Fatalf("version length = %d, want 10", len(v1))
	}
	if v2 := computeAssetVersion(css, js); v2 != v1 {
		t.Fatalf("version is not deterministic: %s vs %s", v1, v2)
	}
	if err := os.WriteFile(css, []byte("body{color:blue}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v3 := computeAssetVersion(css, js); v3 == v1 {
		t.Fatalf("version did not change after CSS edit: %s", v3)
	}
	if v := computeAssetVersion(filepath.Join(dir, "missing.css")); len(v) != 10 {
		t.Fatalf("missing file should still hash to a 10-char value, got %q", v)
	}
}

func TestBotRateLimiter(t *testing.T) {
	app := fiber.New()
	app.Post("/api/bot", newBotLimiter(2, time.Minute), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})

	send := func() (int, string) {
		req := httptest.NewRequest(http.MethodPost, "/api/bot", strings.NewReader(`{"messages":[]}`))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	for i := 0; i < 2; i++ {
		if status, body := send(); status != http.StatusOK {
			t.Fatalf("request %d status = %d (%s), want 200", i+1, status, body)
		}
	}
	status, body := send()
	if status != http.StatusTooManyRequests {
		t.Fatalf("third request status = %d, want 429 (%s)", status, body)
	}
	var payload struct {
		Error bool `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil || !payload.Error {
		t.Fatalf("expected JSON error payload, got %q (err=%v)", body, err)
	}
}

func TestErrorHandlerReturnsJSONForAPI(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: newErrorHandler("testver")})
	app.Get("/api/too-large", func(c *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "request entity too large")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/too-large", nil)
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != fiber.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
	var payload struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !payload.Error || payload.Message != "request entity too large" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestAllowedOriginsDefaultAndEnv(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	got := allowedOrigins()
	if got != "https://kelanach.xyz,https://www.kelanach.xyz" {
		t.Fatalf("default allowedOrigins = %q", got)
	}
	if strings.Contains(got, "localhost") || strings.Contains(got, "127.0.0.1") {
		t.Fatalf("development origins must not be in the production default: %q", got)
	}
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://example.test")
	if got := allowedOrigins(); got != "https://example.test" {
		t.Fatalf("allowedOrigins from env = %q", got)
	}
}

func TestTrustedProxiesDefaultAndEnv(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	def := trustedProxies()
	joined := strings.Join(def, ",")
	for _, want := range []string{"130.211.0.0/22", "35.191.0.0/16", "127.0.0.1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("default trusted proxies missing %q: %v", want, def)
		}
	}
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.0/8 , 192.168.1.5 ")
	env := trustedProxies()
	if len(env) != 2 || env[0] != "10.0.0.0/8" || env[1] != "192.168.1.5" {
		t.Fatalf("trustedProxies from env = %v", env)
	}
}

func TestMetricsAddrDefaultAndEnv(t *testing.T) {
	t.Setenv("METRICS_ADDR", "")
	if got := metricsAddr(); got != "127.0.0.1:3001" {
		t.Fatalf("default metricsAddr = %q", got)
	}
	t.Setenv("METRICS_ADDR", ":3001")
	if got := metricsAddr(); got != ":3001" {
		t.Fatalf("metricsAddr from env = %q", got)
	}
}

func TestBotRateLimiterPerClientIPBehindTrustedProxy(t *testing.T) {
	app := fiber.New(fiber.Config{
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"0.0.0.0"}, // app.Test connects from 0.0.0.0
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableIPValidation:      true,
	})
	app.Post("/api/bot", newBotLimiter(1, time.Minute), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})

	hit := func(xff string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/bot", strings.NewReader(`{"messages":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", xff)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}

	if status := hit("203.0.113.7"); status != http.StatusOK {
		t.Fatalf("first request for client A = %d, want 200", status)
	}
	if status := hit("203.0.113.7"); status != http.StatusTooManyRequests {
		t.Fatalf("second request for client A = %d, want 429", status)
	}
	if status := hit("198.51.100.9"); status != http.StatusOK {
		t.Fatalf("first request for client B = %d, want 200 (limiter must use the forwarded client IP)", status)
	}
}

func TestBotRateLimiterIgnoresUntrustedProxyHeader(t *testing.T) {
	app := fiber.New(fiber.Config{
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"203.0.113.1"}, // app.Test peer 0.0.0.0 is not trusted
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableIPValidation:      true,
	})
	app.Post("/api/bot", newBotLimiter(1, time.Minute), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})

	hit := func(xff string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/bot", strings.NewReader(`{"messages":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", xff)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}

	if status := hit("203.0.113.7"); status != http.StatusOK {
		t.Fatalf("first request = %d, want 200", status)
	}
	if status := hit("198.51.100.9"); status != http.StatusTooManyRequests {
		t.Fatalf("untrusted XFF must be ignored: second request = %d, want 429", status)
	}
}

func TestPromMiddlewareBoundsRouteCardinality(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := monitoring.PrometheusNewMetrics(reg)

	app := fiber.New()
	app.Use(PromMiddleware(*m))
	app.Get("/", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/api/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	for _, target := range []string{"/", "/api/x", "/missing-one", "/missing-two"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test %s: %v", target, err)
		}
		res.Body.Close()
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	routes := map[string]bool{}
	for _, f := range families {
		if f.GetName() != "myapp_request_duration_seconds" {
			continue
		}
		for _, metric := range f.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "route" {
					routes[label.GetValue()] = true
				}
			}
		}
	}
	if routes["/missing-one"] || routes["/missing-two"] {
		t.Fatalf("unmatched paths leaked into route labels: %v", routes)
	}
	if !routes["/"] || !routes["/api/x"] {
		t.Fatalf("expected route labels for / and /api/x, got %v", routes)
	}
	if len(routes) != 2 {
		t.Fatalf("expected exactly 2 route labels, got %v", routes)
	}
}

func TestGitHubTTLOverride(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want time.Duration
	}{
		{"empty", "", 0},
		{"valid", "30m", 30 * time.Minute},
		{"trimmed", " 15m ", 15 * time.Minute},
		{"zero", "0s", 0},
		{"negative", "-5m", 0},
		{"invalid", "soon", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_CACHE_TTL", tc.raw)
			if got := githubTTLOverride(); got != tc.want {
				t.Errorf("githubTTLOverride(%q) = %s, want %s", tc.raw, got, tc.want)
			}
		})
	}
}

func TestBotGlobalLimiterCapsAcrossIPs(t *testing.T) {
	app := fiber.New(fiber.Config{
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"0.0.0.0"},
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableIPValidation:      true,
	})
	app.Post("/api/bot", newBotLimiter(5, time.Minute), newBotGlobalLimiter(2, time.Hour), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	hit := func(xff string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/bot", strings.NewReader(`{"messages":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", xff)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if status := hit("203.0.113.7"); status != http.StatusOK {
		t.Fatalf("first global request = %d, want 200", status)
	}
	if status := hit("198.51.100.9"); status != http.StatusOK {
		t.Fatalf("second global request = %d, want 200", status)
	}
	if status := hit("192.0.2.5"); status != http.StatusTooManyRequests {
		t.Fatalf("third global request from another IP = %d, want 429", status)
	}
	if status := hit("203.0.113.7"); status != http.StatusTooManyRequests {
		t.Fatalf("repeat request after global cap = %d, want 429", status)
	}
}

func TestBotPerIPLimiterBlocksBeforeGlobalBucket(t *testing.T) {
	app := fiber.New(fiber.Config{
		EnableTrustedProxyCheck: true,
		TrustedProxies:          []string{"0.0.0.0"},
		ProxyHeader:             fiber.HeaderXForwardedFor,
		EnableIPValidation:      true,
	})
	app.Post("/api/bot", newBotLimiter(1, time.Minute), newBotGlobalLimiter(2, time.Hour), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	hit := func(xff string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/bot", strings.NewReader(`{"messages":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", xff)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if status := hit("203.0.113.7"); status != http.StatusOK {
		t.Fatalf("first A = %d, want 200", status)
	}
	if status := hit("203.0.113.7"); status != http.StatusTooManyRequests {
		t.Fatalf("second A = %d, want 429 (per-IP)", status)
	}
	if status := hit("198.51.100.9"); status != http.StatusOK {
		t.Fatalf("first B = %d, want 200 (per-IP rejection must not spend global bucket)", status)
	}
	if status := hit("192.0.2.5"); status != http.StatusTooManyRequests {
		t.Fatalf("first C = %d, want 429 (global cap)", status)
	}
}

type stubUsageProvider struct {
	usage llm.Usage
	err   error
}

func (s stubUsageProvider) Usage(ctx context.Context) (llm.Usage, error) {
	return s.usage, s.err
}

func TestCheckOpenCodeQuotaLogsWarnings(t *testing.T) {
	tests := []struct {
		name      string
		usage     llm.Usage
		err       error
		wantWarn  bool
		wantError bool
	}{
		{
			name:     "below threshold",
			usage:    llm.Usage{Rolling: llm.UsageMeter{Percent: 8}, Weekly: llm.UsageMeter{Percent: 64}, Monthly: llm.UsageMeter{Percent: 32}},
			wantWarn: false,
		},
		{
			name:     "weekly reaches threshold",
			usage:    llm.Usage{Rolling: llm.UsageMeter{Percent: 8}, Weekly: llm.UsageMeter{Percent: 80}, Monthly: llm.UsageMeter{Percent: 32}},
			wantWarn: true,
		},
		{
			name:     "monthly exceeds threshold",
			usage:    llm.Usage{Rolling: llm.UsageMeter{Percent: 8}, Weekly: llm.UsageMeter{Percent: 10}, Monthly: llm.UsageMeter{Percent: 95}},
			wantWarn: true,
		},
		{
			name:      "upstream error",
			err:       errors.New("usage unavailable"),
			wantError: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := log.Writer()
			log.SetOutput(&buf)
			t.Cleanup(func() { log.SetOutput(prev) })

			checkOpenCodeQuota(context.Background(), stubUsageProvider{usage: tc.usage, err: tc.err}, opencodeQuotaWarnPercent)
			logged := buf.String()
			if gotWarn := strings.Contains(logged, "opencode quota warning"); gotWarn != tc.wantWarn {
				t.Fatalf("warning logged = %v, want %v (log=%q)", gotWarn, tc.wantWarn, logged)
			}
			if gotError := strings.Contains(logged, "opencode quota check failed"); gotError != tc.wantError {
				t.Fatalf("error logged = %v, want %v (log=%q)", gotError, tc.wantError, logged)
			}
		})
	}
}
