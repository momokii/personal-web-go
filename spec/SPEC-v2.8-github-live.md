# Spec Delta: V2.8 — GitHub-backed live project layer

Status: implemented (2026-12-17; disetujui lewat "$implement")
Tanggal: 2026-12-16
Riset: `docs/GITHUB-LIVE-RESEARCH.md`

## Revision 2026-12-17 — visibility pass (UX feedback lokal)

Karena implementasi awal menyembunyikan fakta GitHub di dalam `<details>` yang terlipat
dan explorer baru muncul setelah klik di bawah tujuh kartu, tampilan lokal terlihat hampir
sama saat reload. Revisi ini mengubah presentasi tanpa mengubah kontrak API/scoring/cache:

- Kartu proyek menampilkan panel **Live GitHub** yang selalu terlihat: SVG language bar,
  legend, commits, last push relatif, latest release, stars/forks (bila > 0), link repo.
  Tidak ada `<details>` untuk data repo.
- Header sheet **Selected work** menampilkan baris live dari snapshot server
  (`GitHub live: N public repos · last push … · Browse index`).
- Explorer merender summary + histogram bahasa dari snapshot server, lalu JS
  auto-hydrate `/api/github` sekali saat page load; tombol **Load repositories** dihapus.
  Tombol **Try again** tetap tersedia untuk state error.

## Objective

Membuat section **Selected work** dan eksplorasi proyek tidak lagi statis: ambil data
publik akun GitHub `momokii` lewat server-side client (cache + ETag), lalu tampilkan
fakta nyata secara interaktif (komposisi bahasa, commit count, tanggal push/rilis,
link repo untuk 7 kartu, plus explorer repo publik terbaru yang bisa difilter/di-sort).
Halaman tetap utuh dan secepat sekarang bila GitHub tidak dapat dihubungi.

## Assumptions (koreksi sebelum implementasi)

1. Hanya data publik `github.com/momokii` (endpoint `GET /users/momokii/repos`), tanpa
   OAuth/login pengunjung, tanpa repo privat.
2. Token GitHub read-only (`GITHUB_TOKEN`) tersedia di env lokal/produksi
   (direkomendasikan; tanpa token tetap jalan tetapi TTL lebih panjang & rawan limit
   60/jam per IP — riset menunjukkan IP host ini sudah 0 sisa). Token tidak pernah ke
   browser/log/repo.
3. 7 kartu proyek kurasi tetap menjadi fokus; data GitHub adalah enhancement; copy
   kurasi tetap dipakai karena deskripsi repo Higth/Thermavibe kosong.
4. Situs tetap satu halaman Go+Fiber+SSR; tanpa framework JS/bundler, CSP tetap
   `default-src 'self'` + `img-src` yang ada (tidak ada request browser ke api.github.com).
5. Repo publik akun saat ini 78; daftar "recent" dapat di-exclude: repo profil
   (`momokii`), `personal-web-go`, fork/archived, dan 7 repo unggulan.

## Current behavior

- `web/views/modern.html`: 7 kartu proyek statis (bahasa/stack teks tetap), hanya
  `highth`, `zerodrop`, `grafa-monit` yang punya tautan repo; tidak ada data GitHub.
- `handlers.DashboardView` hanya mengambil Medium dari cache (`pkg/medium`);
  `main.go` tidak punya env GitHub.
- Tidak ada `/api/github`, tidak ada `pkg/github`, CSS belum punya komponen language
  bar / explorer, JS belum memuat data GitHub.
- CSP: `connect-src 'self'`; semua aset/endpoint same-origin.

## New behavior

### 1. Server client `pkg/github` (stdlib `net/http`, tanpa dependency baru)

- Config env: `GITHUB_USERNAME` (default `momokii`), `GITHUB_TOKEN` (opsional, hanya
  server), `GITHUB_API_BASE` (default `https://api.github.com`, untuk test),
  `GITHUB_CACHE_TTL` (opsional; default adaptif: **20 menit bila token ada**, **60 menit
  bila tanpa token**), timeout request 8 detik.
- Total panggilan per refresh = **23** untuk akun saat ini (profile 1 + repos 1 halaman +
  languages 7 + commits 7 + releases 7); maks **25** bila repos butuh 3 halaman
  (`maxRepoPages`). Dengan token (5.000/jam) TTL 20 menit ≈ 69/jam aman. Tanpa token
  (limit 60/jam per IP) TTL 60 menit ≈ 23/jam, menyisakan ruang untuk IP bersama; bila
  403/rate-limit tetap stale-on-error dan tidak retry sebelum reset. Kegagalan generik
  di-backoff 1 menit agar refresh tidak membanjiri upstream.
- Token: untuk lokal, token read-only yang sudah ada di `~/.git-credentials` dapat
  di-inject sebagai env `GITHUB_TOKEN` saat start server dev tanpa ditulis ke repo;
  produksi wajib diisi lewat env/Secret Manager saat deploy. Tidak ada langkah
  provisioning lain yang menghambat pengembangan lokal.
- Request serial (tidak paralel): header `Accept: application/vnd.github+json`,
  `X-GitHub-Api-Version: 2022-11-28`, `User-Agent: kelanach-web/1.0`, dan
  `Authorization: Bearer <token>` hanya bila token ada.
- Endpoint yang dipanggil per refresh (serial, tanpa paralel):
  1. `GET /users/{username}` → `login`, `public_repos`, `followers`, `created_at`
     (hanya field itu yang dinormalisasi).
  2. `GET /users/{username}/repos?per_page=100&sort=pushed&direction=desc` (follow
     `Link` `rel=next` maks 3 halaman) → metadata repo.
  3. Untuk 7 repo unggulan: `GET /repos/{username}/{repo}/languages` (map bahasa: byte),
     `GET /repos/{username}/{repo}/commits?per_page=1` (commit count dari `Link`
     `rel=last`, fallback 1/0), `GET /repos/{username}/{repo}/releases/latest`
     (404 = tanpa release).
- Simpan ETag per URL + `If-None-Match` saat refresh; 304 memakai data lama (tidak
  dihitung ke primary limit saat ber-token). Hormati `retry-after`/`x-ratelimit-reset`
  pada 403/429; jangan retry sebelum reset.
- Cache in-memory + mutex (`Cached()`, `Refresh()` seperti `pkg/medium`):
  background refresh, coalesced, stale-on-error; tidak pernah memblokir render halaman.
- Normalisasi menjadi struct JSON (hanya field publik yang diperlukan):
  ```json
  {
    "username": "momokii",
    "fetched_at": "2026-12-16T15:00:00Z",
    "profile": {"public_repos": 78, "followers": 5, "account_created": "2021-01-25T08:50:19Z"},
    "featured": [{"slug":"higth","repo":"highth","url":"https://github.com/momokii/highth",
      "exists":true,"languages":[{"name":"Go","bytes":91051}],"stars":0,"forks":0,
      "created_at":"2026-03-19T08:24:43Z","pushed_at":"2026-04-23T14:56:59Z",
      "commits":39,"latest_release":null}],
    "recent": [{"name":"kevelry","description":"…","language":"TypeScript",
      "pushed_at":"2026-12-14T…","url":"https://github.com/momokii/kevelry"}]
  }
  ```
- Field `recent` berisi maks **30** repo hasil seleksi + scoring di bagian 5, diurutkan
  skor menurun, dengan field per item: `name`, `description`, `language`, `stars`,
  `forks`, `pushed_at`, `created_at`, `has_homepage`, `has_license`, `score`, `url`
  (payload kecil; target total `/api/github` ≤20 KB sebelum kompresi).

### 2. Handler & endpoint

- `handlers.DashboardView` mengambil snapshot cache GitHub (cache-only, tanpa
  blocking) dan mengirim `GitHub` ke template; `main.go` memanggil `githubClient.Refresh`
  saat startup.
- `GET /api/github` → 200 JSON snapshot di atas (jika cache belum ada: `{"username":"momokii",
  "fetched_at":null,"profile":{},"featured":[],"recent":[]}` + status tetap 200;
  set `Cache-Control` sewajarnya); endpoint ini publik read-only, ikut middleware
  keamanan/CSP/CORS yang ada, tidak memicu panggilan GitHub sinkron.
- `BuildInfo`/template keys tetap kompatibel; tidak ada secret di respons.

### 3. UI interaktif (progressive enhancement, tanpa layout shift)

- **Kartu proyek (7)**: blok statis seperti sekarang tetap; tambahkan tombol/expander
  `<details>` atau toggle `aria-expanded` "Live repo" (JS) yang menampilkan:
  komposisi bahasa (bar CSS + persen + teks SR), commit count, "last push" relatif
  (dengan `<time datetime>`), latest release (jika ada), link repo (semua 7 repo sudah
  terverifikasi ada). Jika `featured` kosong/tidak ada data, tombol tidak dirender.
- **GitHub explorer** di bawah grid proyek (menggantikan kartu CTA "More on GitHub"):
  kontrol `search` (input berlabel), chip filter bahasa (tombol), dan `sort` (select:
  Recently pushed / Name / Stars). Data `recent` diambil JS dari `/api/github`
  (same-origin, one fetch saat section terlihat/klik "Load repositories"); rendering
  memakai `textContent`, URL dibentuk dari nama repo tervalidasi; menampilkan nama,
  deskripsi, bar bahasa, `pushed_at` relatif + tautan repo; item tanpa hasil → pesan
  empty state; error fetch → pesan + tautan profil GitHub (tanpa crash).
- **Ringkasan aktivitas** di header section/profil: `font` ringkas "78 public
  repositories · Go 16 / JavaScript 13 / … · last push …" dari data cache; tanpa
  panggilan tambahan.
- Semua kontrol keyboard-accessible (label, fokus, `aria-pressed` untuk chip),
  `prefers-reduced-motion` mematikan animasi bar; tanpa innerHTML data eksternal;
  tidak ada gambar eksternal.

### 4. Fallback & batasan

- Tanpa token: tetap berfungsi (limit 60/jam per IP → pakai TTL 20 menit dan stale
  cache; jika 403/rate-limit, pertahankan snapshot terakhir, jangan retry sampai reset).
- Tanpa data: kartu tetap statis seperti sekarang + link GitHub; explorer
  menampilkan pesan singkat.
- Tidak memakai endpoint `stats/*` atau `events/public` (tidak stabil / tidak
  representatif, lihat riset).

### 5. Mekanisme seleksi, scoring & tampilan GitHub (eksplisit)

**A. Tujuh kartu kurasi (fixed, tanpa scoring).** Urutan & mapping tetap: Higth→`highth`,
Zerodrop→`zerodrop`, Codecheck→`go-codecheck`, Thermavibe→`thermavibe`, Grafana Monitor
Setup→`grafa-monit`, Go CLI Notes→`go-cli-notes`, Go SSO→`go-sso-web`. Tiap kartu:

- Ambil metadata repo dari snapshot repos-list (satu panggilan); detail bahasa + commit +
  release hanya untuk 7 repo ini. Jika repo 404/archived, kartu tetap tampil statis dan
  blok live-nya disembunyikan.
- Tampilan live: (1) **language bar** — bahasa diurutkan byte menurun, tampilkan 4 bahasa
  teratas + gabungan “Other” bila ada; lebar segmen = byte/total×100, persen dibulatkan
  ke bilangan bulat terdekat untuk label; (2) **commits** — angka bulat dari `Link
  rel=last` (200 tanpa Link = 1; repo kosong 409 = 0); (3) **last push** — `<time
  datetime>` + label relatif via JS (server render tanggal absolut sebagai fallback);
  (4) **latest release** — tag `vX` bila ada; (5) **stars/forks** — hanya dirender bila
  >0 (menghindari deretan “0”); (6) **link repo** — selalu ada untuk 7 kartu.
- Copy kurasi tetap judul/deskripsi utama; data GitHub tidak menimpa deskripsi kurasi.

**B. Explorer “Also on GitHub” (recent) — hard filter + skor deterministik 0–100.**

Hard filter kandidat (semua harus benar):
1. Repo publik dari `/users/{username}/repos`, `fork == false`, `archived == false`.
2. Nama tidak ada di exclude list: `{username}` (= profile repo), `personal-web-go`, dan 7
   nama repo unggulan di atas (manual override list di `pkg/github`, diuji unit test).
3. `description` tidak null dan panjang setelah trim ≥20 karakter (explorer harus terbaca
   dan tidak berisi kartu kosong).

Skor (dihitung server dari satu respons repos-list; **nol panggilan API tambahan**):

| Komponen | Rumus | Maks |
|---|---|---|
| Recency | `55 × max(0, 1 − age_days/180)`, `age_days = max(0, (fetched_at − pushed_at)/24h)` | 55 |
| Description clarity | `20 × min(len(description), 120)/120` | 20 |
| Homepage | `+8` bila `homepage` non-kosong | 8 |
| License | `+7` bila `license.spdx_id` ada dan bukan `NOASSERTION` | 7 |
| Traction | `min(stars, 5) × 2` (forks tidak diberi bobot) | 10 |
| **Total** | dibulatkan 1 desimal | **100** |

Urutan: `score` menurun → tie-break `pushed_at` menurun → `name` menaik. Ambil 30
teratas. `score` ikut di JSON `/api/github` untuk transparansi/test, tetapi tidak harus
terlihat sebagai angka di UI (default sort berlabel “Signal”).

**C. Ringkasan profil (derived, tanpa panggilan tambahan).**
- `public_repos` dan `followers` dari `/users/{username}`; `account_created` dari
  `created_at`; `last_push` = `max(pushed_at)` dari repos-list.
- Histogram bahasa: hitung repo per `language` primary (abaikan null), ambil 8 teratas
  urut jumlah menurun lalu nama menaik; ditampilkan sebagai bar CSS + label jumlah.
- Header explorer: “{public_repos} public repositories · last push {tanggal}” + chip
  bahasa dari histogram.

**D. Interaksi explorer (client-side setelah 1× fetch `/api/github`).**
- Tidak fetch otomatis saat load: tombol “Load repositories” memicu satu kali `GET
  /api/github` (same-origin). Sebelum diklik, hanya link profil GitHub yang tampil.
- Setelah data ada: tampilkan 6 kartu teratas (urut “Signal”); kontrol: input `search`
  (label “Search repositories”, case-insensitive pada name+description), chip bahasa
  (aksesibel, `aria-pressed`, All + bahasa yang ada di kandidat), `select` sort
  ([Signal (default), Recently pushed, Name, Stars]), tombol “Show all N” untuk
  menampilkan seluruh kandidat, dan “Reset filters” saat filter aktif. Filter/sort/search
  murni di memori — tidak ada request jaringan tambahan.
- Kartu explorer berisi: nama repo (link ke `https://github.com/{username}/{repo}`),
  deskripsi, chip bahasa, “pushed {relatif}” dengan `<time datetime>`, dan tanpa
  gambar eksternal. Empty state: “No repositories match those filters.” Error fetch:
  “GitHub data is unavailable right now.” + link profil; tombol dapat dicoba ulang.

**E. Batas & observabilitas.** Data snapshot diberi `fetched_at`; UI menampilkan waktu
relatif dari situ, bukan menjalankan hitung ulang tiap detik. Tidak ada polling otomatis,
tidak ada PII, tidak ada token di JSON/HTML/log; failure GitHub hanya menurunkan UI ke
mode statis (tidak pernah 5xx pada `/`).

## Commands

```
Build:  go build ./...
Vet:    go vet ./...
Test:   go test ./... -count=1
Format: gofmt -l .
E2E:    cd e2e && npm install && npm test   # server harus jalan di :3002
```

## Project structure (touched)

```
pkg/github/github.go            client, cache, ETag, normalize, refresh
pkg/github/github_test.go       httptest: cache/TTL/304/403 retry-reset/pagination/error
internal/handlers/dsahboard.handler.go   GitHub snapshot ke template + handler /api/github
internal/handlers/dsahboard.handler_test.go  kontrak JSON, fallback, escaped output
main.go                         env GitHub, client init, prefetch, route GET /api/github
web/views/modern.html           komponen live card + explorer + ringkasan GitHub
web/public/css/site.css         language bar, chip filter, explorer, expander, responsive
web/public/js/site.js           fetch /api/github, filter/sort, expand cards, a11y
e2e/run.mjs                     stub /api/github; cek explorer, hover/expand, axe, widths
README.md                       env baru + cara kerja cache/token
```

## Code style

```go
type Client struct {
	baseURL  string
	username string
	token    string
	ttl      time.Duration
	http     *http.Client
	mu       sync.Mutex
	cached   *Snapshot
	etags    map[string]string
}
// Refresh fetches serially in the background; 304 reuses the cached payload and
// 401/403/429 never retry before x-ratelimit-reset/retry-after.
```

- Cache/refresh mengikuti pola `pkg/medium` (Cached/Refresh, coalesce, stale-on-error).
- JSON dinormalisasi di Go; template hanya menerima field publik; JS `textContent`.
- CSS memakai token yang ada (`--blue-600`, `--flame`, `--mono`, dsb.), tanpa nilai acak.

## Testing strategy

- `pkg/github`: httptest — sukses (repos + languages + commits + releases), header
  Authorization/User-Agent/Accept/X-GitHub-Api-Version benar, conditional `If-None-Match`
  → 304 memakai cache, 403 dengan `x-ratelimit-reset` tidak retry sebelum reset,
  timeout → stale/fallback, pagination `Link` rel=next, exclude list & normalisasi
  field (tanpa `homepage` bebas), tidak ada token di error/log; TTL adaptif
  (20m dengan token / 60m tanpa token); scoring: hard filter (fork/archived/exclude/
  deskripsi <20), formula 55/20/8/7/10, tie-break pushed_at→name, cap 30 urut skor.
- Handler: `GET /api/github` JSON shape (cache kosong ⇒ payload kosong tetap 200),
  `DashboardView` menampilkan/layang elemen GitHub hanya saat cache ada, escaping data
  repo (nama/deskripsi berisi karakter HTML), tanpa panggilan jaringan sinkron.
- E2E (Playwright + axe): stub `/api/github`; expander kartu menampilkan bahasa/commit/
  release/link; explorer filter/sort/empty/error state; keyboard & focus; axe desktop/
  mobile 0 violation; layout 320–2560; tanpa JS tetap ada link repo; cek tidak ada
  request browser ke `api.github.com`.
- Gate: `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .`,
  e2e/npm test; `govulncheck` tetap 0 callable.

## Boundaries

- Always: rate-limit aware & serial requests, cache dulu, tidak blokir HTML, token
  server-side saja, data publik saja, tanpa dependency Go/JS baru (stdlib + komponen
  yang ada), tetap Go 1.25 directive (Dockerfile 1.27.5), commit hanya di branch fitur
  (`feat/portfolio-v2`, bukan `prod`), tidak push tanpa izin.
- Ask first: menambah dependency; mengubah `cloudbuild.yaml`/deploy; menyimpan token di
  file repo; mengubah CSP untuk mengizinkan origin eksternal; menghapus 7 kartu kurasi.
- Never: mencetak/menulis token ke repo/log/browser; meminta OAuth/password GitHub
  pengunjung; menampilkan data repo privat; POST/PUT/PATCH/DELETE ke GitHub.

## Success criteria

1. `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` bersih;
   `govulncheck` 0 callable; e2e (`npm test`) lulus (axe desktop/mobile 0).
2. Dengan data (token/endpoint tersedia): 7 kartu proyek menampilkan fakta live dari
   repo yang benar (bahasa, commit, pushed_at, release), semua 7 punya tautan repo, dan
   explorer menampilkan repo publik terbaru dengan filter/sort/search yang berfungsi.
3. Tanpa data/API gagal: halaman tetap 200, kartu seperti sekarang, explorer menampilkan
   pesan fallback, tidak ada error console, tidak ada layout shift.
4. Tidak ada request dari browser ke `api.github.com`; CSP/header tetap tanpa origin
   eksternal tambahan; `GET /api/github` tidak memicu panggilan GitHub sinkron dan
   tidak pernah memuat token.
5. Cache menghormati TTL + ETag 304; 403/429 menghormati reset/retry-after; request ke
   GitHub serial; payload `/api/github` dijaga kecil (target ≤20 KB sebelum kompresi,
   `recent` dibatasi) dan snapshot adalah satu-satunya data yang dipakai UI.
6. `docs/GITHUB-LIVE-RESEARCH.md` tetap menjadi rujukan; README mendokumentasikan env
   `GITHUB_USERNAME`/`GITHUB_TOKEN`/`GITHUB_CACHE_TTL` dan perilaku fallback.

## Out of Scope (Deferred)

- OAuth/login GitHub, repo privat, GitHub App, GraphQL, event webhook.
- GitHub omnisearch lintas repo, contribution heatmap tahunan (tidak tersedia dari REST
  tanpa token user-specific), daftar commit per file/kode.
- Mengganti copy kurasi kartu dengan deskripsi repo mentah.
- Deploy/commit ke `prod`/push; mengubah `cloudbuild.yaml`/Secret Manager (token
  produksi disiapkan manual saat deploy).

## Open Questions — rekomendasi default untuk approval

Semua pertanyaan di bawah sudah punya default yang tertulis di spec; jika Anda setuju
(atau menjawab "pakai default"), Plan/Implement langsung mulai tanpa perlu klarifikasi
baru.

1. **Token**: default = `GITHUB_TOKEN` read-only via env server; lokal di-inject dari
   credential yang ada saat start (tidak disimpan di repo), produksi di-set di Secret
   Manager/Cloud Run saat deploy. Tanpa token tetap jalan (TTL adaptif 60 menit).
2. **Konten explorer**: default = `recent` maks 30 kandidat dengan deskripsi, exclude
   `momokii`, `personal-web-go`, fork/archived, dan 7 repo unggulan (bagian 5).
3. **Kartu kurasi**: default = tetap 7 kartu yang sekarang; proyek baru (kevelry,
   relay-nest, agentscope, dst.) muncul di explorer, bukan mengganti kartu kurasi.
4. **Interaksi**: default = expander live per kartu (toggle keyboard-accessible) +
   explorer filter bahasa/sort/search setelah klik “Load repositories” (bukan fetch
   otomatis saat load).
5. **TTL cache**: default = adaptif 20 menit dengan token / 60 menit tanpa token.

## Readiness checklist (status per 2026-12-16, sebelum approval)

- [x] Riset API + data nyata akun tersimpan & bersitasi (`docs/GITHUB-LIVE-RESEARCH.md`)
- [x] Kontrak endpoint, normalisasi JSON, cache/ETag/fallback, batas budget panggilan
- [x] Mekanisme seleksi + formula scoring explorer + aturan tampilan 7 kartu (bagian 5)
- [x] Strategi penanganan token (lokal vs produksi; tanpa token fallback adaptif)
- [x] Strategi testing (unit httptest, handler, e2e/axe) dan gate verifikasi
- [x] Approval manusia atas spec ini (`$implement`, 2026-12-17)
- [x] Kode implementasi + test (2026-12-17; lihat commit dan laporan verifikasi)

