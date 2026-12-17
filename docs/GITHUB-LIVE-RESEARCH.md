# GITHUB-LIVE-RESEARCH — data GitHub asli untuk Projects yang lebih hidup

Tanggal riset: **2026-12-16** (UTC). Metode: fetch langsung dokumentasi primary
(docs.github.com) + GET read-only ke GitHub REST API untuk akun publik `momokii`.
Token GitHub lokal dari `~/.git-credentials` hanya dipakai untuk GET read-only
(nilai tidak pernah dicetak/ditulis); tidak ada operasi tulis ke GitHub.

Pertanyaan: section **Selected work** saat ini statis. Bisakah memakai data dari akun
GitHub pribadi (`github.com/momokii`) untuk ditampilkan lebih menarik/interaktif, dan
bagaimana arsitektur yang proper?

---

## 0. Ringkasan

1. Akun `momokii` **aktif dan kaya data**: **78 repo publik** (semua non-fork pada
   snapshot), push terakhir **2026-12-16**, profil menyimpan website `kelanach.xyz`.
   7 proyek yang tampil di situs semuanya punya repo publik (`highth`, `zerodrop`,
   `go-codecheck`, `thermavibe`, `grafa-monit`, `go-cli-notes`, `go-sso-web`), tapi
   situs hanya menautkan 3 di antaranya dan kartu proyek tidak menampilkan data repo.
2. **Data yang layak untuk interaksi**: komposisi bahasa (byte), tanggal dibuat /
   `pushed_at`, jumlah commit, rilis terakhir (hanya `go-cli-notes` yang punya release,
   `v2.0.0`), language/primary, dan **78 repo lain** yang lebih baru (Des 2026) — cocok
   untuk explorer "Also on GitHub". Deskripsi repo kosong untuk 2 proyek unggulan
   (Higth, Thermavibe) dan topics kosong untuk semuanya, jadi copy kurasi tetap dipakai.
3. **Arsitektur yang direkomendasikan**: **server-side GitHub client** (Go, stdlib
   `net/http`) dengan cache in-memory + TTL + **conditional request ETag** +
   stale-on-error + refresh background, meniru pola `pkg/medium`; endpoint same-origin
   `GET /api/github`; HTML server-render snapshot; JS hanya enhancement (filter/sort/
   hover) dan **tidak** memanggil `api.github.com` langsung (CSP tetap `'self'`).
4. **Batasan nyata**: unauthenticated rate limit **60 req/jam per IP** dan dari IP
   host ini sudah **habis (403, remaining 0)** saat riset — di Cloud Run egress IP
   dipakai bersama; token server-side (`GITHUB_TOKEN`, read-only) menaikkan ke
   **5.000 req/jam**. Token wajib dianggap rahasia (jangan pernah ke browser/log).
5. Sesuai `spec-driven-development`: turn ini berhenti di **proposal** —
   `spec/SPEC-v2.8-github-live.md` (`Status: proposed`). Belum ada kode diubah.

---

## 1. Fakta API (sumber primer, diverifikasi 2026-12-16)

### 1.1 Rate limit & autentikasi

- **Unauthenticated**: "Unauthenticated requests are associated with the originating IP
  address, not with the user or application that made the request. The primary rate limit
  for unauthenticated requests is **60 requests per hour**."
  — https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api
- **Authenticated**: "All of these requests count towards your personal rate limit of
  **5,000 requests per hour**." (token personal; Apps/OAuth punya limit lain).
  — same URL.
- **Header auth & API version**: `Authorization: Bearer YOUR-TOKEN`,
  `X-GitHub-Api-Version`, `Accept: application/vnd.github+json`;
  "All API requests must include a valid **User-Agent** header."
  — https://docs.github.com/en/rest/using-the-rest-api/getting-started-with-the-rest-api
  · https://docs.github.com/en/rest/authentication/authenticating-to-the-rest-api
- **Conditional request**: "Making a conditional request does not count against your
  primary rate limit if a **304** response is returned and the request was made while
  correctly authorized with an `Authorization` header."
  — https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- **Hindari request paralel** (secondary rate limit): "you should make requests serially
  instead of concurrently" — same URL. Saat kena limit: hormati `retry-after`; kalau
  `x-ratelimit-remaining` = 0 tunggu sampai `x-ratelimit-reset` (UTC epoch seconds) —
  same URL.
- **Pagination**: "For most endpoints, the maximum value of `per_page` is 100."
  — https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api
- **Events**: "The timeline will include up to **300 events**. Only events created within
  the past **30 days** will be included." dan "This API is not built to serve real-time
  use cases. Depending on the time of day, event latency can be anywhere from 30s to 6h."
  — https://docs.github.com/en/rest/activity/events

### 1.2 Bukti empiris (GET read-only ke `api.github.com`, 2026-12-16)

- **Tanpa token** (curl biasa): `GET /users/momokii` → **HTTP 403**,
  `x-ratelimit-limit: 60`, `x-ratelimit-remaining: 0`, `x-ratelimit-reset: 1797434060`
  (reset 2026-12-16T15:14:20Z; request dilakukan 14:50:41Z). Respons juga memuat
  `access-control-allow-origin: *` (CORS terbuka untuk browser, tapi limit berbasis IP
  pengunjung).
- **Dengan token read-only lokal**: `GET /rate_limit` → `core: {limit: 5000,
  remaining: 4997}`; setelah seluruh riset (profil + 78 repo + 7 rincian + languages +
  release + commits + stats + events ≈ 30+ panggilan) sisa **4.787**. Token tidak
  disentuh kode repo dan tidak dicetak.
- `GET /users/momokii` → `login: momokii`, `name: Kelana Chandra Helyandika`,
  `public_repos: 78`, `public_gists: 2`, `followers: 5`, `following: 1`,
  `created_at: 2021-01-25T08:50:19Z`, `blog: https://kelanach.xyz`.
- `GET /users/momokii/repos?per_page=100&sort=pushed&direction=desc` → **78 repo**
  (1 halaman, tanpa `Link`), semuanya non-fork. Total bintang 9 (tertinggi 3 pada
  `go-cleanarch-api-template`; 6 repo lain 1). Bahasa utama repo non-fork: Go 16,
  JavaScript 13, TypeScript 9, Python 9, Shell 7, HTML 7, tanpa bahasa 6, CSS 3,
  Svelte 2, C 1.
- **Events publik** (`/users/momokii/events/public?per_page=100`) → 100 event, semuanya
  `PushEvent`, rentang 2026-12-13→2026-12-15, **92** ke `momokii/t3-brain` + **8** ke
  `artex-lab-setup` (t3-brain tidak muncul di daftar 78 repo publik saat snapshot).
  Events tidak mewakili aktivitas proyek unggulan → jangan jadikan basis utama.
- **Stats endpoints tidak bisa diandalkan**: `GET /repos/momokii/{highth,zerodrop}/stats/commit_activity`
  → **HTTP 202** (masih dihitung, body kosong) pada panggilan pertama;
  `stats/participation` → 200 tetapi `all` berisi 0 untuk `go-codecheck` dan `go-sso-web`
  padahal jumlah commit 7 dan 13. Jangan pakai stats endpoint untuk data kartu.
- **Commit count** via `GET /repos/momokii/{repo}/commits?per_page=1` + header `Link`
  (`rel="last"`, `page=N`) berhasil dan konsisten (lihat tabel §2).
- Rilis terakhir (`GET /releases/latest`): hanya `go-cli-notes` → `v2.0.0`; enam
  lainnya 404 (tidak ada release).

---

## 2. Data proyek unggulan di situs (snapshot 2026-12-16)

Tujuh kartu "Selected work" saat ini semuanya punya repo publik — tetapi situs baru
menautkan repo untuk `highth`, `zerodrop`, `grafa-monit` (`go-codecheck`, `thermavibe`,
`go-cli-notes`, `go-sso-web` hanya punya link site/web).

| Kartu di situs | Repo publik | Bahasa utama | Top bahasa (urutan byte dari `/languages`) | Commit | Dibuat | Push terakhir | ★ | Release | Deskripsi repo |
|---|---|---|---|---|---|---|---|---|---|
| Higth | `highth` | Go | Go, Shell, JavaScript, Python, PLpgSQL, Dockerfile | 39 | 2026-03-19 | 2026-04-23 | 0 | — | **null** |
| Zerodrop | `zerodrop` | Go | Go, TypeScript, HTML, Shell, Makefile, … | 129 | 2026-05-15 | 2026-06-24 | 0 | — | ada (MIT) |
| Codecheck | `go-codecheck` | Svelte | Svelte, Go, TypeScript, NSIS, JavaScript, … | 7 | 2025-06-26 | 2025-08-02 | 1 | — | ada |
| Thermavibe | `thermavibe` | Python | Python, TypeScript, Astro, Shell, CSS, … | 173 | 2026-04-04 | 2026-06-21 | 0 | — | **null** |
| Grafana Monitor Setup | `grafa-monit` | Shell | Shell, Go Template | 47 | 2025-06-01 | 2026-06-04 | 0 | — | ada |
| Go CLI Notes | `go-cli-notes` | Go | Go, Shell, PLpgSQL | 16 | 2026-01-10 | 2026-02-05 | 0 | `v2.0.0` | ada |
| Go SSO | `go-sso-web` | HTML | HTML, Go, JavaScript, CSS, Dockerfile | 13 | 2025-02-12 | 2025-08-28 | 0 | — | ada |

Catatan penting untuk desain:

- **Jangan jadikan bintang/forks sebagai hero metric** — semua proyek 0–1 bintang
  (total seluruh akun 9). Yang kaya dan jujur: **komposisi bahasa**, **tanggal/aktivitas
  terakhir**, **jumlah commit**, **status rilis**.
- Deskripsi repo kosong untuk Higth & Thermavibe; topics kosong untuk ketujuh repo →
  **copy kurasi di kartu tetap jadi teks utama**, data GitHub adalah lapisan fakta
  tambahan (bukan pengganti deskripsi).
- Repo unggulan relatif lebih lama (dibuat 2025–Agu 2026) dibanding repo terbaru akun
  (Des 2026), sehingga explorer "recent repos" memberi nilai tambah nyata.

### 2.1 Repo publik terbaru yang belum tampil di situs (contoh dari 78)

| Repo | Bahasa | Push terakhir | Deskripsi (potong) |
|---|---|---|---|
| `momokii` (profile README) | Python | 2026-12-16 | Profile README for momokii |
| `artex-lab-setup` | Shell | 2026-12-16 | Sandboxed, reproducible ARTEX v0.7.1 lab: pinned commit, per-task egress allowlist, … |
| `kevelry` | TypeScript | 2026-12-14 | Self-hosted CVE intelligence: explainable prioritization, Change Radar, replayable snapshots |
| `shirudo-poc` | Shell | 2026-12-13 | Reproducible Docker + QEMU lab for Shirudo: boot a bpf-next target, … |
| `relay-nest` | TypeScript | 2026-12-12 | Self-hosted WhatsApp operations center for scoped sessions, safe text scheduling, … |
| `boxbox-replay` | TypeScript | 2026-12-05 | Formula-1 telemetry race-replay data-visualization (FastAPI, React) |
| `buktirilis` | Python | 2026-11-23 | Self-hosted Strix-powered security workspace … |
| `agentscope` | Go | 2026-11-01 | Mission control for coding agents — live fleet view, full transcripts, cost tracking … |

(Daftar lengkap 78 repo tersimpan pada respons API saat riset; `pushed_at` terbaru
2026-12-16, sehingga data live akan terasa benar-benar mutakhir.)

---

## 3. Opsi arsitektur (evaluasi)

| Opsi | Konsekuensi | Putusan |
|---|---|---|
| **A. Server-side client + cache + endpoint JSON** (`pkg/github` → `/api/github`; HTML render dari cache; JS enhancement same-origin) | Token tetap rahasia di server; CSP tetap `connect-src 'self'`; request ke GitHub dibatasi (≤ 8–16/jam dengan TTL + ETag 304 gratis saat ber-token); stale-on-error → kartu statis tetap utuh; tidak bergantung rate limit IP pengunjung | **Direkomendasikan** |
| B. Browser memanggil `api.github.com` langsung | CORS memang `*`, tapi unauthenticated 60 req/jam **per IP pengunjung** (1 halaman butuh ±8 request → 13% kuota per kunjungan); token tidak boleh di browser; CSP harus dilonggarkan ke `api.github.com`; pengunjung terpapar ke GitHub | Ditolak |
| C. Snapshot build-time (JSON di-embed saat build) | Nol beban runtime, tetapi stale sampai deploy ulang; tidak "live" | Tidak perlu; copy statis yang sekarang sudah jadi fallback |
| D. GraphQL | Butuh auth; REST sudah cukup untuk field yang dibutuhkan | Tidak dipakai |

### 3.1 Anggaran panggilan (untuk spesifikasi)

- Per refresh: 1× `GET /users/momokii/repos?per_page=100&sort=pushed` + 7×
  `GET /repos/momokii/{repo}/languages` + (opsional) 7× commit count `commits?per_page=1`
  dan 7× `releases/latest` = **8–22 request** per siklus.
- TTL 15–30 menit → 32–44 request/jam (8 panggilan) atau 64–88/jam (22 panggilan) —
  **tanpa token bisa melampaui 60/jam** dari IP bersama Cloud Run; **dengan token
  5.000/jam** sangat aman. Karena itu token server-side (`GITHUB_TOKEN`, read-only)
  direkomendasikan untuk produksi; tanpa token tetap jalan dengan TTL lebih panjang +
  cache stale.
- ETag/`If-None-Match`: 304 tidak dihitung ke primary limit (saat ber-token), tetap
  simpan ETag per URL saat cache di-refresh; request serial (no paralel) sesuai
  best-practice; bila 403/429 hormati `retry-after`/`x-ratelimit-reset` dan pertahankan
  cache terakhir.
- Field yang diambil dari `repos` list (1 request): `name, description, language,
  stargazers_count, forks_count, pushed_at, created_at, updated_at, homepage, topics,
  archived, fork, html_url`. Dari `/languages`: map `{nama: bytes}`. Dari
  `commits?per_page=1` (via Link rel=last): jumlah commit. Dari `releases/latest`:
  `tag_name` bila 200.

---

## 4. Ide tampilan interaktif (berbasis data nyata)

1. **Kartu proyek hidup** (7 kartu yang ada tetap kurasi; data sebagai enhancement):
   - Saat hover/focus kartu (atau tombol "Live repo details"), tampil panel/expander
     dengan: **bar komposisi bahasa** (persen dari byte; CSS segment bar), **commit
     count**, **"last push" relatif** (mis. "8 months ago", dengan tanggal absolut di
     `title`/aria), **latest release** jika ada, **link repo** (semua 7 punya repo).
   - Jika data GitHub tidak tersedia: kartu tetap seperti sekarang (tanpa layout shift).
   - Tooltip/expander wajib keyboard-accessible dan `aria-expanded`/`aria-live` untuk
     nilai saat ini; `prefers-reduced-motion` mematikan transisi.
2. **"Also on GitHub" explorer** (menggantikan/melengkapi kartu CTA "More on GitHub"):
   - Fetch one-time ke `/api/github` (same-origin, cache server) lalu tampilkan grid
     repo publik terbaru (default 6/12, filter: teks + chip bahasa + sort: recently
     pushed / name / stars) — filter murni client-side di data yang sudah diambil,
     sehingga tidak menambah request API.
   - Item menampilkan nama repo, deskripsi (jika ada), chip bahasa + bar, `pushed_at`
     relatif, tautan repo; hanya repo kandidat yang punya deskripsi / bukan repo
     profil; `momokii/momokii`, `personal-web-go`, dan repo unggulan dapat
     di-exclude/opsional.
   - Kosong/error: pesan "GitHub data is unavailable right now" + link profil GitHub;
     tidak pernah crash.
3. **Ringkasan aktivitas GitHub di About/Work** (dari satu panggilan `repos`):
   - "78 public repositories · 16 in Go · last push 2026-12-16" + histogram bahasa
     (CSS bars) atau tahun aktivitas; semua angka diturunkan dari data cache sehingga
     tidak perlu panggilan tambahan.
4. **Progressive enhancement**: server-render snapshot (jika cache ada) ke HTML; JS
   membaca `/api/github` untuk interaksi (filter/sort/expand) dan memperbarui
   nilai; tanpa JS tetap terbaca sebagai daftar statis; CSS/JS memakai `textContent`,
   tidak ada innerHTML dari data GitHub; tidak ada gambar/script eksternal; CSP tetap
   `default-src 'self'` + `img-src` yang ada.

---

## 5. Keamanan, privasi, dan keterbatasan

- Hanya data **publik** (endpoint `/users/momokii/repos`); tidak ada OAuth/login
  GitHub untuk pengunjung, tidak ada akses ke repo privat, tidak ada operasi tulis.
- `GITHUB_TOKEN` hanya di env server (Secret Manager di produksi; opsional untuk
  lokal); **tidak** dikirim ke browser, tidak masuk log, tidak di-commit; token
  sebaiknya read-only (public metadata) dan bisa dirotasi. Rate limit & respons 401/403
  tidak boleh membocorkan token/header.
- Tanpa token: tetap berfungsi, tetapi andalkan cache TTL panjang + stale-on-error;
  jika `x-ratelimit-remaining: 0`, jangan retry sampai `x-ratelimit-reset`.
- Field deskripsi GitHub bisa kosong/berubah; data dapat berisi teks yang harus
  di-escape (template `html/template` + JS `textContent`); URL repo dibentuk dari
  `login`/`name` tervalidasi (`https://github.com/<login>/<name>`), bukan dari
  `homepage` bebas.
- Snapshot di atas adalah titik waktu (2026-12-16): angka bintang/commit/tanggal akan
  berubah; itu justru alasan data di-cache dan ditampilkan dengan label waktu.
- `stats/*` tidak dipakai (202 computing / respons tidak konsisten); events publik
  tidak dijadikan data utama (hanya 30 hari, didominasi 2 repo, latency 30s–6j).

---

## 6. Sumber (semua diakses 2026-12-16)

- https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api
- https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api
- https://docs.github.com/en/rest/using-the-rest-api/getting-started-with-the-rest-api
- https://docs.github.com/en/rest/authentication/authenticating-to-the-rest-api
- https://docs.github.com/en/rest/activity/events
- https://docs.github.com/en/rest/repos/repos
- GitHub REST API (read-only GET, akun `momokii`, snapshot 2026-12-16): `/users/momokii`,
  `/users/momokii/repos?per_page=100&sort=pushed`, `/users/momokii/events/public?per_page=100`,
  `/repos/momokii/{highth,zerodrop,go-codecheck,thermavibe,grafa-monit,go-cli-notes,go-sso-web}`,
  `/repos/.../languages`, `/repos/.../releases/latest`,
  `/repos/.../commits?per_page=1`, `/rate_limit`

---

## 7. Iteration 2 — visibility feedback (2026-12-17)

Umpan balik pengguna setelah implementasi lokal: reload halaman terasa "masih sama saja".
Akar masalahnya bukan fetch/cache (API mengembalikan 7 featured + 30 recent): data GitHub
disembunyikan di balik `<details>` yang terlipat (hanya baris kecil "Repo snapshot · 39
commits · +") dan explorer harus diklik serta berada setelah tujuh kartu tinggi.

Perbaikan presentasi (kontrak API, scoring, dan budget panggilan tidak berubah):

- Panel **Live GitHub** selalu terlihat di tiap kartu proyek: SVG language bar, legend,
  commits, last push relatif, release, dan stars/forks bila > 0.
- Header **Selected work** menampilkan ringkasan live dari snapshot server + anchor ke index.
- Explorer dirender dengan summary + histogram dari snapshot server lalu auto-hydrate
  `/api/github` saat load (tanpa tombol klik); baseline tetap terbaca tanpa JS, sesuai
  prinsip *progressive enhancement* — "a baseline of essential content and functionality"
  dengan pengalaman lebih kaya lewat JS
  ([MDN: Progressive Enhancement](https://developer.mozilla.org/en-US/docs/Glossary/Progressive_Enhancement)).
- Tombol **Try again** dipertahankan untuk kegagalan fetch; snapshot tetap satu-satunya
  sumber data UI.

Sumber utama tetap GitHub REST docs di §6 (rate limit, ETag 304, pagination, repos,
fields) dan data empiris akun `momokii` (§2); tidak ada klaim API baru pada iterasi ini.
