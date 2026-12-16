# Spec Delta: V2.6 — review follow-ups & hardening

Status: implemented (2026-12-15)
Basis: code-review findings on working tree vs `7e7b799`

## Objective

Close the gaps found in the V2.5 code review: protect `/api/bot` (which now spends the
personal OpenCode Go allowance), upgrade vulnerable dependencies/EOL toolchain, clean dead
code/docs, add missing tests and save repeatable E2E checks in the repo.

## Current behavior

- `/api/bot`: no rate limit, no body limit, CORS `*`, no CSP, no `/health`, Fiber server
  without read/write/idle timeouts.
- `govulncheck`: 5 callable vulnerabilities (brotli, klauspost/compress, fiber v2 x2,
  gofiber/utils); Dockerfile builds with Go 1.21.5 (EOL).
- `BuildInfo.Commit`/`GoVersion` unused by templates; no logging on assistant failures;
  `.stroke-accent` CSS unused; `.env` keeps unused `OPENAI_*` keys; `.gitignore` ignores
  `.dockerignore`; `og.png` footer shows `Rev 2026-12-14` while `revised = "2026-12-15"`.
- `<header class="hero">`, `<nav>`, `<footer>` sit inside `<main>` (landmarks not exposed).
- `pkg/lastfm` has no tests; E2E/axe scripts live outside the repo; `spec/` statuses still
  `approved`.

## New behavior

1. **Security & reliability**
   - Fiber limiter on `POST /api/bot`: 15 requests / 5 min per client IP → 429 JSON
     (`{"error":true,"message":"rate limit exceeded, try again later"}`).
   - Fiber config: `BodyLimit: 32 KiB`, `ReadTimeout 10s`, `WriteTimeout 60s`, `IdleTimeout 60s`.
   - `GET /health` → 200 `{"status":"ok"}` (no external calls).
   - API errors (`/api/*`) return JSON; pages keep the HTML error page with asset version.
   - CSP header: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'
     data: https://cdn-images-1.medium.com; font-src 'self'; connect-src 'self';
     base-uri 'none'; form-action 'self'; frame-ancestors 'none'`.
   - CORS allowlist (default `https://kelanach.xyz,https://www.kelanach.xyz,
     http://localhost:3002,http://127.0.0.1:3002`, override `CORS_ALLOWED_ORIGINS`),
     methods `GET,POST,OPTIONS`, headers `Content-Type`.
   - Metrics server gets an `http.Server` with timeouts and graceful shutdown.
2. **Dependencies/toolchain**
   - fiber/v2 v2.52.16, brotli v1.3.0, klauspost/compress v1.21.0, gofiber/utils v1.2.0
     (limiter pulls tinylib/msgp + philhofer/fwd); `go.mod` go 1.25.
   - Dockerfile `ARG GO_VERSION=1.27.5`.
   - `govulncheck ./...` → 0 callable vulnerabilities.
3. **Cleanup & ops**
   - Remove `BuildInfo.Commit`/`GoVersion`; log assistant failures server-side
     (`assistant chat failed: …`, no user content/key) while returning generic 500.
   - Remove unused `.stroke-accent`; `.env` drops legacy `OPENAI_*` keys; `.gitignore`
     stops ignoring `.dockerignore` and ignores `e2e/node_modules/`.
   - Regenerate `og.png` with `Rev 2026-12-15`.
   - Landmarks: `<header class="hero">` before `<main id="main">`, `<footer class="site-foot">`
     after `</main>`; closing section gets bottom padding.
4. **Tests & docs**
   - `pkg/lastfm/lastfm_test.go` (state machine, TTL cache, non-200) with `baseURL` hook.
   - Handler tests: health, upstream error logging, landmark order.
   - Main tests: rate limiter, API JSON error handler, allowed origins.
   - `e2e/` package (Playwright + axe-core): 31 checks incl. axe desktop/mobile, 320–2560 px,
     reduced motion, timeline, copy, scrollspy, chat contract (stub), landmarks.
   - README + spec statuses + this delta updated.

## Success criteria

1. `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` clean.
2. `govulncheck ./...` reports 0 callable vulnerabilities.
3. Live headers include CSP/security headers; `/health` 200; CORS preflight allows only
   allowlisted origins; oversized body → 413 JSON; rate limiter → 429 JSON (unit-tested).
4. `e2e/npm test` passes all checks against local server (axe desktop + mobile 0 violations).
5. No console/CSP errors on the page; header/footer landmarks outside `<main>`.
6. V2.4/V2.5 interactions and visuals unchanged.

## Out of Scope (Deferred)

- commit/push/deploy; cloudbuild.yaml / Secret Manager; Fiber v3 migration; bot auth/CAPTCHA;
  CSP nonces (not needed: no inline scripts/styles; JSON-LD is a data block and works).
