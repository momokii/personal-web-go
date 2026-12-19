# Security, rate-limit & overall setup audit — 2026-12-18

Scope: production `personal-web` (Cloud Run `asia-southeast1`), branch `prod`
(`ad1f1e7` before this audit, then hardened), AI assistant `/api/bot`, and upstream
quotas (OpenCode Go, GitHub, Medium, Last.fm).

## 1. Ringkasan eksekutif

**Belum sepenuhnya aman sebelum hardening ini** untuk endpoint AI:
- limiter `/api/bot` lama hanya **per-IP, in-memory, fixed-window di satu proses**;
  Cloud Run production belum mengeset `max-instances` (default **100** instance per
  revision), sehingga batas per-IP tidak berlaku lintas instance dan tidak ada batas
  global sama sekali;
- request ke OpenCode Go tidak mengirim `max_tokens`; metadata model
  `deepseek-v4.1-flash` mengizinkan output sampai **384.000 token**
  (`limit.context=1,000,000`, `limit.output=384,000`) — satu request publik bisa
  memakan budget besar;
- OpenCode Go adalah langganan **$10/bulan** yang dipakai bersama akun/agent pemilik:
  usage live menunjukkan `rolling 8%`, `weekly 64%`, `monthly 32%` (status `ok`),
  dengan dokumentasi batas 5-jam = 20% allowance bulanan, weekly = 50% allowance
  bulanan reset Senin 00:00 UTC, monthly reset per billing cycle;
- belum ada auth/CAPTCHA di `/api/bot`; CORS bukan kontrol keamanan; CORS allowlist
  tidak menghentikan `curl`. Cloudflare WAF/rate-limit tidak bisa diverifikasi dari
  mesin ini (tidak ada API token Cloudflare), dan origin `.run.app` juga publik.

**Setelah hardening di commit ini:** ditambahkan `max_tokens=1024`, limiter global
per-instance **30 request/jam** di belakang limiter per-IP **15/5 menit**, Cloud Run
`--max-instances=1` (batas global jadi efektif lintas service; Cloud Run tetap bisa
sementara melewati max saat spike sesuai dokumentasi), dan singleflight untuk cache
Last.fm (sebelumnya 6 concurrent cold reads → 12 upstream calls; sesudahnya → 2).
Sisa risiko dan rekomendasi ada di §6–§7.

## 2. Endpoint AI `/api/bot` — kode & perilaku production

Sumber kode (`main.go`, `internal/handlers/dsahboard.handler.go`, `pkg/llm/opencode.go`):
- Route: `POST /api/bot` = limiter per-IP → limiter global → handler.
- Request body: Fiber `BodyLimit` 32 KiB; validasi handler: maks 12 pesan client,
  maks 2.000 karakter/pesan, total maks 8.000 karakter; role `system`/unknown client
  diabaikan; system prompt selalu dari `utils.BASE_KNOWLEDGE`; `session_id`
  disanitasi (format `web-...`).
- Upstream: `POST https://opencode.ai/inference/go/openai/v1/chat/completions`
  model default `deepseek-v4.1-flash`; timeout HTTP client 45 detik; context request
  fiber diteruskan sehingga client disconnect membatalkan upstream; response body
  dibatasi 1 MiB; error upstream dikembalikan sebagai 500 generik (detail hanya di
  log server).
- Setelah hardening: request mengirim `max_tokens: 1024` (default
  `llm.DefaultMaxTokens`), sehingga output + reasoning token per request terapkan.

**Probe langsung endpoint OpenCode (primary source behavior, 2026-12-18):**
- `GET https://opencode.ai/inference/go/v1/models` → `deepseek-v4.1-flash`
  `limit: {context: 1000000, output: 384000}`.
- `POST` dengan `max_tokens: 16` → HTTP 200, `finish_reason=length`,
  `usage.completion_tokens=16`, `reasoning_tokens=21`, content kosong; tanpa batas
  `max_tokens` request kecil mengembalikan `"ok"` (`completion_tokens=10`,
  `reasoning_tokens=8`). Jadi `max_tokens` memang didukung endpoint dan juga
  mencakup reasoning token; karena itu batas dipilih 1024 (bukan 16) agar jawaban
  normal tidak kosong.
- `GET https://opencode.ai/inference/go/v1/usage` (key yang sama dengan production):
  `rolling: {status: ok, percent: 8, resetsAt: 2026-12-18T19:54:50Z}`,
  `weekly: {status: ok, percent: 64, resetsAt: 2026-12-21T00:00:00Z}`,
  `monthly: {status: ok, percent: 32, resetsAt: 2027-01-14T11:59:40Z}`.
  Artinya kuota ini **nyata, terbatas, dan sedang terpakai** (64% meter weekly);
  endpoint publik berbagi kuota yang sama dengan pemakaian coding agent pemilik.

Dokumentasi OpenCode Go (https://opencode.ai/docs/go/, diakses 2026-12-18):
- "OpenCode Go gives you reliable access to popular open coding models, with three
  plans: Go $10/month ... Go Plus $40/month ... Go Teams $20/member/month."
- "The paid models you use on Go share one allowance."
- "The 5-hour limit is 20% of your monthly allowance. The window starts when you first
  use your allowance and lasts five hours. The weekly limit is 50% of your monthly
  allowance. It resets on Monday at 00:00 UTC. Your monthly allowance resets every
  month of your billing cycle."
- "Traffic is monitored for abuse that degrades the experience for other users."
  "OpenCode Go is designed for OpenCode and other coding agents that produce similar
  types of requests." "Send a stable session ID in x-opencode-session..."
- Endpoint usage resmi: `GET https://opencode.ai/inference/go/v1/usage`.

**Rate limiter Fiber v2.52.16 (source primer, module cache
`github.com/gofiber/fiber/v2@v2.52.16/middleware/limiter/`):**
- `config.go`: `Storage` — "Default: an in memory store for this process only";
  default limiter `FixedWindow{}`.
- `limiter_fixed.go`: counter per key per window; sets `Retry-After` saat limit
  terlampaui; menaikkan counter sebelum `c.Next()`, sehingga request invalid/400
  tetap dihitung (per-IP limiter diletakkan sebelum limiter global agar penolakan
  per-IP tidak menghabiskan kuota global).
- `ctx.go`: `Ctx.IP()` memakai `ProxyHeader` (di sini `X-Forwarded-For`) hanya bila
  `IsProxyTrusted()`; `extractIPFromHeader` mengambil **IP valid pertama** dari XFF.
  `main.go` mengaktifkan `EnableTrustedProxyCheck`, `TrustedProxies` default GFE
  (`130.211.0.0/22`, `35.191.0.0/16`) + loopback, `EnableIPValidation`.

**Uji spoof XFF di production (5 request invalid `POST {}`, tanpa memanggil LLM):**
- `direct fake1 XFF 198.51.100.11` → HTTP 400, `X-RateLimit-Limit: 15`,
  `X-RateLimit-Remaining: 14`;
- direct `XFF 198.51.100.12` → remaining 13; direct no XFF → remaining 12;
- `kelanach.xyz` `XFF 198.51.100.13` → remaining 11; `kelanach.xyz` no XFF → remaining 10.
- Berbeda XFF/direct vs domain tetap satu bucket → pada path Cloud Run + Cloudflare
  ini, spoof XFF pertama tidak membuat bucket baru. Tetap dicatat sebagai observasi
  empiris; Cloudflare docs menegaskan header IP pengunjung tidak boleh dianggap
  autentikasi dan origin harus authenticated (lihat §3).

## 3. Cloud Run / Cloudflare setup production (diamati via gcloud, 2026-12-18)

- Service `personal-web`, region `asia-southeast1`; image
  `asia-southeast1-docker.pkg.dev/kelanach-sandbox-prjct-testing/personal-web-go/personal-web-go:ad1f1e7`
  (sebelum hardening ini); port container `3002`; resources `cpu: 1000m`,
  `memory: 128Mi`; timeout `300s`; container concurrency `50`; `minScale`/`maxScale`
  **tidak diset** → sesuai docs default max **100 instance per revision**.
- Cloud Build trigger `personal-web-go-trigger` region `asia-east1`, branch `^prod$`,
  inline config: Docker build + push Artifact Registry + `gcloud run deploy` (tanpa
  env/test step). Di production env keys saat audit: `OPENAI_API_KEY`,
  `OPENAI_MODEL_NAME`, `LASTFM_API_KEY`, `LASTFM_USERNAME`, `OPENCODE_API_KEY`,
  `OPENCODE_MODEL`, `GITHUB_TOKEN` (semua **plain env var**, bukan Secret Manager).
- Container contract Cloud Run (https://cloud.google.com/run/docs/container-contract):
  "Each Cloud Run instance always has one single ingress container"; filesystem
  in-memory dan "Data written to the file system doesn't persist when the instance
  stops"; service auto-scaling membuat instance tambahan sesuai kebutuhan request.
- Max instances (https://cloud.google.com/run/docs/configuring/max-instances):
  "By default, Cloud Run sets 100 instances for each revision." dan setting max dapat
  "exceeded for a brief period due to circumstances such as traffic spikes."
- Cloudflare HTTP headers
  (https://developers.cloudflare.com/fundamentals/reference/http-headers/):
  "Visitor IP headers are not authentication credentials ... An IP address can be
  shared by multiple users." "An authenticated origin connection does not make
  client-supplied entries in X-Forwarded-For trustworthy. Use CF-Connecting-IP or
  True-Client-IP, or configure your application to parse X-Forwarded-For according to
  its trusted proxy chain." Cloudflare also recommends authenticating Cloudflare→origin
  (mTLS/Authenticated Origin Pulls or Tunnel) before trusting IP headers.
- Origin Cloud Run (`https://personal-web-g32lb2np2q-as.a.run.app`) adalah URL publik
  (`--allow-unauthenticated`) dan bisa diakses melewati Cloudflare; kontrol aplikasi
  dan Cloud Run menjadi pertahanan utama. Tidak ada token Cloudflare API di mesin ini,
  jadi tidak dapat diverifikasi apakah ada WAF/rate-limit rule di Cloudflare.

## 4. Upstream lain (rate/kuota)

- **GitHub REST**: docs di `docs/GITHUB-LIVE-RESEARCH.md` §1.1 — 60 req/jam per IP
  unauthenticated; 5.000 req/jam authenticated; 304 conditonal tidak dihitung bila
  authorized; `per_page` max 100. Live `GET /rate_limit` (token yang sama dengan
  production): `{limit: 5000, remaining: 4976, used: 24}` (2026-12-18).
  Client sekarang menarik profile 1 + repos 1–3 halaman + 6 repo terpilih × 3 detail
  = **20 request per refresh** (22 bila repos 3 halaman); TTL 20 menit dengan token
  (60 menit tanpa token), serial, ETag reuse, rate-limit reset block, backoff 1 menit.
  Dengan `max-instances=1` pemakaian maksimum ≈ 60 req/jam (aman); tanpa batas
  instance default 100 secara teoretis jelek (100 × 60 = 6.000/jam > 5.000).
- **Medium**: `pkg/medium` 5s timeout, TTL 10 menit, background refresh; `main`
  melakukan warm-up sinkron 5s agar load pertama punya 6 post. API pihak ketiga
  `mediumpostsapi.vercel.app`; tidak ada fallback RSS resmi Medium.
- **Last.fm**: `pkg/lastfm` cache 60s, HTTP timeout 10s; `api_key` ada di query URL
  tetapi error logging sudah meredaksi `*url.Error` (source code). Sebelum audit,
  `NowPlaying()` melakukan `fetchFresh()` di luar lock tanpa in-flight guard: test
  6 concurrent cold reads menghasilkan **12 upstream calls**; setelah singleflight
  → **2 calls**.
- **Prometheus/metrics**: metrics server bind loopback `127.0.0.1:3001` default;
  production container tidak diekspos; tidak ada scraper/alert yang terlihat. Log
  Cloud Run ada via Cloud Logging, tetapi tidak ada alert untuk 429/error AI/kuota
  OpenCode.

## 5. Perubahan hardening yang diimplementasikan (commit ini)

1. `pkg/llm`: `DefaultMaxTokens = 1024`; `chatRequest.max_tokens` selalu dikirim;
   test memverifikasi body request dan batas wajar (≤2048).
2. `main.go`: limiter global `newBotGlobalLimiter(30, time.Hour)` key konstan
   `"global"` dipasang setelah limiter per-IP di `/api/bot`; helper
   `botLimitReached`; test memastikan:
   - dua IP berbeda menghabiskan bucket global 2, IP ketiga → 429;
   - limiter per-IP menolak lebih dulu dan penolakan itu tidak menghabiskan bucket
     global (urutan middleware benar).
3. `pkg/lastfm`: singleflight in-flight fetch; test 6 caller concurrent → 2 upstream
   calls.
4. Production Cloud Run: `--max-instances=1` (service-level) agar limiter global,
   cache GitHub/Medium/Last.fm, dan koneksi provider tidak terlipatgandakan oleh
   instance baru; env keys dipertahankan.
5. Dokumentasi README/spesifikasi riset diperbarui (batas, source, residual risks).

## 6. Temuan code-review & overall setup (ringkas)

- **High (fixed in this audit)**: AI per-instance limiter tanpa global cap + no
  `max_tokens`; Cloud Run max instances default 100; Last.fm thundering herd.
- **High (masih terbuka)**: OpenCode Go key adalah subscription pribadi bersama
  agent pemilik dengan usage live weekly 64%/monthly 32%; endpoint publik tanpa
  auth/CAPTCHA; jika abused dapat menghabiskan allowance/merugikan pemilik dan
  berpotensi melanggar "traffic is monitored for abuse" (docs Go dirancang untuk
  coding agent).
- **High (masih terbuka)**: `GITHUB_TOKEN` production memakai token dari
  `~/.git-credentials` dengan scope luas (`read:user, repo, user:email, workflow`),
  bukan fine-grained read-only; semua secret masih plain env var Cloud Run (bukan
  Secret Manager). Rotasi token read-only + Secret Manager + akses service account
  minimal disarankan.
- **Medium (masih terbuka)**: Cloud Build trigger inline tidak menjalankan
  `go test`/e2e sebelum deploy; `cloudbuild.yaml` lokal masih gitignored/invalid;
  tidak ada alert metrics/429/quota; origin `.run.app` publik melewati Cloudflare;
  Cloudflare WAF/rate-limit tidak terverifikasi; `medium` hanya bergantung pada API
  pihak ketiga; `govulncheck` tidak terpasang di mesin ini.
- **Low / hygiene**: `revised` literal masih 2026-12-15; observability Prometheus
  loopback tidak di-scrape; `GITHUB_TOKEN` scope check perlu diulang setelah rotasi.

## 7. Rekomendasi prioritas berikutnya

1. Ganti `OPENCODE_API_KEY` publik dengan kunci/workspace/plan terpisah (atau API key
   yang punya budget sendiri), lalu pantau `GET /v1/usage` berkala dan blokir
   `/api/bot` di atas ambang tertentu (mis. weekly/monthly ≥ 80%).
2. Rotasi `GITHUB_TOKEN` ke fine-grained token read-only (public metadata), simpan
   di Secret Manager dan gunakan `--set-secrets`; lakukan juga untuk `OPENCODE_API_KEY`,
   `LASTFM_API_KEY`, `OPENAI_API_KEY`.
3. Tambah Cloudflare WAF/rate-limit/Turnstile di edge atau batasi akses langsung
   `.run.app`; jangan mengandalkan CORS sebagai proteksi.
4. Perbaiki pipeline: jadikan trigger memakai `cloudbuild.yaml` yang valid (hapus
   dari `.gitignore`), jalankan `go test ./...` + e2e gate sebelum deploy, tambah
   alert 429/5xx/quota.
5. Tambah fallback RSS resmi Medium; pertahankan cache/singleflight untuk semua
   upstream; pertimbangkan persistent cache (disk/Redis) hanya jika traffic naik.

## Sumber

- OpenCode Go docs: https://opencode.ai/docs/go/ (plans, usage limits, abuse policy,
  endpoints, usage endpoint); model/usage live endpoint
  `https://opencode.ai/inference/go/v1/models` dan
  `https://opencode.ai/inference/go/v1/usage`.
- Fiber v2.52.16 source (module cache): `middleware/limiter/config.go`,
  `middleware/limiter/limiter_fixed.go`, `ctx.go`; docs entry attempted
  `https://docs.gofiber.io/api/middleware/limiter` (404; source is authoritative).
- Cloud Run max instances: https://cloud.google.com/run/docs/configuring/max-instances
- Cloud Run container contract:
  https://cloud.google.com/run/docs/container-contract
- Cloudflare HTTP headers:
  https://developers.cloudflare.com/fundamentals/reference/http-headers/
- GitHub rate limits:
  https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api
  and best practices:
  https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
  (details & empirical data in `docs/GITHUB-LIVE-RESEARCH.md`).
- Production observations via `gcloud run services describe personal-web
  --region=asia-southeast1`, `gcloud builds describes`, and non-destructive HTTP
  probes (5 invalid POSTs, no LLM calls) on 2026-12-18.


## 8. Tindak lanjut — penutupan poin 4 (CI/CD, govulncheck, alert)

- **CI gate di trigger:** Cloud Build trigger `personal-web-go-trigger` tetap memakai
  inline config lama karena `gcloud builds triggers update github` / REST PATCH ditolak
  `INVALID_ARGUMENT` untuk semua field (sudah dicoba description, branch-pattern,
  build-config, inline-config, trigger-config; user ber-role owner). Gate dipindahkan ke
  dalam `Dockerfile` sehingga tetap dijalankan oleh trigger saat `docker build`:
  build stage menjalankan `go vet`, `go test -count=1`, `govulncheck@v1.11.0`, lalu
  stage `node:22-bookworm` menjalankan `npm ci` + Playwright Chromium + axe e2e terhadap
  binary yang baru dibangun; stage final `COPY --from=e2e /tmp/e2e-passed` memaksa stage
  e2e dieksekusi sebelum image bisa dibuat. `cloudbuild.yaml` kini valid dan di-commit
  (tidak lagi gitignored) sebagai konfigurasi build/push/deploy reproducible.
- **govulncheck:** dipasang lokal (`govulncheck@v1.11.0`) dan dijalankan
  `govulncheck ./...` → **0 callable vulnerabilities** (1 imported package + 1 module
  advisory yang tidak dipanggil); kini juga menjadi step di Docker build.
- **Alert 429/5xx/quota:** dibuat via Cloud Monitoring/Logging API di project
  `696619342031`:
  - email notification channel `Kelana email (personal-web alerts)`
    (`kelanachandra7@gmail.com`; jika Cloud Monitoring meminta verifikasi email, klik link
    verifikasi yang dikirim Google);
  - log-based metrics `personal_web_429` (`httpRequest.status=429`),
    `personal_web_5xx` (`httpRequest.status>=500`), `personal_web_opencode_quota`
    (`textPayload:"opencode quota warning"`);
  - tiga alert policy threshold >0 (window 5 menit untuk 429/5xx, 15 menit untuk quota)
    dengan email channel tersebut.
- **Quota monitor aplikasi:** `pkg/llm` ditambah `Usage()` (`GET /inference/go/v1/usage`);
  `main` menjalankan `checkOpenCodeQuota` saat startup dan tiap 15 menit; log warning hanya
  jika rolling/weekly/monthly ≥ 80% (tidak memblokir request secara otomatis).
- **Catatan:** alert email channel belum tentu terverifikasi otomatis; trigger inline belum
  bisa diperbarui via API (gate ada di Dockerfile); alert hanya observability, belum hard
  budget guard; rekomendasi key/workspace terpisah tetap berlaku.
