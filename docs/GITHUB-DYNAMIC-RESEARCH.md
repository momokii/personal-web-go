# GitHub Dynamic Work — research & design contract

Tanggal: **2026-12-17** · Status: diimplementasikan di branch `feat/portfolio-v2`
Lanjutan dari `docs/GITHUB-LIVE-RESEARCH.md` (API & rate limit) dan `spec/SPEC-v2.8-github-live.md`.

## Pertanyaan

Pengguna ingin bagian GitHub bersifat **dinamis seperti section Medium**: saat ada repo/push baru,
tampilannya ikut berubah. Implementasi sebelumnya memang sudah fetch data asli, tetapi:
- fakta GitHub di kartu "Selected work" tersembunyi di `<details>` terlipat dan kartu masih memakai
  **ilustrasi SVG statis** tujuh proyek lama;
- daftar "Also on GitHub" (explorer) terpisah dan mengulang informasi yang sama;
- karena itu reload terasa "tidak berubah" dan tidak ada overview umum bergambar.

Arah baru: **satu flow** — `GitHub overview` (ringkasan + chart dari seluruh repo publik) lalu
`Selected work` yang **dirender otomatis dari data GitHub** (seperti kartu Medium), tanpa ilustrasi
statis dan tanpa panel explorer yang redundant.

## Sumber primer (diverifikasi 2026-12-17)

- GitHub REST — daftar repository user: field `name`, `description`, `language`,
  `stargazers_count`, `forks_count`, `pushed_at`, `created_at`, `homepage`, `license`,
  `archived`, `fork`, `topics`; query `sort=created|updated|pushed|full_name`, `direction`,
  `per_page` max 100, `page`.
  https://docs.github.com/en/rest/repos/repos?apiVersion=2022-11-28
- GitHub REST — languages per repo (`GET /repos/{owner}/{repo}/languages`, map `{language: bytes}`),
  commits dengan header `Link` untuk jumlah commit, dan latest release
  (`GET /repos/{owner}/{repo}/releases/latest`). Semua field ini dipakai untuk property kartu
  Selected work, hanya diambil untuk repo terpilih (maks 6) agar budget request tetap kecil.
  https://docs.github.com/en/rest/repos/repos
- Rate limit (60/jam unauth per IP, 5.000/jam token), ETag 304 tidak dihitung ke primary limit
  saat authorized, `per_page` max 100, error reset header — sudah terverifikasi di
  `docs/GITHUB-LIVE-RESEARCH.md` §1.1 dari
  https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api dan
  https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- Server-side rendering + progressive enhancement: baseline konten harus tetap berfungsi dan
  pengalaman lebih kaya diberikan lewat JS; dengan begitu data GitHub tetap terbaca tanpa fetch
  client-side dan tanpa ketergantungan API di browser.
  https://developer.mozilla.org/en-US/docs/Glossary/Progressive_Enhancement
- Charts harus punya alternatif teks setara: WCAG 2.2 SC 1.1.1 — "All non-text content that is
  presented to the user has a text alternative that serves the equivalent purpose".
  https://www.w3.org/WAI/WCAG22/Understanding/non-text-content.html
- Metodologi "repository pulse": karena `/users/{username}/events` hanya 300 event/30 hari dan
  stats endpoint tidak andal (202/sering nol, lihat riset sebelumnya), chart memakai
  `pushed_at` per repo: setiap bar = jumlah repo yang **latest push-nya** jatuh di bulan itu.
  Label UI menjelaskan definisi ini agar tidak dibaca sebagai jumlah commit.

## Data live saat implementasi (snapshot 2026-12-17)

- 78 public repositories; total 9 stars, 6 forks (di data list); 10 primary language unik di data
  mentah; 13 repo berlisensi, 2 berhomepage, 1 bertopics.
- Repo yang muncul di puncak skor saat ini (contoh dari cache live): `kevelry` (TypeScript),
  `shirudo-poc` (Shell), `relay-nest` (TypeScript), `boxbox-replay` (TypeScript),
  `artex-lab-setup` (Shell), `pilar-kit` (HTML) — semuanya punya deskripsi dan push terbaru.
- Konsekuensi: scoring murni berbasis metadata membuat proyek lama tanpa deskripsi (mis.
  `highth`/`thermavibe`) tidak masuk otomatis; ini disengaja agar kartu selalu punya konten
  bermakna dan benar-benar dinamis mengikuti repo yang aktif. Tidak ada pin/boost tersembunyi.

## Design plan (pass 1)

**Brief**: portfolio "Working Drawings" bergaya blueprint; bagian Work harus terasa seperti
*instrument sheet* yang hidup, bukan grid kartu SaaS generik.

**Token (memakai ulang yang ada, tanpa warna baru)**:
- paper `#EEF3F7`, paper-2 `#F7FAFC`, ink `#0B1B36`
- blue-600 `#1546B8`, blue-800 `#0A1F4D`, cyan `#8FD9F2`
- flame `#D8410F`, orange `#FF5B1E`, rule `#C7D4E2`
- Type: **Archivo** (display/condensed, judul repo, angka ledger) + **Spline Sans Mono**
  (label plot/axis/data teknis yang memang fungsional).

**Layout / wireframe**:

```
[Open source]                              [GitHub live: 78 public repos · last push ...]
┌─ Fig. 09 — GitHub overview ─────────────────────────────────────────────────────┐
│ 78 public repos | 39 pushed 12mo | 4 languages | 40 stars   [All repos on GitHub] │
│ ┌─ Repository pulse (12 monthly bars) ─────────┐ ┌─ Language mix (top 8 bars) ─┐ │
│ │  10                                         │ │ Go        ████████████  16   │ │
│ │  ▁▂▃▅ ... ██  Dec (peak = orange)           │ │ JavaScript █████████     13   │ │
│ │  J F M A M J J A S O N D                   │ │ ...                          │ │
│ │  each bar = repos whose latest push month  │ └──────────────────────────────┘ │
│ └──────────────────────────────────────────────┘                                  │
└──────────────────────────────────────────────────────────────────────────────────┘

[Selected work]  Auto-ranked from public repositories ...        (01–06)
┌─ 01 | github.com/momokii/kevelry        [TypeScript] ─┐ ┌─ 02 ... ────────────┐
│ kevelry                                                │ │ ...                  │
│ Description from GitHub (2–3 lines)                    │ │                      │
│ ┌ live signature panel ──────────────────────────────┐ │ │                      │
│ │ SVG language bar + legend % per bahasa              │ │ │                      │
│ │ Commits 112 | Last push 3 days ago                  │ │ │                      │
│ │ Latest release v1.4.0 | Since Nov 2026              │ │ │                      │
│ └─────────────────────────────────────────────────────┘ │ │                      │
│ [Live site] [Repository]                                │ │                      │
└─────────────────────────────────────────────────────────┘ └──────────────────────┘
```

**Alignment**: ledger kiri/kanan pada grid; judul bagian rata kiri; kartu rata kiri; plot
memakai baseline bawah yang sama untuk semua kolom.

**Prinsip keunikan**:
- Satu momen visual utama = **pulse plot** bergaya plotter blueprint (bar rgba, peak orange,
  grid halus) bersanding dengan ledger bahasa; bukan kartu statistik bulat/shadow.
- Kartu = **drawing plate** bernomor 01–06 (urutan ranking memang sequence) dengan label path
  repo, panel signature ber-grid, border siku; tanpa ilustrasi SVG statis proyek lama.
- Tidak ada panel explorer kedua; overview dan selected work punya peran berbeda dan tidak
  menduplikasi daftar yang sama.

## Review plan (pass 2 — sebelum koding)

- Risiko generik: grid kartu + bar chart bisa jadi template dashboard. **Revisi**: kartu tidak
  memakai thumbnail/gambar statis; identitas kartu digantung pada tipografi nama repo, nomor
  plate, path repo, dan signature bahasa/commit/waktu yang digambar sebagai panel teknis;
  overview memakai satu field pulse bergaya lembar ukur dengan tick label bulan dan ledger
  kecil, bukan KPI card berjajar.
- Risiko kepadatan (terutama mobile): 12 kolom pulse + mix list harus stack rapi; overview
  grid jadi 1 kolom < 980px, stat 2 kolom di mobile, kartu 1 kolom ≤ 900px; nama repo panjang
  `overflow-wrap:anywhere`.
- Risiko aksesibilitas grafik: semua SVG dekoratif `aria-hidden`, setiap chart punya teks
  setara `.sr` + angka terlihat; kontras dicek axe desktop/mobile; tanpa inline style (CSP).
- Copy: label metodologi "latest push per month", "primary language"; empty/fallback menyebut
  apa yang terjadi dan ke mana harus pergi (GitHub profile).

## Scoring & properties (implementasi)

**Eligibility Selected work**: repo publik dari `/users/{username}/repos?per_page=100&sort=pushed`,
bukan fork/archived, bukan repo profil (`username`) dan bukan `personal-web-go`, serta
`description` setelah trim ≥ 20 karakter.

**Score 0–100** (dihitung dari satu respons repos-list; tanpa panggilan tambahan):
- Recency 55: `55 × max(0, 1 − age_days/180)`, `age_days = max(0, (fetched_at − pushed_at)/24h)`
- Description clarity 20: `20 × min(len(description), 120)/120`
- Homepage 8: `+8` jika homepage non-kosong
- License 7: `+7` jika `license.spdx_id` ada dan bukan `NOASSERTION`
- Stars 10: `min(stars, 5) × 2`
- Total dibulatkan 1 desimal; sort score desc → `pushed_at` desc → `name` asc; ambil **6 teratas**.
- Detail (languages bytes, jumlah commits via `Link rel=last`, latest release) diambil **hanya
  untuk 6 repo terpilih**; 404/409 ditangani sebagai data kosong/0, error lain → stale cache.

**Property kartu Selected work**: `rank`, `name`, `url`, `description` (tidak dimanipulasi),
`homepage` (hanya http/https valid), `license` (SPDX), `language` primary, `languages[]`
(top 4 + Other, byte/percent/start untuk SVG), `commits`, `stars`, `forks`, `created_at` +
label absolut, `pushed_at` + label relatif (`<time datetime>`), `latest_release` (jika ada),
`score`. `languages` dan `latest_release` ditampilkan hanya bila ada; stars/forks hanya bila >0.

**Overview** (semua dihitung dari repos-list, nol request tambahan): `total_stars`,
`total_forks`, `active_last_12_months` (repo non-fork/archived dengan push ≥ fetchedAt − 1 tahun),
`languages_used`, `pushed_by_month` (12 bulan kalender terakhir; `FullLabel`, `Count`,
`Percent` relatif ke puncak, `Peak`), `top_languages` (8 teratas; `Count`, `Share`,
`BarPercent` relatif ke puncak). Ringkasan teks `.sr` dibangkitkan server untuk kedua chart.

**Budget**: profile 1 + repos 1–3 halaman + 6×3 detail = **20 request** untuk akun saat ini
(22 bila repos butuh 3 halaman) per refresh; TTL adaptif tetap 20 menit dengan token /
60 menit tanpa token; ETag/304 reuse, serial, rate-limit reset, stale-on-error, backoff 1 menit
tidak berubah.

## Sumber halaman / artefak

- `docs/GITHUB-LIVE-RESEARCH.md` — riset API awal + data empiris + keamanan token.
- `spec/SPEC-v2.9-dynamic-work.md` — delta spec implementasi ini.
- `web/views/modern.html` — overview + loop `Selected` (tanpa ilustrasi statis / explorer).
- `pkg/github/github.go` — scoring, overview, detail 6 repo dinamis, kontrak JSON `/api/github`.


---

## 8. Iteration 3 — hover/focus detail popovers + Medium warm-up (2026-12-18)

**Umpan balik pengguna:** overview chart/list perlu interaksi hover pop-up seperti timeline
karier; selected work list juga perlu lebih menarik; bagian Medium tiba-tiba kosong.

**Temuan:**
- Data overview sebelumnya hanya `count`; popover informatif butuh nama repo per bucket.
  `MonthCount.Repos` dan `LanguageCount.Repos` ditambahkan dari repos-list yang sama
  (nol request tambahan; payload tetap kecil). Breakdown skor (`ScoreParts`: recency,
  description, homepage, license, stars) ditambahkan ke tiap `SelectedRepo` agar popover
  kartu menjelaskan **mengapa** sebuah repo terpilih, bukan sekadar menampilkan angka.
- Medium kosong bukan karena API mati: `mediumpostsapi.vercel.app` merespons normal
  (±1,3 dtk), tetapi cache in-memory kosong tepat setelah proses restart sementara
  `DashboardView` merender dari cache dan `Refresh` berjalan di background; pengunjung
  pertama setelah restart melihat empty state. Perbaikan: main melakukan warm-up sinkron
  `GetMediumProfileData("kelanach")` sebelum server mulai listen (timeout tetap 5 dtk),
  sehingga load pertama setelah restart sudah berisi 6 post.
- Interaksi popover mengikuti pola timeline karier dan WCAG 2.2 SC 1.4.13 *Content on
  Hover or Focus*: **Dismissible** (Escape via `is-tip-dismissed`, tetap fokus), **Hoverable**
  (`pointer-events: auto` saat terlihat; popover adalah descendant host sehingga hover tetap),
  **Persistent** (selama fokus/hover). https://www.w3.org/WAI/WCAG22/Understanding/content-on-hover-or-focus.html
  Tooltip juga punya teks setara `.sr` untuk chart/angka (SC 1.1.1) dan disembunyikan di
  `(hover:none), (pointer:coarse)` serta ≤760px agar tidak overflow di mobile.

**Implementasi UI:**
- `.pulse-trigger` (tombol per bulan) → popover bulan + jumlah repo + daftar nama repo.
- `.mix-trigger` (tombol per bahasa) → popover bahasa + jumlah + share % + daftar nama repo.
- `.work-score` di kartu Selected work → popover breakdown skor (Recency/Description/
  Homepage/License/Stars) + total.
- Semua SSR; JS hanya menangani Escape/dismiss state dan waktu relatif. Tidak ada fetch
  browser baru.
