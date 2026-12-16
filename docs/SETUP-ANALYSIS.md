# SETUP-ANALYSIS — personal-web-go

Dokumen hasil riset read-only. Tanggal riset: **2026-12-14** (UTC).
Repo: `/home/kelanach/Public/main-linux-kelanach/code-berkah-titipan-tuhan/code/personal_prjct/personal-web-go`
Live: `https://kelanach.xyz`

Aturan yang dipatuhi saat riset: tidak ada perubahan kode/`.env`/config, tidak ada commit/push/deploy,
tidak ada POST/PUT/DELETE ke live site (hanya GET/HEAD), tidak ada nilai secret yang dicetak,
tidak ada data pribadi/klien selain yang sudah publik di halaman itu sendiri.

Legenda: **[V]** = terverifikasi langsung (file/command/live response), **[A]** = asumsi/inferensi dari kode,
**[U]** = UNVERIFIED (tidak bisa diverifikasi dari mesin ini).

---

## 1. Ringkasan eksekutif

Ini adalah **satu halaman portfolio statis** (HTML/CSS/JS monolitik, 2.797 baris di `web/views/modern.html`)
yang disajikan oleh **Go + Fiber v2**, dengan **dua peripheral kecil**: chatbot LLM (`POST /api/bot` → OpenAI)
dan widget "now listening" (`GET /api/nowplaying` → Last.fm). Tidak ada database, tidak ada auth,
tidak ada API publik yang menulis data. Media/artikel blog diambil dari **API pihak ketiga saat request `/`**
(`mediumpostsapi.vercel.app`), sinkron, tanpa cache, tanpa timeout.

Runtime: dua listener dalam satu proses — app di `:3002`, Prometheus exporter di `:3001`.
Deploy: **Cloud Run** (`asia-southeast1`, service `personal-web`) di belakang **Cloudflare**,
build lewat `cloudbuild.yaml` + Artifact Registry. **`cloudbuild.yaml` tidak pernah di-commit**
(gitignored), jadi konfigurasi deploy hanya ada di disk lokal — ini temuan terpenting untuk handoff.

Kondisi live: situs hidup (HTTP/2 200, HSTS aktif, brotli dari edge). Tapi ada 3 defect live yang
terukur: **(a) `www.kelanach.xyz` → HTTP 525**, **(b) `/sitemap.xml` → 404 (tidak ada sitemap)**,
**(c) `/api/nowplaying` → `{"state":"off"}`** meski halaman sudah memuat widget dari commit terakhir
(env Last.fm di Cloud Run kemungkinan tidak ter-set atau upstream Last.fm gagal — [U]).

Kualitas: **0 test file**, **0 linter config**, **0 CI lint**, tidak ada `recover` middleware,
tidak ada rate limit di endpoint LLM berbayar, `go.mod` di Go 1.21 (EOL), Fiber v2 sudah ditandai
deprecated di proxy module. Halaman membawa aset 3,3 MB (favicon) + 3,4 MB + 1,3 MB gambar eager-load.

---

## 2. Identitas repo

| Item | Nilai | Bukti |
|---|---|---|
| Remote | `https://github.com/momokii/personal-web-go.git` (origin, fetch+push) | [V] `git remote -v` |
| Branch lokal | `main`, `prod` (aktif: **`prod`**) | [V] `git branch -a` |
| Branch remote | `origin/main`, `origin/prod` | [V] |
| Commit terakhir | `7e7b799` 2026-06-16 — `feat: update recently played section add top artists and some recently played list` | [V] `git log -5` |
| Sinkronisasi | `main` == `prod` == `origin/*` (semua di `7e7b799`); `git rev-list --left-right --count main...prod` → `0 0` | [V] |
| Working tree | **bersih** (tidak ada perubahan; hanya `tmp/main` untracked yang di-ignore) | [V] `git status --short --branch` |
| Total commit | 20, mulai 2024-12-08 (`834efd2 feat: add base personal website`) | [V] |
| Author tunggal | `Kelana Chandra Helyandika` | [V] |
| Tag/release | **tidak ada** | [V] `git tag` → kosong |
| File tracked | 173 | [V] `git ls-files \| wc -l` |
| Repo visibility | **publik** (`"isPrivate":false` di halaman GitHub) | [V] GET `github.com/momokii/personal-web-go` |
| `.env` tracked? | **Tidak** — tidak pernah masuk history (`git log --all -- .env` kosong; `git rev-list --all --objects \| grep -E '\.env\|secret\|credential'` kosong) | [V] |

`.gitignore` (6 baris) meng-ignore: `cloudbuild.yaml`, `.dockerignore`, `.air.toml`, `.env`, folder `tmp`.

**Konsekuensi penting [V/A]:** `cloudbuild.yaml` **tidak pernah di-commit ke repo** (`git log --all -- cloudbuild.yaml` kosong),
padahal file itu ada di disk. Artinya pipeline deploy **tidak reproducible dari clone repo**, dan
Cloud Build trigger berbasis repo (yang membaca `cloudbuild.yaml` dari source) tidak mungkin memakai file ini
apa adanya. `Dockerfile` dan `compose.yaml` **di-track** (Dockerfile terakhir berubah di `54432c6`).

---

## 3. Arsitektur

```
Cloudflare (proxy, TLS, HTTP/3, brotli edge)
        │
        ▼
Cloud Run service `personal-web` (asia-southeast1, managed, --allow-unauthenticated)   [U nama/region runtime]
   container: alpine:3.21 + /bin/server (Go static binary, user appuser)
   ├── :3002  Fiber v2            → /, /api/bot, /api/nowplaying, /web/* (static)
   └── :3001  net/http ServeMux   → /metrics  (Prometheus, registry terpisah)
        │
        ├── mediumpostsapi.vercel.app  (sinkron, tiap GET /)
        ├── ws.audioscrobbler.com      (Last.fm, 60 s cache)
        └── api.openai.com (via go-llmbridge)
```

- Satu proses, dua port, dua HTTP server berbeda (Fiber/fasthttp + net/http).
- Rendering server-side dengan `html/template` (`gofiber/template/html/v2`), **hanya satu template yang dipakai**: `modern.html`.
- Tidak ada service worker, tidak ada SSR frontend framework, tidak ada bundler: Tailwind dimuat dari CDN
  (`cdn.tailwindcss.com`, JIT runtime di browser), jQuery 3.6.0 dari CDN, Font Awesome 6.4.0 dari cdnjs,
  Google Fonts, dan Google Tag Manager (`G-1HBNQBKY6`).

**[V]** Struktur direktori:

```
main.go                                 150 baris   entrypoint, 2 listener, middleware, shutdown
go.mod / go.sum                         34 / 63     Fiber v2 + prometheus + go-llmbridge
Dockerfile                              82          multi-stage, Go 1.21.5 → alpine 3.21
cloudbuild.yaml                         57          build → push Artifact Registry → deploy Cloud Run (TIDAK tracked)
compose.yaml                            31          app + prometheus v2.40.4 + grafana 9.3.0 (lokal)
.air.toml                               52          live-reload lokal (TIDAK tracked)
internal/handlers/dsahboard.handler.go  95          (nama file typo: "dsahboard") 3 handler
pkg/lastfm/lastfm.go                    335         klien Last.fm + cache + state machine
pkg/medium/medium.go                    70          klien Medium (tanpa timeout/cache)
pkg/monitoring/prometheus.go            47          definisi metrik
pkg/utils/prompt.go                     186         BASE_KNOWLEDGE (system prompt chatbot)
pkg/prometheus/prometheus.yaml          13          scrape config lokal (target `myapp:3082` stale)
pkg/grafana/datasource.yaml             5           provisioning datasource lokal
web/views/modern.html                   2797        halaman utama (HTML+CSS inline+JS inline)
web/views/index.html                    532         template lama — TIDAK dipakai handler
web/views/error.html                    62          template error (judul hardcode "404 Not Found")
web/public/{css,js,fonts,images,scss}   —           8,3 MB images + 760 KB css + 656 KB js + 2,9 MB fonts + 468 KB scss
tmp/main                                20,8 MB     binary dev dari `air` (untracked, ignored)
```

Tidak ada folder `docs/` sebelum dokumen ini dibuat (dibuat oleh riset ini).

---

## 4. Runtime / config

### 4.1 Boot sequence (`main.go`) — [V]

1. `openai.New(os.Getenv("OPENAI_API_KEY"), "", "", openai.WithModel(os.Getenv("OPENAI_MODEL_NAME")))`.
   Jika error → `log.Println(...)` lalu **`return` dari `main`** (exit code **0**, bukan non-zero).
2. `lastfm.New(key, username)` — **tidak pernah error**; creds kosong → semua respons `state:"off"`.
3. Handler dirakit manual (tanpa DI container).
4. Registry Prometheus baru + `collectors.NewGoCollector()` + metrik kustom; `myapp_info{version=runtime.Version()} = 1`.
5. `net/http.ServeMux` dengan `/metrics`, lalu `promhttp.HandlerFor`.
6. Fiber: engine `html.New("./web/views", ".html")`, `ErrorHandler` → render `error`, `app.Static("/web", "./web")`.
7. Middleware: `cors.New()` → `logger.New()` → `PromMiddleware(...)` (urutan ini, **tanpa** `recover`, **tanpa** `limiter`, **tanpa** `compress`).
8. Signal handler: `SIGINT`/`SIGTERM` → `log` → **`time.Sleep(5s)`** → `cancel()`.
9. Dua goroutine: `app.Listen(":3002")` (main.go:104), `http.ListenAndServe(":3001", pMux)` (main.go:112).
10. `<-ctx.Done()` → `app.ShutdownWithContext(15s)`.

### 4.2 Port & jaringan

- Port **hardcoded**: `3002` (app) dan `3001` (metrics). Tidak membaca `PORT` env var — Cloud Run
  menyuntik `PORT=8080` secara default, dan nilai itu **diabaikan**. [V dari kode]
- `cloudbuild.yaml` deploy **tidak** men-set `--port` [V]. Karena live berjalan, container port service
  harus sudah diatur `3002` di level service (konsol/CLI manual) — **[U]** konfirmasi.
- `Dockerfile` `EXPOSE 3001 3002`; `compose.yaml` publish `3002:3002` **dan** `3001:3001` (lokal).
- Timeout HTTP server: **tidak di-set** (Fiber `ReadTimeout`/`WriteTimeout`/`IdleTimeout` kosong → default fasthttp tanpa batas). [V dari kode] → slowloris/abuse risk.

### 4.3 Env key (nama saja, nilai tidak dicetak)

Dari `.env` lokal (5 baris) — hanya nama key:

| Key | Dipakai di | Efek jika kosong |
|---|---|---|
| `OPENAI_API_KEY` | `main.go:34` | `openai.New` error → `main` return, **server tidak pernah start**, exit code 0 |
| `OPENAI_MODEL_NAME` | `main.go:38` | model string kosong → perilaku `go-llmbridge` [U] |
| `LASTFM_API_KEY` | `main.go:47` | `state:"off"`, widget disembunyikan (tidak error) |
| `LASTFM_USERNAME` | `main.go:47` | idem |

Env dimuat otomatis lewat **`_ "github.com/joho/godotenv/autoload"`** (side-effect import): membaca `.env` di cwd
jika ada, kalau tidak ada pakai environment proses. Di container `.env` **tidak** ikut (lihat `.dockerignore`).

Tidak ada key untuk port, database, JWT, session, atau Cloudflare.

---

## 5. Routes

### 5.1 App (Fiber, `:3002`) — [V] dari `main.go` + probe live

| Method | Path | Handler | Catatan live |
|---|---|---|---|
| GET | `/` | `dashboardHandler.DashboardView` | 200, `text/html`. Sinkron memanggil Medium API lalu `Render("modern")`; jika Medium gagal → render dengan `Medium: []` |
| POST | `/api/bot` | `dashboardHandler.ChatBotMessages` | body `{messages:[{role,content}]}`, di-prepend `utils.BASE_KNOWLEDGE` sebagai `role:system`, kirim ke OpenAI, balas `{error,message,data.content}`. GET ke path ini → **405** [V] |
| GET | `/api/nowplaying` | `dashboardHandler.NowPlaying` | selalu 200 JSON; `state` ∈ `active\|idle\|fallback\|off` |
| GET/HEAD | `/web/*` | `app.Static("/web", "./web")` | seluruh folder `web/` disajikan publik |
| any | lainnya | Fiber default → `ErrorHandler` → render `error` | 404 dengan `error.html` (judul selalu "404 Not Found") |

**Tidak ada**: `/health`, `/healthz`, `/readiness`, `/metrics` di app, `/admin`, `/login`, auth apa pun,
API key, CSRF, session, upload, form handler selain chatbot, `/favicon.ico` eksplisit.

### 5.2 Metrics (net/http, `:3001`) — [V]

| Method | Path | Handler |
|---|---|---|
| GET | `/metrics` | `promhttp.HandlerFor(promReg, HandlerOpts{})` |

`/metrics` **tidak** terekspos ke publik: GET `https://kelanach.xyz/metrics` → **404** dari app [V],
karena Cloud Run hanya me-route port container yang dideklarasikan (`3002`), bukan `3001`.
Catatan: siapa pun yang bisa menjangkau `:3001` di jaringan container (mis. compose lokal) mendapat metrik penuh.

### 5.3 Static exposure — [V]

```
GET /web/views/modern.html → 200, 144.825 B  (template mentah)
GET /web/views/            → 200, 25.725 B   (menyajikan web/views/index.html sebagai directory index)
GET /web/public/css/style.css       → 200, 248.153 B, cache-control: max-age=14400
GET /web/public/js/main.js          → 200, 4.849 B,  last-modified: Wed, 17 Jun 2026 08:59:32 GMT
GET /web/public/images/logo-tab.png → 200, 3.318.848 B
GET /web/                  → 404
GET /web/public/           → 404
```

`last-modified` 2026-06-17 adalah **bukti build image** (satu hari setelah commit terakhir `7e7b799`, 2026-06-16)
→ revisi yang berjalan hampir pasti dibangun dari `7e7b799`. [V/A]

---

## 6. Integrasi eksternal

### 6.1 Last.fm — "Now Listening" — [V baca kode]

- File: `pkg/lastfm/lastfm.go`. Dua endpoint: `user.getrecenttracks` (`limit=4`) dan `user.gettopartists` (`limit=3&period=7day`).
- Auth: **API key di query string** (`api_key=...`) — pola standar Last.fm; tidak ada OAuth, tidak ada token refresh.
- Klien `http.Client{Timeout: 10s}`, `Accept: application/json`.
- Cache: in-memory `sync.Mutex` + `cachedAt`, **TTL 60 s**, fetch di luar lock (tidak memblokir visitor lain; tapi bisa terjadi beberapa fetch paralel saat cache dingin).
- State machine: `active` (attr.nowplaying=="true") → `idle` → `fallback` (top artist) → `off`. **Tidak pernah mengembalikan error**; semua kegagalan di-log lalu degrade ke `off`.
- Cache di browser: `localStorage` (SWR pattern, satu fetch saat load, **tanpa polling**) — sengaja agar Cloud Run bisa scale-to-zero.
- Bug halus yang sudah diantisipasi di komentar kode: flag `nowplaying` ada di objek `"@attr"` dan teks di `"#text"`.

**Live saat riset:** `GET /api/nowplaying` → `{"state":"off",...}` (87 byte), dua kali, ~0,95 s lalu ~0,49 s.
Artinya widget disembunyikan di halaman. Penyebab tidak bisa dipastikan dari luar: (i) `LASTFM_API_KEY`/`LASTFM_USERNAME` kosong di Cloud Run, atau (ii) upstream menolak (key invalid / user tanpa scrobble / rate limit). **[U]**

### 6.2 Medium — daftar artikel — [V]

- `pkg/medium/medium.go`, base URL `https://mediumpostsapi.vercel.app/api/` + username `"kelanach"` (**hardcoded di handler**).
- **`http.DefaultClient` tanpa timeout**, dipanggil **sinkron pada setiap `GET /`**, **tanpa cache**.
- Ambil maksimal 6 artikel (`mediumRes.DataMedium[:6]`); kegagalan → halaman tetap render tanpa artikel.
- Diukur: API pihak ketiga TTFB **1,14 s** [V]; TTFB `/` dari luar **1,79 s / 1,23 s / 1,04 s** (3× GET), sementara aset statis TTFB **0,16 s** → latency homepage didominasi panggilan Medium ini. [V]
- Live page memuat 9 tautan Medium → integrasi saat ini **berfungsi**. [V]

### 6.3 OpenAI / chatbot — [V baca kode]

- Library: `github.com/momokii/go-llmbridge` (`v0.0.0-20250312154419-...`, pseudo-version, repo milik author sendiri), dipanggil `OpenAIGetFirstContentDataResp(&messages, false, nil, false, nil)`.
- System prompt: `pkg/utils/prompt.go` → `BASE_KNOWLEDGE` (186 baris) berisi profil, kontak email, skill, dan deskripsi proyek.
- Klien mengirim **seluruh riwayat percakapan** (`user_chat` di JS) setiap kali; server menambahkan system prompt di depan, tanpa batas panjang riwayat, tanpa rate limit, tanpa auth.
- **Tidak ada streaming**; respons penuh lalu dianimasikan typewriter di client.

### 6.4 Frontend pihak ketiga — [V]

`cdn.tailwindcss.com` (JIT runtime), `code.jquery.com/jquery-3.6.0.min.js`, `cdnjs.cloudflare.com/.../font-awesome/6.4.0`,
`fonts.googleapis.com` (Inter + Poppins), `googletagmanager.com/gtag/js?id=G-1HBNQBKY6`,
plus `cloudflare-static/email-decode.min.js` yang disuntik Cloudflare (Scrape Shield).
Tidak ada SRI (`integrity=`) pada satu pun `<script>`/`<link>` eksternal.

---

## 7. Data / storage

**Tidak ada persistence apa pun.** [V]

- Tidak ada driver DB di `go.mod` (`database/sql`, `pgx`, `sqlx`, `gorm`, `redis`, `mongo` — nol).
- Satu-satunya state: cache in-memory Last.fm (60 s, hilang saat instance mati) dan `localStorage` di browser.
- Tidak ada file upload, tidak ada penulisan disk, tidak ada queue.
- Konsekuensi: aplikasi **stateless** → aman untuk scale-to-zero/scale-out; tapi juga berarti tidak ada analytics/chat log historis.

---

## 8. Observability

### 8.1 Yang diukur (`pkg/monitoring/prometheus.go`) — [V]

| Metrik | Tipe | Label |
|---|---|---|
| `myapp_info` | GaugeVec | `version` (= `runtime.Version()`, di-set 1) |
| `myapp_number_total_request` | CounterVec | `response_code`, `method` |
| `myapp_request_duration_seconds` | HistogramVec | `status`, `method`, `route`; bucket **.1 .15 .2 .25 .3** |
| `myapp_request_duration_summary_seconds` | Summary | quantile .5/.9/.99 |
| `go_*` (Go collector) | — | runtime/GC/goroutine |

Middleware `PromMiddleware` mengukur setelah `c.Next()`, memetakan error ke status code.

### 8.2 Keterbatasan — [V/A]

- Registry memakai **registry baru** (`prometheus.NewRegistry`) dan hanya mendaftarkan `NewGoCollector()`
  → **tidak ada** `process_*` (RSS/CPU/fd), tidak ada build info selain versi Go.
- Bucket histogram maksimal 0,3 s → hampir semua request `/` (1–1,8 s) jatuh di `+Inf`; histogram praktis tidak informatif untuk halaman utama.
- Label `route` diambil dari `c.Path()` (bukan `c.Route().Path`) → aman sekarang karena semua route statis; akan jadi cardinality bomb jika kelak ada route dinamis. [A]
- Tidak ada request ID, tidak ada log terstruktur (`slog`), tidak ada tracing. `logger.New()` Fiber = log teks ke stdout.
- **Tidak ada alerting** di repo. `compose.yaml` menjalankan Prometheus v2.40.4 (2022) + Grafana 9.3.0 (2022) untuk lokal; `pkg/prometheus/prometheus.yaml` punya target kedua `myapp:3082` yang **tidak pernah listen** (target mati) dan `scrape_interval: 5s`.
- Grafana lokal: admin/admin default, datasource Prometheus ke `http://prometheus:9090`.

### 8.3 Live

- `/metrics` publik → **404** (tidak terekspos). [V]
- Hanya telemetry yang terlihat: `x-cloud-trace-context` (Cloud Run), `cf-ray`, `cf-cache-status`, `report-to`/`nel` (Cloudflare).
- Apakah Cloud Monitoring/uptime check/Grafana produksi ada → **[U]** (tidak ada `gcloud`, tidak ada config di repo).

---

## 9. Deployment

| Aspek | Nilai | Bukti |
|---|---|---|
| Builder | `Dockerfile` multi-stage: `golang:${GO_VERSION}-alpine` (`GO_VERSION=1.21.5`) → `alpine:3.21` | [V] |
| Build | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /bin/server .`, cache mount BuildKit | [V] |
| Runtime user | non-root `appuser` (UID 10001, nologin) | [V] |
| Image content | binary + **seluruh `web/`** (termasuk `scss/`, `fonts/`, template) → ±12 MB aset ikut | [V] |
| `.env` di image | **tidak** (`.dockerignore` baris `**/.env`) | [V] |
| `HEALTHCHECK` | **dikomentari**, dan menunjuk port `3000` (salah) | [V] |
| Registry | Artifact Registry `${_REGION}-docker.pkg.dev/$PROJECT_ID/personal-web-go/personal-web-go:$SHORT_SHA` | [V] |
| Cloud Run | `gcloud run deploy personal-web --image ... --region asia-southeast1 --platform managed --allow-unauthenticated` | [V] |
| Env injection | **tidak ada** `--set-env-vars`/`--set-secrets` di `cloudbuild.yaml` | [V] |
| Build args | semua argumen `--build-arg` untuk secret **dikomentari** | [V] |
| Rollback | tidak ada langkah rollback; hanya "redeploy image tag lama" manual | [U prosedur] |
| Reverse proxy | **Cloudflare** (A record proxied: 172.67.155.149 / 104.21.80.237, IPv6 2606:4700:…) | [V] |
| TLS/HSTS | Cloudflare `strict-transport-security: max-age=2592000` (30 hari, tanpa `includeSubDomains`/`preload`) | [V] |
| `www` | **HTTP 525** (SSL handshake CF→origin gagal) | [V] |
| HTTP→HTTPS | `http://kelanach.xyz/` → **301** ke `https://kelanach.xyz/` | [V] |

**[V] Temuan pada `cloudbuild.yaml`:** langkah pertama memakai `name: 'bash'` — Cloud Build tidak punya
builder bernama `bash` (image yang di-pull akan `docker.io/library/bash:latest`). Langkah ini kemungkinan
gagal bila config dijalankan apa adanya. Karena file ini tidak pernah di-commit, sangat mungkin
deploy produksi memakai config lain (inline trigger / `gcloud builds submit` dari mesin lain). **[U]**

**Tidak ada** `--port`, `--memory`, `--cpu`, `--concurrency`, `--min-instances`, `--max-instances`,
`--timeout`, `--set-secrets` di config → semua parameter runtime Cloud Run diatur di luar repo. **[U]**

---

## 10. CI/CD

| Aspek | Kondisi | Bukti |
|---|---|---|
| Trigger | tidak ada definisi trigger di repo: tidak ada `.github/`, tidak ada `bitbucket-pipelines`, tidak ada `.gitlab-ci.yml` | [V] `ls -a` |
| Config Cloud Build | ada di disk, **gitignored, tidak pernah di-commit** | [V] |
| Otomatis vs manual | tidak dapat dipastikan; kemungkinan besar **manual/deploy dari luar repo** | [U] |
| Branch `prod` | ada, identik dengan `main`, dipakai sebagai branch kerja aktif | [V] |
| Gate sebelum deploy | **tidak ada**: tidak ada `go test`, `go vet`, `golangci-lint`, atau smoke test di `cloudbuild.yaml` (hanya `ls`, `find`, `cat go.mod`, lalu build) | [V] |
| Rollback | tidak tertulis | [U] |
| Versioning | image tag = `$SHORT_SHA` (immutable-ish, bagus), tetapi tidak ada tag git/release | [V] |

---

## 11. Live evidence (GET/HEAD read-only)

Semua dijalankan sekali/dua kali, tanpa spam.

| Path | Status | Content-Type | Size | Catatan |
|---|---|---|---|---|
| `/` | 200 | `text/html; charset=utf-8` | 148.487 B | `server: cloudflare`, `cf-cache-status: DYNAMIC`, HSTS 30d, `x-cloud-trace-context` (Cloud Run) |
| `/` (HEAD) | 200 | `text/html` | — | tanpa `cache-control`, tanpa `content-encoding` di origin (brotli ditambahkan CF) |
| `/robots.txt` | 200 | `text/plain` | 2.676 B | **bukan dari app** — "Cloudflare Managed content signals": `User-agent: *` → `Allow: /`, `Content-Signal: search=yes,ai-train=no,use=reference`; blokir GPTBot/ClaudeBot/CCBot/Bytespider dll. **Tidak ada baris `Sitemap:`** |
| `/sitemap.xml` | **404** | `text/html` | 1.764 B | tidak ada sitemap di repo maupun edge |
| `/health` | **404** | `text/html` | 1.764 B | tidak ada health endpoint |
| `/metrics` | **404** | `text/html` | 1.764 B | metrics hanya di `:3001`, tidak ter-route |
| `/api/nowplaying` | 200 | `application/json` | 87 B | `{"state":"off","artist":"","track":"","album":"","image_url":"","url":"","timestamp":0}` |
| `/api/bot` (GET) | **405** | `text/html` | 1.764 B | route ada, hanya POST |
| `/web/views/modern.html` | 200 | `text/html` | 144.825 B | template mentah terekspos |
| `/web/views/` | 200 | `text/html` | 25.725 B | menyajikan `index.html` lama |
| `/web/public/css/style.css` | 200 | `text/css` | 248.153 B | `cache-control: max-age=14400` |
| `/web/public/js/main.js` | 200 | `text/javascript` | 4.849 B | `last-modified: Wed, 17 Jun 2026 08:59:32 GMT` |
| `/web/public/images/logo-tab.png` | 200 | `image/png` | **3.318.848 B** | dipakai sebagai `<link rel="icon">` |
| `/web/public/images/defaultprojectimage.png` | 200 | `image/png` | **3.381.906 B** | dipakai sebagai `<img>` fallback proyek |
| `/web/public/images/sso-logo.png` | 200 | `image/png` | **1.295.786 B** | — |
| `/web/public/images/gws.jpg` | 404 | — | 1.764 B | (bukan referensi dari halaman live) |
| `/nonexistent-page-xyz` | 404 | `text/html` | 1.764 B | `error.html` |

Timing (3× GET `/`, berurutan): `ttfb 1,79 s / 1,23 s / 1,04 s`, total `2,27 / 1,37 / 1,08 s`.
Aset statis: `ttfb 0,16 s`. Medium API langsung: `ttfb 1,14 s`.

Header keamanan yang **ada**: `strict-transport-security: max-age=2592000`, `alt-svc: h3`, NEL/report-to.
Header yang **tidak ada** (diperiksa): `content-security-policy`, `x-content-type-options`, `x-frame-options`,
`referrer-policy`, `permissions-policy`, `cross-origin-opener-policy`. Tidak ada `cache-control` pada HTML.

Konten halaman live `[V]`:
`<title>Kelana Chandra Helyandika</title>`, `<meta name="description">` ada, `lang="en"`,
**1 `<h1>`**, 7 `<h2>`, 20 `<img>` dengan **20 `alt`**, 1 `<form>` + 1 `<input type="text" id="chat-input">`
(**tanpa `<label>`/`aria-label`**), 2 `aria-label`, 0 `loading="lazy"`,
21 tautan `target="_blank"` dan hanya **2** yang membawa `rel="noopener"`,
1 handler inline (`onclick=`), 0 `?v=` cache-busting.
Tidak ada: Open Graph/Twitter Card, canonical, JSON-LD, `meta robots`, sitemap.
Penanda versi deploy: `api/nowplaying`, `top_artists`, `recent_tracks`, `np-mini` (15×) ada di HTML live
→ memuat perubahan `7e7b799`. [V]

---

## 12. Risiko (diurutkan: dampak × kemungkinan)

### Tinggi

1. **`POST /api/bot` = proxy OpenAI tanpa auth, tanpa rate limit, tanpa batas panjang riwayat.** [V kode;
   default `cors.New()` = `AllowOrigins: "*"` per dokumentasi Fiber v2 — A]
   Siapa pun bisa memanggil dari luar dan
   membakar kuota/biaya API. Tidak ada `limiter`, tidak ada CAPTCHA, tidak ada origin allowlist.
   **Tambahan:** `govulncheck` menelusuri GO-2025-3845 tepat ke `ChatBotMessages` →
   `fiber.Ctx.BodyParser` → `schema.Decoder.Decode`; decoder ini crash-able dan endpoint tidak punya
   `BodyLimit`/`recover`, jadi ini juga jalur DoS/availability, bukan hanya biaya.
2. **Deployment tidak reproducible.** `cloudbuild.yaml` gitignored & tak pernah di-commit [V]; `.dockerignore`
   juga di-ignore oleh `.gitignore`, sehingga clone bersih kehilangan aturan build context [V]. Seluruh
   parameter runtime Cloud Run (port, env, memory, min-instances) diatur di luar repo [U].
   Kehilangan mesin lokal = kehilangan satu-satunya definisi deploy.
3. **Env drift produksi:** `/api/nowplaying` mengembalikan `off` padahal widget ter-deploy [V].
   Gejala klasik env var yang di-set manual dan tidak tercatat. Fitur yang "sudah jadi" tidak jalan di live.
4. **Tidak ada test (0 file) dan tidak ada lint di pipeline** [V]; Verifikasi build lokal: `go vet ./...` exit 0,
   `go build` exit 0 — jadi kode saat ini compile, tetapi tidak ada bukti perilaku. **5 file Go belum
   `gofmt`** (`main.go`, handler, medium, monitoring, prompt) [V `gofmt -l .`]; ini gate CI termurah.
5. **Tidak ada `recover` middleware.** [V kode] Dalam review ini tidak ditemukan panic path yang jelas
   (handler cukup defensif: `len(DataMedium) != 0` dijaga, klien Last.fm tidak pernah error), tetapi tanpa
   `recover` satu panic yang kelak muncul (nil deref, type assert, slice out-of-range) mematikan **seluruh proses**,
   bukan hanya request itu — dan tanpa `/health` Cloud Run baru sadar setelah probe gagal. Dikombinasikan
   dengan GO-2025-3845 di `BodyParser`, jalur crash-nya nyata.

### Sedang

6. **`/` bergantung sinkron pada API pihak ketiga tanpa timeout dan tanpa cache.**
   `http.DefaultClient` (no timeout) dipanggil setiap request [V]; jika `mediumpostsapi.vercel.app` hang,
   halaman utama menggantung sampai timeout TCP. Ini SPOF eksternal untuk satu-satunya halaman publik. [A/V]
7. **Aset raksasa, tanpa optimasi.** Favicon 3,32 MB, `defaultprojectimage.png` 3,38 MB, `sso-logo.png` 1,30 MB;
   0 `loading="lazy"`; Tailwind di-compile di browser dari CDN; 4 origin pihak ketiga. [V]
8. **Tidak ada CSP / `X-Content-Type-Options` / `X-Frame-Options` / `Referrer-Policy`.** [V header]
   Dikombinasikan dengan chatbot yang menyuntik output model via `.html()` (regex "markdown", tanpa escape),
   prompt-injection → HTML/JS di DOM adalah jalur nyata (self-XSS terbatas, tapi tanpa CSP tidak ada lapisan kedua).
9. **API key Last.fm bisa bocor ke log.** URL dibangun dengan `api_key=...` di query [V]; `doGet` mengembalikan
   `err` dari `client.Do` (yang biasanya memuat URL lengkap) lalu di-log `log.Println("lastfm recenttracks error: ", err)` [V].
10. **Seluruh folder `web/` publik.** [V] Template mentah dan `index.html` lama dapat diakses siapa pun;
    kalau kelak ada file sensitif di `web/`, otomatis ikut terekspos.
11. **`www.kelanach.xyz` → 525.** [V] Pengunjung yang mengetik `www` mendapat halaman error Cloudflare.
12. **Dependency & toolchain usang.** Go 1.21 (EOL, tidak menerima patch keamanan), Fiber v2.52.5
    (tersedia v2.52.16, **module v2 ditandai `deprecated`**), `client_golang` 1.20.5 → 1.25.0,
    `html/v2` 2.1.2 → 2.1.3; `go-llmbridge` pseudo-version (tidak reproducible secara semantik). [V `go list -m -u`]
13. **Grafana lokal dengan admin/admin** dan Prometheus tanpa auth di `compose.yaml` [V]; berisiko jika
    compose dipakai di host yang tidak benar-benar lokal.
14. **Tidak ada observability produksi yang bisa diverifikasi**: tidak ada alerting/SLO/uptime check di repo;
    metrik ada tapi tidak ada yang membaca (`:3001` tidak terekspos, bucket 0,3 s tidak relevan). [V/U]
15. **`BASE_KNOWLEDGE` berisi PII (nama, usia, lokasi, email) dan repo publik** [V]. Prompt dapat diekstrak
    lewat prompt injection di chatbot; versi di repo juga sudah publik.

### Rendah

16. `openai.New` gagal → `main` `return` dengan **exit code 0** [V]: container "sukses berhenti", menyulitkan diagnosa (log satu baris, tidak ada crash signal).
17. Shutdown: `Sleep(5s)` sebelum `cancel()` + `ShutdownWithContext(15s)` bisa melebihi grace period Cloud Run default (10 s) [A]; listener `:3001` tidak pernah di-shutdown (leak, tidak fatal saat exit).
18. `error.html` berjudul "404 Not Found" untuk semua status (500 tampil sebagai 404) [V].
19. `go.mod` menandai `go-llmbridge` sebagai `// indirect` padahal di-import langsung di `main.go` [V] → `go mod tidy` belum dijalankan konsisten.
20. Bug JS: `if (response.error)` memeriksa objek `Response`, bukan payload [V: modern.html ~2460] → jalur error chatbot tidak pernah aktif; jika API membalas error, `resp.data.content` melempar TypeError.
21. `compose.yaml` prometheus target `myapp:3082` (port tidak ada) [V] → satu target selalu down.
22. Nama file `internal/handlers/dsahboard.handler.go` typo ("dsahboard"), dan `web/views/index.html` (532 baris) adalah dead code [V].
23. 19 dari 21 `target="_blank"` tanpa `rel="noopener"` [V]; browser modern menambahkan `noopener` implisit, jadi dampak riil kecil.
24. Input chat tanpa `<label>`/`aria-label` (hanya placeholder) [V] → aksesibilitas form kurang.

---

### 12.1 govulncheck (tambahan verifikasi 2026-12-14)

Dijalankan read-only:

```text
$ go run golang.org/x/vuln/cmd/govulncheck@latest ./...
exit status 1
Your code is affected by 11 vulnerabilities from 4 modules and the Go standard library.
```

Rincian yang dilaporkan:

| ID | Modul | Found → Fixed |
|---|---|---|
| GO-2026-7052 | `net/http/httputil` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-7051 | `net/http` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-7049 | `net/http` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-7039 | `mime/multipart` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-7038 | `encoding/json` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-7037 | `net/http` (stdlib) | Go 1.27.4 → 1.27.5 |
| GO-2026-6888 | `andybalholm/brotli` | v1.0.5 → v1.2.7 |
| GO-2026-6865 | `klauspost/compress` | v1.17.9 → v1.20.2 |
| GO-2026-4543 | `gofiber/fiber/v2` | v2.52.5 → v2.52.12 |
| GO-2025-4208 | `gofiber/utils` | v1.1.0 → v1.2.0 |
| GO-2025-3845 | `gofiber/fiber/v2` | v2.52.5 → v2.52.9 |

Trace GO-2025-3845 di proyek ini: `internal/handlers/dsahboard.handler.go:63 ChatBotMessages calls
fiber.Ctx.BodyParser → schema.Decoder.Decode`. Jadi endpoint `/api/bot` yang terbuka juga memakai
decoder yang crash-able; tambahkan `BodyLimit` + `recover` sebelum atau bersamaan dengan upgrade Fiber.

**Penting:** scan ini memakai Go **1.27.4** di mesin lokal. `Dockerfile` justru membangun dengan
**Go 1.21.5** (EOL), jadi binary yang berjalan di Cloud Run memakai stdlib lebih lama dan hasil scan ini
**bukan** representasi persis binary deployed. Untuk remediasi: naikkan base image Go ke versi didukung
(≥1.27.5 atau versi stabil terbaru), upgrade Fiber ke ≥2.52.12, `go get -u` dependency terkait,
lalu rebuild + scan ulang image yang benar-benar dipakai.

`go build ./...` dan `go vet ./...` exit 0; tidak ada test file. Jadi build sehat, tetapi perilaku tidak
terverifikasi otomatis dan dependency memiliki vulnerability yang dapat dipanggil.

## 13. Peluang perbaikan (berprioritas, bukan wishlist)

**P0 — murah, dampak langsung**

1. **Amankan `/api/bot`**: rate limit per-IP (`fiber/middleware/limiter`), batas `BodyLimit` kecil,
   validasi jumlah/panjang pesan, allowlist origin di CORS. (± satu file, tanpa perubahan arsitektur.)
2. **Commit `cloudbuild.yaml`** (hapus dari `.gitignore`) dan pindahkan env ke `--set-secrets`/Secret Manager,
   plus `--port=3002`. Ini menutup risiko #2 dan #3 sekaligus; hasilnya deploy bisa direproduksi.
3. **Perbaiki env Last.fm di Cloud Run** dan verifikasi `state` ≠ `off` di `/api/nowplaying`.
4. **Tambahkan `/health`** yang mengembalikan 200 konstan (tanpa dependensi eksternal) + aktifkan
   `HEALTHCHECK`/startup probe.

**P1 — reliabilitas & keamanan**

5. `recover` middleware + `ReadTimeout`/`WriteTimeout`/`IdleTimeout` di `fiber.Config`.
6. Beri **timeout + cache (10–15 menit)** pada klien Medium, atau render halaman lalu isi artikel via
   fetch client-side — agar `/` tidak bergantung pada API pihak ketiga.
7. Batasi static: pindahkan aset ke `web/public` saja, mount `app.Static("/", "./web/public")` atau
   spesifik per-subfolder, sehingga `web/views` tidak lagi publik.
8. Header keamanan via Cloudflare Transform Rules atau `fiber/middleware/helmet`: CSP
   (minimal `default-src 'self'` + allowlist CDN), `X-Content-Type-Options: nosniff`, `Referrer-Policy`.
9. Escape output model di chatbot (pakai `textContent` + formatter aman) dan perbaiki bug `response.ok`.
10. Ganti HSTS ke `includeSubDomains` **setelah** `www` diperbaiki (urutan penting agar tidak mem-brick `www`).

**P2 — kualitas & performa**

11. Kompres gambar: `logo-tab.png` 3,3 MB → favicon 32×32 (<5 KB); `defaultprojectimage.png` & `sso-logo.png`
    ke WebP/AVIF (<100 KB). Tambahkan `loading="lazy"` + `width`/`height` untuk CLS.
12. Self-host Tailwind hasil build (atau CSS statis) + hapus JIT CDN; pertimbangkan menghapus jQuery.
13. Naikkan Go ke versi yang didukung (1.23+) dan Fiber ke patch terbaru (atau rencanakan v3);
    jalankan `go mod tidy`; tambahkan Dependabot.
14. Tambahkan test minimal: handler `/api/nowplaying` (state machine), `medium` decode, dan satu smoke test
    `GET /` dengan `httptest`; pasang `go vet` + `golangci-lint` di pipeline sebelum deploy.
15. Observability: bucket histogram hingga 3 s, tambah `process_*` collector, log terstruktur (`slog`)
    dengan request ID, dan alert dasar (error rate, latency, instance count).
16. SEO/akses: `sitemap.xml` + `<link rel="canonical">`, Open Graph/Twitter Card, `robots.txt` dari app
    (bukan hanya CF managed), label pada input chat, perbaiki `error.html` agar judul mengikuti status.
17. Hapus dead code: `web/views/index.html`, target `myapp:3082`, `tmp/main`, nama file `dsahboard` → `dashboard`.

---

## 14. Open questions (untuk manusia)

1. **Bagaimana deploy sebenarnya dijalankan?** `cloudbuild.yaml` tidak pernah di-commit dan langkah
   pertamanya (`name: 'bash'`) tampak invalid. Manual `gcloud builds submit`? Trigger dengan inline config?
   Dari mesin siapa?
2. **Di mana env var produksi disimpan** (`OPENAI_API_KEY`, `OPENAI_MODEL_NAME`, `LASTFM_*`)? Secret Manager,
   env Cloud Run manual, atau `.env` yang di-mount? Dan kapan terakhir diubah?
3. **Kenapa `/api/nowplaying` = `off`?** Apakah `LASTFM_*` belum di-set di Cloud Run, atau key/user-nya
   sudah tidak valid? (Perlu cek Cloud Run env/log — dari sini tidak terjangkau.)
4. **Apakah `www.kelanach.xyz` sengaja dibiarkan rusak (525)?** Domain mapping Cloud Run hanya apex?
   Apakah mau redirect `www` → apex di Cloudflare?
5. **Siapa yang membaca metrik Prometheus** (`:3001`) sekarang — ada Grafana/Cloud Monitoring di produksi,
   atau metrik itu hanya artefak dari fase belajar dan tidak dipakai lagi?

---

## 15. Verifikasi vs asumsi

| Klaim | Status | Dasar |
|---|---|---|
| Repo publik, branch `prod` == `main` == `origin` | **[V]** | `git branch -a`, `git rev-list --left-right --count`, GitHub `"isPrivate":false` |
| `.env` tidak pernah masuk git history | **[V]** | `git log --all -- .env` kosong; `git rev-list --all --objects \| grep` kosong |
| `cloudbuild.yaml` tidak pernah di-commit | **[V]** | `git log --all -- cloudbuild.yaml` kosong + `git check-ignore -v` |
| Deploy = Cloud Run asia-southeast1, service `personal-web` | **[V config / U runtime]** | isi `cloudbuild.yaml`; service aktual tak bisa di-describe (tidak ada `gcloud`) |
| Revisi live ≈ commit `7e7b799` | **[A]** | marker `top_artists`/`recent_tracks`/`np-mini` ada di HTML live + `last-modified` aset 2026-06-17 |
| Container port Cloud Run = 3002 | **[U]** | kode hardcode 3002, `cloudbuild.yaml` tanpa `--port`; live jalan ⇒ pasti dikonfigurasi di service |
| Tidak ada database | **[V]** | `go.mod` + grep import; tidak ada kode storage |
| `/metrics` tidak publik | **[V]** | GET live → 404 |
| Penyebab `state:"off"` | **[U]** | butuh akses Cloud Run env/log atau jalan lokal dengan credential |
| Homepage lambat karena Medium | **[A, kuat]** | korelasi: Medium TTFB 1,14 s ≈ TTFB `/` 1,04–1,79 s vs aset statis 0,16 s; kode memanggil sinkron tanpa cache |
| `www` 525 karena domain mapping/cert origin | **[U]** | hanya 525 yang teramati; penyebab di sisi origin tidak bisa diperiksa |
| Trigger CI/CD | **[U]** | tidak ada file CI di repo |
| Retensi/parameter Cloud Run (min-instances, memory, timeout) | **[U]** | tidak ada di config; tidak ada akses `gcloud` |
| Grafana/Prometheus produksi | **[U]** | hanya config lokal di repo |

Catatan metodologis: `gcloud`, Docker, dan GitHub API (rate-limited 403) tidak tersedia/terbatas dari mesin ini,
sehingga semua hal yang butuh kontrol plane GCP ditandai **[U]**, bukan ditebak.

---

## 16. Command log (ringkas)

```bash
# identitas
git remote -v                                  # origin https://github.com/momokii/personal-web-go.git
git branch -a; git status --short --branch     # prod aktif, tree bersih, sinkron origin/prod
git log -5 --oneline --decorate                # HEAD 7e7b799 (2026-06-16)
git rev-list --left-right --count main...prod   # 0	0
git rev-list --all --count                     # 20; first commit 834efd2 2024-12-08
git tag                                        # (kosong)
git ls-files | wc -l                           # 173
git ls-files | grep -Ei 'env|secret|key|cred'  # (kosong)
git log --all -- .env | head                   # (kosong)  → .env tak pernah di-commit
git log --all -- cloudbuild.yaml | head        # (kosong)  → cloudbuild tak pernah di-commit
git check-ignore -v cloudbuild.yaml .env .air.toml   # ketiganya di-ignore
git rev-list --all --objects | grep -Ei '\.env|secret|credential'  # (kosong)

# kualitas (tanpa mengubah repo)
GOFLAGS=-mod=readonly go vet ./...             # exit 0, tanpa output
GOFLAGS=-mod=readonly go build -o /tmp/pw-build-test .   # exit 0, binary 22.148.375 B
git status --short                             # tetap bersih setelah build
find . -name '*_test.go'                       # (kosong) → 0 test
ls -a | grep -iE 'golangci|Makefile|\.github'  # (kosong) → 0 lint/CI config
go list -m -u fiber html/v2 client_golang llmbridge
#  fiber/v2 v2.52.5 [v2.52.16] (deprecated)
#  template/html/v2 v2.1.2 [v2.1.3]
#  client_golang v1.20.5 [v1.25.0]
#  go-llmbridge v0.0.0-20250312154419-1bf9b85ce924

# env: hanya nama key
sed -E 's/=.*/=<REDACTED>/' .env               # OPENAI_API_KEY, OPENAI_MODEL_NAME, LASTFM_API_KEY, LASTFM_USERNAME
wc -l .env                                     # 5

# live (GET/HEAD only)
curl -sSI https://kelanach.xyz/                # 200, server: cloudflare, HSTS 30d, DYNAMIC
curl -sS -D- https://kelanach.xyz/robots.txt   # 200, 2676 B, Cloudflare managed content-signals
curl -sS -o /dev/null -w '%{http_code}' .../sitemap.xml   # 404
curl -sS ... /health                            # 404
curl -sS ... /metrics                           # 404
curl -sS ... /api/nowplaying                    # 200 {"state":"off",...}
curl -sS ... /api/bot                           # 405
curl -sS ... /web/views/modern.html             # 200, 144825 B
curl -sS ... /web/views/                        # 200, 25725 B (index.html lama)
curl -sSI ... /web/public/images/logo-tab.png   # 200, content-length 3318848
curl -sS -H 'Accept-Encoding: gzip, br' ... /   # content-encoding: br (dari edge, bukan origin)
curl -o /dev/null -w '%{time_starttransfer}'    # / : 1.79 / 1.23 / 1.04 s ; css: 0.16 s
curl ... mediumpostsapi.vercel.app/api/kelanach # 200, ttfb 1.14 s, 8531 B
curl -I http://kelanach.xyz/                    # 301 → https://kelanach.xyz/
curl -I https://www.kelanach.xyz/               # 525
dig +short kelanach.xyz A                       # 172.67.155.149, 104.21.80.237 (Cloudflare)
curl -s https://github.com/momokii/personal-web-go | grep isPrivate   # "isPrivate":false
curl -s https://api.github.com/repos/...        # 403 rate limit (tidak dipakai sebagai bukti)
gcloud / docker                                 # tidak tersedia di mesin ini
```

---

## 17. File yang dibaca (path + jumlah baris)

| File | Baris |
|---|---|
| `main.go` | 150 |
| `go.mod` | 34 |
| `go.sum` | 63 |
| `Dockerfile` | 82 |
| `cloudbuild.yaml` | 57 |
| `compose.yaml` | 31 |
| `.air.toml` | 52 |
| `.gitignore` | 6 |
| `.dockerignore` | 37 |
| `README.md` | 22 |
| `internal/handlers/dsahboard.handler.go` | 95 |
| `pkg/lastfm/lastfm.go` | 335 |
| `pkg/medium/medium.go` | 70 |
| `pkg/monitoring/prometheus.go` | 47 |
| `pkg/utils/prompt.go` | 186 (dibaca sebagian: header + struktur) |
| `pkg/prometheus/prometheus.yaml` | 13 |
| `pkg/grafana/datasource.yaml` | 5 |
| `web/views/modern.html` | 2.797 (dibaca sebagian: head, chatbot JS, nowplaying JS) |
| `web/views/error.html` | 62 |
| `web/views/index.html` | 532 (dihitung, tidak dibaca penuh) |

---

## 18. Lima temuan paling penting

1. **Deploy tidak reproducible:** `cloudbuild.yaml` (satu-satunya definisi build+deploy) di-*gitignore* dan
   tak pernah masuk history; seluruh parameter Cloud Run (port 3002, env, resource) hidup di luar repo,
   dan langkah pertama config itu sendiri (`name: 'bash'`) tampak invalid.
2. **`POST /api/bot` adalah proxy OpenAI terbuka** — tanpa auth, tanpa rate limit, tanpa batas riwayat,
   CORS default `*`. Risiko biaya/abuse, bukan sekadar risiko teoretis.
3. **Fitur yang sudah di-deploy tidak berfungsi:** `/api/nowplaying` → `{"state":"off"}` padahal HTML live
   memuat widget dari commit terakhir. Indikasi env drift `LASTFM_*` di Cloud Run.
4. **Homepage bergantung sinkron pada API pihak ketiga tanpa timeout & cache** (`mediumpostsapi.vercel.app`,
   TTFB 1,14 s → TTFB `/` 1,04–1,79 s), ditambah aset 3,3 MB untuk favicon dan 3,4 MB untuk satu gambar —
   satu-satunya halaman publik membawa beban eksternal dan berat aset sekaligus.
5. **Tidak ada jaring pengaman engineering:** 0 test, 0 linter, 0 gate di pipeline, tanpa `recover` middleware,
   tanpa timeout HTTP server, tanpa CSP — semuanya bertumpu pada satu instance Cloud Run yang di-deploy manual.

## 19. Lima pertanyaan untuk manusia

1. Deploy dijalankan bagaimana persisnya (perintah, mesin, config mana) — dan mengapa `cloudbuild.yaml` sengaja/tidak sengaja di-ignore?
2. Env produksi (`OPENAI_*`, `LASTFM_*`) disimpan di mana, dan sejak kapan `LASTFM_*` tidak lagi menghasilkan data?
3. Apakah `www.kelanach.xyz` (525) memang dibiarkan, atau ada rencana redirect `www` → apex?
4. Apakah metrik Prometheus (`:3001`) masih dipakai (Grafana/Cloud Monitoring), atau sudah jadi warisan yang bisa dihapus bersama `compose.yaml`?
5. Untuk chatbot: boleh dibatasi (rate limit + `max_tokens` + batas panjang riwayat) demi biaya, atau memang ingin tetap terbuka untuk publik tanpa batas?
