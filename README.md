# personal-web-go

Personal portfolio of **Kelana Chandra Helyandika** — served at [kelanach.xyz](https://kelanach.xyz).

Single-page "Working Drawings" portfolio: blueprint-style hero with an interactive system map,
an AI assistant grounded in a knowledge base, About with portrait and skills, a live GitHub
overview with dynamically selected work, an interactive experience timeline, Medium writing
cards, and contact details.

## Stack

- **Go 1.25** (`go.mod` directive), **Fiber v2.52.16**, `gofiber/template/html`; the Docker build uses Go **1.27.5**
- One process, two listeners: app on `:3002`, Prometheus exporter on `:3001`
- Frontend: vanilla CSS (`web/public/css/site.css`) and JS (`web/public/js/site.js`), self-hosted
  fonts (Archivo + Spline Sans Mono, WOFF2) — no CDN, no framework, no bundler
- Assistant LLM: **OpenCode Go** OpenAI-compatible endpoint, model `deepseek-v4.1-flash`
  (`pkg/llm`, completion capped with `max_tokens=1024`), system prompt/knowledge base in
  `pkg/utils/prompt.go`
- Medium posts: 5s timeout, 10 min TTL cache, background refresh (`pkg/medium`); cache is warmed once during startup so the first page load already has posts
- GitHub metadata: serial public REST fetch with ETag revalidation, in-memory cache and
  stale-on-error (`pkg/github`); adaptive TTL 20 min with `GITHUB_TOKEN`, 60 min without
- Last.fm now-playing: 60s in-memory cache (`pkg/lastfm`)

## Routes

| Method | Path | Notes |
|---|---|---|
| GET | `/` | Single-page portfolio (Medium posts read from cache) |
| POST | `/api/bot` | Assistant chat: `{messages: [{role, content}], session_id?}` → `{error, message, data.content}` |
| GET | `/api/nowplaying` | Normalized Last.fm state (`active \| idle \| fallback \| off`) |
| GET | `/api/github` | Cached GitHub snapshot for the overview and selected work: `{username, fetched_at, profile, last_push, overview, selected}`; never triggers an upstream fetch |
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
| `GITHUB_USERNAME` | no | Public GitHub login to display; defaults to `momokii` |
| `GITHUB_TOKEN` | no | Read-only GitHub token, server-side only (never sent to the browser, logged or committed). Raises the limit from 60 to 5,000 requests/hour and uses the 20-minute TTL; without it the TTL is 60 minutes. Provision via Secret Manager in production |
| `GITHUB_API_BASE` | no | Defaults to `https://api.github.com` (tests/local proxies) |
| `GITHUB_CACHE_TTL` | no | Optional duration override (e.g. `30m`) for the adaptive cache TTL |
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

- `/api/bot` is rate limited per client IP: **15 requests / 5 minutes** (HTTP 429 JSON),
  plus a **global 30 requests / hour per process** cap to protect the shared OpenCode Go
  allowance from IP rotation. Cloud Run production runs with `--max-instances=1` so the
  global bucket, in-memory caches and upstream connections are not multiplied across
  instances (the process-local limiter still resets on cold start/replacement).
  Client IP comes from `X-Forwarded-For` only when the direct peer is in `TRUSTED_PROXIES`
  (Google Front End / Cloud Run ranges + loopback by default); otherwise the socket peer is used.
  See `docs/SECURITY-RATE-LIMIT-AUDIT.md` for live usage/quota findings and residual risks.
- Request bodies are capped at **32 KB** (`BodyLimit`); API routes return JSON errors
  (`429`, `413`, `400`, `500`) while pages render the HTML error page.
- Fiber timeouts: read 10s, write 60s, idle 60s; graceful shutdown uses an 8s budget.
  The metrics server binds loopback by default, has read/write/idle timeouts and is shut
  down gracefully.
- CSP: `default-src 'self'` with `img-src` limited to self + `https://cdn-images-1.medium.com`
  (Medium covers), `script-src` self + `https://static.cloudflareinsights.com` and
  `connect-src` self + `https://cloudflareinsights.com` for the Cloudflare Web Analytics
  beacon Cloudflare injects in production; no inline executable scripts or style attributes (the only inline
  `<script>` is the `application/ld+json` data block); `X-Content-Type-Options`,
  `Referrer-Policy`, `X-Frame-Options` on every response.
- CORS restricted to the allowlist above for `GET,POST,OPTIONS` with `Content-Type` only.
- The assistant prompt (`pkg/utils/prompt.go`) carries explicit grounding and
  prompt-injection guardrails, and `/api/bot` filters client roles to `user`/`assistant`,
  caps history (12 messages, 2000 chars each, 8000 total) and forwards a per-conversation
  `session_id` as `x-opencode-session`.
- GitHub client (`pkg/github`): serial requests with `Accept`, `X-GitHub-Api-Version`,
  `User-Agent` and optional `Authorization` headers; ETag/`If-None-Match` reuses cached
  bodies on 304; 403/429 honor `Retry-After`/`X-RateLimit-Reset` and serve the stale
  snapshot; generic failures back off 1 minute. `/api/github` serves only the cache and
  holds no secrets. The work sheet is server-rendered in two dynamic layers: (1) **GitHub
  overview** with account stats, a 12-month "latest push" repository pulse SVG plot and a
  language-mix SVG bar list derived from all public non-fork/non-archived repos; (2)
  **Selected work** — the top 6 eligible repos (non-fork/archived, not the profile repo or
  `personal-web-go`, description ≥20 chars) ranked by a deterministic 0–100 score (recency
  55, description clarity 20, homepage 8, license 7, stars 10; tie-break pushed_at then
  name). Language bytes, commit count and latest release are fetched only for those six
  repos (profile 1 + repos 1–3 + 6×3 calls). Cards render directly from GitHub data; cold
  cache degrades to a clear fallback with the GitHub profile link. Overview pulse columns,
  language-mix rows, and the selected-work score badge expose hover/focus popovers (month +
  repo names, language share + repo names, score breakdown) that are hoverable, Escape-
  dismissible, and hidden on coarse pointers/small viewports (labels stay in the DOM).
- Known deferred: `cloudbuild.yaml` stays outside the repo (deploy parameters live in GCP);
  Fiber v2 is deprecated upstream (v3 migration is a separate project).

## CI/CD & monitoring

- Cloud Build trigger `personal-web-go-trigger` (branch `prod`) builds the Dockerfile and
  deploys Cloud Run `personal-web`. Its inline config could not be updated through the
  Cloud Build trigger update API (INVALID_ARGUMENT), so the CI gates are enforced inside the
  Dockerfile stages: `go vet ./...`, `go test ./... -count=1`, and
  `govulncheck@v1.11.0 ./...` run in the build stage, and a Playwright + axe e2e stage runs
  against the freshly built server; the final stage depends on that e2e marker, so a
  failing gate blocks image creation/push/deploy. `cloudbuild.yaml` is committed as the
  reproducible build/push/deploy equivalent (tests run via Dockerfile).
- Cloud Run service `personal-web` is capped at `max-instances=1` (service-level) to keep
  the global AI limiter, caches and upstream connections bounded.
- Cloud Monitoring alerts (email channel `kelanachandra7@gmail.com`, policies in project
  `kelanach-sandbox-prjct-testing`): log-based metrics `personal_web_429`,
  `personal_web_5xx`, `personal_web_opencode_quota` → alert policies for 429 bursts, 5xx
  responses, and OpenCode quota warnings. The app checks `GET /inference/go/v1/usage` at
  startup and every 15 minutes and logs `opencode quota warning ...` when rolling, weekly
  or monthly usage reaches 80% (`opencodeQuotaWarnPercent`).
- `govulncheck ./...` (local run 2026-12-19): no callable vulnerabilities (one imported
  package/one module advisory not called by this code).

## Tests

- `pkg/llm` — OpenCode Go client contract (headers, session header, user agent, max_tokens cap, errors, timeout)
- `internal/handlers` — rendered page invariants, sitemap/robots, chat validation, KB injection guard, session ids, Medium thumbnail rewrite
- `pkg/medium` — TTL cache, stale-on-error, coalesced background refresh, timeout
- `pkg/github` — overview stats/month buckets/language mix, deterministic selected-work
  scoring and top-6 selection, detail fetch only for selected repos, request headers/serial
  behavior, ETag 304 reuse, pagination `Link`, 404/409 handling, adaptive TTL, rate-limit
  reset blocking, cold JSON contract, no token leakage
- `pkg/lastfm` — active/idle/fallback/off state machine, TTL cache, singleflight concurrent fetch coalescing, non-200 handling, API key log redaction
- `pkg/utils` — knowledge base prompt facts and guardrails
- `main` — asset version hashing, per-IP + global rate limiters (trusted-proxy aware), bounded Prometheus
  route labels, API JSON error handler, CORS/trusted-proxy/metrics-address config

End-to-end (Playwright + axe-core) lives in `e2e/`:

```bash
cd e2e && npm install && npm test          # server must be running on :3002
E2E_URL=http://100.124.184.116:3002 npm test
```

It covers landmarks/content invariants, portrait and Medium thumbnails, timeline hover/
click/Escape, copy email, scrollspy, chat contract (stubbed), the GitHub overview charts and
SSR selected-work cards (or the cold fallback), hover/focus popovers for pulse months,
language mix and score breakdown (including keyboard focus + Escape), 320–2560 px layouts,
reduced motion, console errors and axe-core (desktop + mobile).

## Frontend notes

- CSS/JS URLs carry `?v=<sha256 prefix>` computed at startup (`computeAssetVersion`); HTML is
  `Cache-Control: no-cache`, versioned CSS/JS are immutable.
- Accessibility: skip link, labelled controls, `aria-live` chat log, keyboard-operable timeline
  with tooltips, SSR charts with text alternatives and `aria-hidden` decorative SVGs, dynamic
  drawing-plate cards with SVG language bars (no inline styles, CSP-safe), and
  `prefers-reduced-motion` support; verified with Playwright and axe-core.
- Deploy target: Cloud Run (`asia-southeast1`) behind Cloudflare; deploy config is managed
  outside this repository.
