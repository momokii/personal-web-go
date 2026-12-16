# Spec Delta: V2.7 — second-review fixes

Status: implemented (2026-12-16)
Basis: code-review findings on working tree vs `7e7b799` (Standards 9 / Spec 3)

## Objective

Close every remaining finding from the second code review: make the `/api/bot` limiter
actually per-client behind Cloud Run/Cloudflare, bound Prometheus label cardinality, make
the LLM call cancellable, fix shutdown budget, stop exposing metrics on LAN, remove dev
origins from production CORS defaults, stop Last.fm API keys leaking into logs, fix docs/
Dockerfile nits, extend repo E2E with server-contract checks, and preserve the work on a
feature branch (never `prod`, no push).

## New behavior

1. **Trusted-proxy aware rate limiter** — Fiber config gets
   `EnableTrustedProxyCheck: true`, `TrustedProxies: trustedProxies()`,
   `ProxyHeader: X-Forwarded-For`, `EnableIPValidation: true`.
   `trustedProxies()` defaults to Google Front End ranges (`130.211.0.0/22`,
   `35.191.0.0/16`) + loopback (`127.0.0.1`, `::1`), overridable via `TRUSTED_PROXIES`.
   Behind a trusted proxy `c.IP()` uses the forwarded client IP; direct clients use the
   socket peer (spoofed XFF from untrusted peers is ignored).
2. **Bounded metrics labels** — `PromMiddleware` labels `route` with `c.Route().Path`
   instead of `c.Path()`; unmatched paths resolve to the middleware route `/` (never raw
   paths). Test asserts two distinct 404 paths produce zero extra label values.
3. **Cancellable LLM calls** — `llm.OpenCode.Chat(ctx, messages, sessionID)` uses
   `http.NewRequestWithContext`; handler passes `c.UserContext()`. Unit test cancels a
   context mid-request and asserts a fast error.
4. **Shutdown budget** — removed the fixed 5s sleep; graceful shutdown uses an 8s context
   (under Cloud Run's 10s grace), closing both the metrics server and Fiber.
5. **Metrics not exposed on LAN** — exporter binds `METRICS_ADDR` (default
   `127.0.0.1:3001`); `compose.yaml` sets `METRICS_ADDR=:3001` and restricts the host port
   to `127.0.0.1:3001`; stale `myapp:3082` scrape target removed.
6. **CORS production default** — `allowedOrigins()` defaults to
   `https://kelanach.xyz,https://www.kelanach.xyz` only; dev origins come from
   `CORS_ALLOWED_ORIGINS`.
7. **No Last.fm key in logs** — `doGet` unwraps `*url.Error` and logs only its cause;
   request-build errors are generic. Test asserts logs never contain the key or `api_key`.
8. **Docs/Dockerfile** — README CSP claim corrected (JSON-LD data block is the only inline
   script), new env vars documented (`TRUSTED_PROXIES`, `METRICS_ADDR`), hardening notes
   updated; Dockerfile `HEALTHCHECK` enabled against `http://127.0.0.1:3002/health`.
9. **E2E** — `e2e/run.mjs` adds non-LLM server-contract checks: `/health`, CSP + security
   headers, CORS preflight allow/deny (now 36 checks).
10. **Git** — work committed on a new feature branch `feat/portfolio-v2` (never `prod`,
    no push) so the diff has a baseline; `prod` remains at `7e7b799`.

## Success criteria

1. `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` clean;
   `govulncheck` 0 callable vulnerabilities.
2. Live (local): limiter returns 400 for 15 requests with XFF A, 429 for the 16th with
   XFF A, and 400 (not 429) for the first request with XFF B — proving per-client keys
   via trusted proxy; metrics listens on 127.0.0.1:3001 only.
3. `e2e/npm test` passes all checks against local and Tailscale URLs (axe desktop/mobile
   0 violations).
4. Header/CORS/health live checks pass; chat via Tailscale still answers with OpenCode Go.
5. Commit exists on `feat/portfolio-v2`; `prod` untouched at `7e7b799`; nothing pushed.

## Assumptions / residual notes

- Default `TRUSTED_PROXIES` covers Google Front End ranges (Cloud Run) + loopback; if the
  deployment path changes or Cloud Run source IPs differ, override `TRUSTED_PROXIES`.
- `cloudbuild.yaml`/deploy configuration remains outside the repo (deferred).
- Docker image tag `golang:1.27.5-alpine` not build-verified here (no Docker on this VM).
