# personal-web-go

Personal portfolio of **Kelana Chandra Helyandika** — served at [kelanach.xyz](https://kelanach.xyz).

Single-page "Working Drawings" portfolio: blueprint-style hero with an interactive system map,
an AI assistant grounded in a knowledge base, About with portrait and skills, a project sheet
grid, an interactive experience timeline, Medium writing cards, and contact details.

## Stack

- **Go 1.25** (`go.mod` directive), **Fiber v2.52.16**, `gofiber/template/html`; the Docker build uses Go **1.27.5**
- One process, two listeners: app on `:3002`, Prometheus exporter on `:3001`
- Frontend: vanilla CSS (`web/public/css/site.css`) and JS (`web/public/js/site.js`), self-hosted
  fonts (Archivo + Spline Sans Mono, WOFF2) — no CDN, no framework, no bundler
- Assistant LLM: **OpenCode Go** OpenAI-compatible endpoint, model `deepseek-v4.1-flash`
  (`pkg/llm`), system prompt/knowledge base in `pkg/utils/prompt.go`
- Medium posts: 5s timeout, 10 min TTL cache, background refresh (`pkg/medium`)
- Last.fm now-playing: 60s in-memory cache (`pkg/lastfm`)

## Routes

| Method | Path | Notes |
|---|---|---|
| GET | `/` | Single-page portfolio (Medium posts read from cache) |
| POST | `/api/bot` | Assistant chat: `{messages: [{role, content}], session_id?}` → `{error, message, data.content}` |
| GET | `/api/nowplaying` | Normalized Last.fm state (`active \| idle \| fallback \| off`) |
| GET | `/health` | Liveness probe: `{"status":"ok"}` (no external dependencies) |
| GET | `/sitemap.xml`, `/robots.txt` | SEO endpoints served by Go |
| GET | `/favicon.ico`, `/assets/*` | Static files from `web/public` only (templates are not public) |

## Environment (`.env` locally, never committed)

| Variable | Required | Purpose |
|---|---|---|
| `OPENCODE_API_KEY` | yes | OpenCode Go subscription key for the assistant |
| `OPENCODE_MODEL` | no | Defaults to `deepseek-v4.1-flash` |
| `OPENCODE_BASE_URL` | no | Defaults to `https://opencode.ai/inference/go/openai/v1/chat/completions` |
| `LASTFM_API_KEY`, `LASTFM_USERNAME` | no | Now-playing widget; stays hidden (`state:"off"`) without them |
| `CORS_ALLOWED_ORIGINS` | no | Comma-separated CORS allowlist; defaults to `https://kelanach.xyz`, `https://www.kelanach.xyz` (add dev origins locally) |
| `TRUSTED_PROXIES` | no | Comma-separated IPs/CIDRs whose `X-Forwarded-For` is trusted (`c.IP()`); defaults to Google Front End ranges `130.211.0.0/22`, `35.191.0.0/16` plus `127.0.0.1`, `::1` |
| `METRICS_ADDR` | no | Prometheus exporter bind address; defaults to `127.0.0.1:3001` (`compose.yaml` sets `:3001` for the Docker network) |

`.env` is loaded automatically in local dev via `github.com/joho/godotenv/autoload`.

## Commands

```bash
go run .                      # local server on :3002
go build ./... && go vet ./... && go test ./... -count=1
gofmt -l .
```

## Hardening

- `/api/bot` is rate limited per client IP: **15 requests / 5 minutes** (HTTP 429 JSON).
  Client IP comes from `X-Forwarded-For` only when the direct peer is in `TRUSTED_PROXIES`
  (Google Front End / Cloud Run ranges + loopback by default); otherwise the socket peer is used.
- Request bodies are capped at **32 KB** (`BodyLimit`); API routes return JSON errors
  (`429`, `413`, `400`, `500`) while pages render the HTML error page.
- Fiber timeouts: read 10s, write 60s, idle 60s; graceful shutdown uses an 8s budget.
  The metrics server binds loopback by default, has read/write/idle timeouts and is shut
  down gracefully.
- CSP: `default-src 'self'` with `img-src` limited to self + `https://cdn-images-1.medium.com`
  (Medium covers), no inline executable scripts or style attributes (the only inline
  `<script>` is the `application/ld+json` data block); `X-Content-Type-Options`,
  `Referrer-Policy`, `X-Frame-Options` on every response.
- CORS restricted to the allowlist above for `GET,POST,OPTIONS` with `Content-Type` only.
- The assistant prompt (`pkg/utils/prompt.go`) carries explicit grounding and
  prompt-injection guardrails, and `/api/bot` filters client roles to `user`/`assistant`,
  caps history (12 messages, 2000 chars each, 8000 total) and forwards a per-conversation
  `session_id` as `x-opencode-session`.
- Known deferred: `cloudbuild.yaml` stays outside the repo (deploy parameters live in GCP);
  Fiber v2 is deprecated upstream (v3 migration is a separate project).

## Tests

- `pkg/llm` — OpenCode Go client contract (headers, session header, user agent, errors, timeout)
- `internal/handlers` — rendered page invariants, sitemap/robots, chat validation, KB injection guard, session ids, Medium thumbnail rewrite
- `pkg/medium` — TTL cache, stale-on-error, coalesced background refresh, timeout
- `pkg/lastfm` — active/idle/fallback/off state machine, TTL cache, non-200 handling
- `pkg/utils` — knowledge base prompt facts and guardrails
- `main` — asset version hashing, per-IP rate limiter (trusted-proxy aware), bounded Prometheus
  route labels, API JSON error handler, CORS/trusted-proxy/metrics-address config

End-to-end (Playwright + axe-core) lives in `e2e/`:

```bash
cd e2e && npm install && npm test          # server must be running on :3002
E2E_URL=http://100.124.184.116:3002 npm test
```

It covers landmarks/content invariants, portrait and Medium thumbnails, timeline hover/
click/Escape, copy email, scrollspy, chat contract (stubbed), 320–2560 px layouts,
reduced motion, console errors and axe-core (desktop + mobile).

## Frontend notes

- CSS/JS URLs carry `?v=<sha256 prefix>` computed at startup (`computeAssetVersion`); HTML is
  `Cache-Control: no-cache`, versioned CSS/JS are immutable.
- Accessibility: skip link, labelled controls, `aria-live` chat log, keyboard-operable timeline
  with tooltips, `prefers-reduced-motion` support; verified with Playwright and axe-core.
- Deploy target: Cloud Run (`asia-southeast1`) behind Cloudflare; deploy config is managed
  outside this repository.
