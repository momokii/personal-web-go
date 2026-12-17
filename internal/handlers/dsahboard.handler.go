package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/momokii/personal-web-go/pkg/github"
	"github.com/momokii/personal-web-go/pkg/lastfm"
	"github.com/momokii/personal-web-go/pkg/llm"
	"github.com/momokii/personal-web-go/pkg/medium"
	"github.com/momokii/personal-web-go/pkg/utils"
)

const (
	siteURL        = "https://kelanach.xyz"
	mediumUsername = "kelanach"
	maxMediumPosts = 6

	mediumImagePrefix = "https://cdn-images-1.medium.com/max/1024/"
	mediumThumbPrefix = "https://cdn-images-1.medium.com/v2/resize:fit:320/"

	maxClientMessages = 12
	maxMessageChars   = 2000
	maxTotalChars     = 8000
)

var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,80}$`)

// ChatClient is the chat completion backend used by the assistant.
type ChatClient interface {
	Chat(ctx context.Context, messages []llm.Message, sessionID string) (string, error)
}

// GitHubProvider exposes the cached GitHub snapshot used by the project cards
// and the explorer. Refresh runs in the background and never blocks a request.
type GitHubProvider interface {
	Cached() (github.Snapshot, bool)
	Refresh()
	Username() string
}

// BotMessage is one client-supplied chat message.
type BotMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type BotMessagesReq struct {
	Messages  []BotMessage `json:"messages"`
	SessionID string       `json:"session_id"`
}

// BuildInfo carries build facts rendered by the page templates.
type BuildInfo struct {
	Revised      string
	AssetVersion string
}

type dashboardHandler struct {
	chatClient ChatClient
	lastfm     *lastfm.Client
	medium     *medium.Client
	github     GitHubProvider
	build      BuildInfo
}

func NewDashboardHandler(
	chatClient ChatClient,
	lastfmClient *lastfm.Client,
	mediumClient *medium.Client,
	githubClient GitHubProvider,
	build BuildInfo,
) *dashboardHandler {
	return &dashboardHandler{
		chatClient: chatClient,
		lastfm:     lastfmClient,
		medium:     mediumClient,
		github:     githubClient,
		build:      build,
	}
}

// NowPlaying serves the normalized Last.fm state for the "Now Listening"
// widget. It always returns 200; the `state` field carries any degradation
// (e.g. "off" when unconfigured or upstream fails) so the client can hide the
// widget gracefully.
func (h *dashboardHandler) NowPlaying(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(h.lastfm.NowPlaying())
}

// githubSnapshot returns the cached GitHub snapshot (or the cold-cache empty
// payload) with a non-nil featured index for template lookups. It never
// touches the network.
func (h *dashboardHandler) githubSnapshot() github.Snapshot {
	gh := github.EmptySnapshot(h.github.Username())
	if snap, ok := h.github.Cached(); ok {
		gh = snap
	}
	if len(gh.Featured) > 0 {
		idx := make(map[string]github.Featured, len(gh.Featured))
		for _, f := range gh.Featured {
			idx[f.Slug] = f
		}
		gh.FeaturedBySlug = idx
	} else if gh.FeaturedBySlug == nil {
		gh.FeaturedBySlug = map[string]github.Featured{}
	}
	return gh
}

// DashboardView renders the single-page portfolio. Medium posts and the GitHub
// project snapshot are read from client caches so the page never blocks on
// upstream APIs; missing or stale caches are refreshed in the background.
func (h *dashboardHandler) DashboardView(c *fiber.Ctx) error {
	posts := []medium.Medium{}

	if res, ok := h.medium.Cached(); ok {
		if len(res.DataMedium) > maxMediumPosts {
			posts = res.DataMedium[:maxMediumPosts]
		} else {
			posts = res.DataMedium
		}
		posts = cleanLinks(posts)
	}
	h.medium.Refresh(mediumUsername)

	gh := h.githubSnapshot()
	h.github.Refresh()

	return c.Render("modern", fiber.Map{
		"Medium":       posts,
		"GitHub":       gh,
		"Revised":      h.build.Revised,
		"AssetVersion": h.build.AssetVersion,
	})
}

// GitHubSnapshot serves the cached GitHub metadata as JSON for the client-side
// explorer. Cold caches return 200 with the empty payload; the handler never
// triggers an upstream fetch or exposes credentials.
func (h *dashboardHandler) GitHubSnapshot(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(h.githubSnapshot())
}

// cleanLinks returns a copy of posts without Medium's RSS tracking query so the
// rendered links are canonical share URLs. It never mutates the cached slice.
func cleanLinks(posts []medium.Medium) []medium.Medium {
	out := make([]medium.Medium, 0, len(posts))
	for _, post := range posts {
		if i := strings.IndexByte(post.Link, '?'); i >= 0 {
			post.Link = post.Link[:i]
		}
		post.Image = mediumThumb(post.Image)
		out = append(out, post)
	}
	return out
}

// mediumThumb rewrites the cover image to a 320px-wide CDN variant (about 14 KB
// instead of about 76 KB at 1024px) so the writing cards stay light.
func mediumThumb(raw string) string {
	if strings.HasPrefix(raw, mediumImagePrefix) {
		return mediumThumbPrefix + strings.TrimPrefix(raw, mediumImagePrefix)
	}
	return raw
}

// Sitemap serves the single-URL sitemap for the home page.
func (h *dashboardHandler) Sitemap(c *fiber.Ctx) error {
	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url>
    <loc>%s/</loc>
    <lastmod>%s</lastmod>
  </url>
</urlset>
`, siteURL, h.build.Revised)

	c.Set(fiber.HeaderContentType, "application/xml; charset=utf-8")
	return c.SendString(body)
}

// Robots serves robots.txt and points crawlers at the sitemap.
func (h *dashboardHandler) Robots(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "text/plain; charset=utf-8")
	return c.SendString("User-agent: *\nAllow: /\n\nSitemap: " + siteURL + "/sitemap.xml\n")
}

// Health reports process liveness without touching external dependencies.
func (h *dashboardHandler) Health(c *fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok"})
}

func (h *dashboardHandler) ChatBotMessages(c *fiber.Ctx) error {
	req := new(BotMessagesReq)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   true,
			"message": "failed to parse request body",
		})
	}

	if len(req.Messages) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   true,
			"message": "messages are required",
		})
	}
	if len(req.Messages) > maxClientMessages {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   true,
			"message": "too many messages",
		})
	}

	// The system prompt always comes from the knowledge base; client-supplied
	// system or unknown roles are ignored so the assistant stays grounded.
	messages := []llm.Message{
		{Role: "system", Content: utils.BASE_KNOWLEDGE},
	}
	total := 0
	for _, m := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		if len(content) > maxMessageChars {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   true,
				"message": "message too long",
			})
		}
		total += len(content)
		if total > maxTotalChars {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   true,
				"message": "conversation too long",
			})
		}
		messages = append(messages, llm.Message{Role: role, Content: content})
	}
	if len(messages) == 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":   true,
			"message": "no user or assistant messages",
		})
	}

	sessionID := sanitizeSessionID(req.SessionID)

	reply, err := h.chatClient.Chat(c.UserContext(), messages, sessionID)
	if err != nil {
		log.Printf("assistant chat failed: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":   true,
			"message": "failed to get response from assistant",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"error":   false,
		"message": "success process messages",
		"data": fiber.Map{
			"content": reply,
		},
	})
}

// sanitizeSessionID keeps a valid client session id or generates a fresh one
// for the OpenCode Go x-opencode-session header.
func sanitizeSessionID(raw string) string {
	raw = strings.TrimSpace(raw)
	if sessionIDPattern.MatchString(raw) {
		return raw
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("web-%d", time.Now().UnixNano())
	}
	return "web-" + hex.EncodeToString(buf)
}
