# DESIGN-V2 — "Working Drawings" (arah baru setelah V1 ditolak)

Tanggal: 2026-12-14. Status: diimplementasikan, terverifikasi lewat build/test + screenshot
headless Chromium (desktop 1440 dan mobile 390).

## 0. Kenapa ganti total

V1 ("Working Record": kertas hijau pucat, satu font, ledger teks, tanpa warna/grafis/motion)
ditolak klien: "jelek sekali". Rollback penuh ke `7e7b799` dilakukan sebelum mulai.
Pelajarannya: **terlalu tenang bukan berarti proper** — halaman terbaca seperti dokumen
teks kosong. Arah baru harus punya identitas visual yang jelas: bidang warna besar,
tipografi display yang berani, grafis buatan sendiri, dan satu momen gerak.

## 1. Brief

- Subjek: Kelana Chandra Helyandika, Product Engineer (Jakarta). Backend Go/Node,
  API security, SOAR automation, observability, homelab, thermal printer projects.
- Audiens: hiring manager/senior engineer dalam 30 detik pertama; rekruter; pembaca Medium.
- Tujuan: langsung terlihat "ini engineer sistem yang serius dan punya selera"; bukti
  terukur tetap jadi isi; tetap proper (WCAG 2.2 AA, CWV, reduced-motion, self-host).
- Batasan: Go + Fiber + `html/template`; tanpa framework JS; tanpa CDN; aset self-host;
  semua angka dari CV; build dengan Go 1.21.

## 2. Referensi yang dicari dan dipakai (diverifikasi 2026-12-14)

| Referensi | Yang diambil |
|---|---|
| **Teenage Engineering** — https://teenage.engineering/ | Language produk teknis: label part/annotation, grid, diagram, spesifikasi yang terasa seperti lembar data pabrik, playfulness yang terkendali. |
| **IBM Design Language** — https://www.ibm.com/design/language/ | Sistem 2x grid, tipografi Plex sebagai identitas teknis; disiplin grid dan skala warna. |
| **Awwwards — Portfolio (Des 2026)** — https://www.awwwards.com/websites/portfolio/ | Standar "layak dilihat" saat ini: portfolio award (mis. "Yogi Suria — One Thread", SOTD 14 Des 2026) mengandalkan motion/craft/immersion; tidak boleh datar. |
| **Henry Heffernan** — https://www.henryheffernan.com/ | Creative developer portfolio: satu pengalaman visual yang kuat di awal. |
| **Takuya Matsuyama** — https://www.craftz.dog/ | Situs pribadi hasil tangan: ilustrasi kecil, struktur sederhana, terasa personal. |
| **Maggie Appleton** — https://maggieappleton.com/ | Personal garden bergambar; kekayaan visual tanpa template SaaS. |
| **Kontras sebelumnya** (DESIGN-RESEARCH.md): rauno.me, paco.me, gwern.net, 100r.co | Referensi itu yang mendorong V1 terlalu polos — sekarang dipakai sebagai batas "jangan kelewat tenang". |

Font (Google Fonts metadata + repo google/fonts, 2026-12-14):
- **Archivo** — OFL, axes `wdth` 62–125, `wght` 100–900 (Omnibus-Type). Display + body.
  Digunakan: display `wdth 76–82`, body `wdth 100`.
- **Spline Sans Mono** — OFL, axis `wght` 300–700 (Eben Sorkin, Mirko Velimirović).
  Hanya untuk anotasi gambar, label title-block, tanggal, dan ukuran teknis.
  Sumber: https://fonts.google.com/metadata/fonts/Archivo,
  https://fonts.google.com/metadata/fonts/Spline+Sans+Mono,
  https://raw.githubusercontent.com/google/fonts/main/ofl/archivo/OFL.txt,
  https://raw.githubusercontent.com/google/fonts/main/ofl/splinesansmono/OFL.txt

## 3. Dua pass (frontend-design)

### Pass 1 — draft
Ide: "working drawings / blueprint" — pahlawan biru cyanotype + schematic sistem,
bagian kertas drafting, setiap proyek satu lembar gambar dengan figur SVG, timeline
dimension-line untuk pengalaman, kartu tulisan, penutup biru dengan Ask + footer.

### Pass 2 — review terhadap daftar klise skill
- Klise #2 (near-black + aksen hijau/vermilion): dihindari dengan **biru cyanotype
  (#0A1F4D)** sebagai bidang utama; oranye hanya aksen kecil (marka, pulse, tombol).
- Klise #3 (broadsheet hairline): tidak ada kolom koran; kertas drafting dipakai
  sebagai bidang bersih dengan grid tipis hanya di panel figur.
- Klise #5 (eyebrow ALL-CAPS tiap bagian, meta `·`, `→` di link, mono untuk label kecil):
  tidak ada eyebrow di atas heading; **tidak ada middle dot**; tidak ada panah di link;
  tidak ada `target="_blank"`; mono dibatasi pada anotasi gambar/mesin (konteksnya
  memang gambar teknik), bukan label UI.
- Satu keberanian: **hero schematic + 7 figur proyek** adalah satu sistem grafis;
  sisanya tenang (grid, spacing, tipografi). Motion hanya satu momen masuk (headline
  rise + wire draw + data pulse) dan hover state.
- Semua cap EXERCISE: heading memakai huruf kapital karena lettering gambar teknik,
  bukan sebagai label kecil dekoratif.

## 4. Token final

Warna (kontras dihitung rumus luminans WCAG):

| Token | Hex | Pakai | Kontras |
|---|---|---|---|
| `--blue-900` | `#07183A` | footer | — |
| `--blue-800` | `#0A1F4D` | hero/closing bg | putih 15,23:1; cyan 10,16:1; orange 5,14:1 |
| `--blue-700` | `#0D2B66` | panel di atas biru | cyan 8,60:1 |
| `--blue-600` | `#1546B8` | link di kertas; bar timeline | di kertas 7,23:1; putih 8,08:1 |
| `--cyan` | `#8FD9F2` | anotasi di atas biru | 10,16:1 |
| `--paper` | `#EEF3F7` | latar bagian | ink 15,36:1 |
| `--paper-2` | `#F7FAFC` | panel figur/kartu | — |
| `--ink` | `#0B1B36` | teks di kertas | 15,36:1 |
| `--muted` | `#4B5C78` | catatan, caption | 6,06:1 |
| `--flame` | `#D8410F` | angka besar/aksen di kertas | 4,01:1 (hanya teks besar/grafis) |
| `--orange` | `#FF5B1E` | tombol & aksen di atas biru | ink di atasnya 5,53:1 |
| `--line` | `#C7D4E2` | garis di kertas | non-teks |

Tipografi:
- Hero display: Archivo `wdth 76`, `wght 800`, uppercase, `clamp(52px, 8.3vw, 128px)`, LH .85.
- H2 seksi: Archivo `wdth 80`, `wght 780`, uppercase, `clamp(38px, 5.2vw, 66px)`.
- H3 proyek: Archivo `wdth 88`, `wght 720`, `clamp(30px, 3.2vw, 44px)`.
- Body: Archivo 17,5px / 1,6 (max 52ch untuk deskripsi proyek).
- Anotasi & angka teknis: Spline Sans Mono 9–12px, tracking .05–.14em.
- Font: dua WOFF2 latin self-host (Archivo 90.104 B + Spline Sans Mono 36.476 B),
  Archivo di-preload, `font-display: swap`.

Layout:
- Grid kontainer 1240px, gutter `clamp(20px, 4vw, 56px)`.
- Hero: 12-kolom (copy 7 / diagram 5) + title block 6 sel di bawah (border grid).
- Bagian terang: header seksi (judul kiri, catatan kanan), proyek 2 kolom
  (teks / figur SVG), timeline spans `viewBox 1000x250`, kartu tulisan 2 kolom.
- Penutup biru: CTA kiri, panel Ask kanan; footer biru tua.
- Breakpoint 1020 / 820 / 620px; tanpa horizontal overflow di 1440 & 390.

Perangkat grafis:
- Hero schematic SVG 520×460: 7 node proyek + node "Kelana", wire ortogonal dengan
  animasi gambar + pulse (SMIL animateMotion), node = tautan ke kasus proyek;
  hover node → wire & border oranye. Reduced-motion → pulse disembunyikan, garis statis.
- 7 figur proyek SVG (480×300, gaya grid + garis biru + aksen flame): grafik latency
  Higth, struk QR Zerodrop, editor Codecheck, photobooth Thermavibe, monitor Grafana,
  terminal CLI Notes, hexagon SSO.
- Figur 08: timeline peran per bulan (Feb 2023–Des 2026) dengan cap oranye untuk peran
  yang masih berjalan.

Motion: hanya load hero (rise + draw + fade) dan hover/focus transitions;
`prefers-reduced-motion: reduce` menonaktifkan semuanya.

## 5. Aksesibilitas & proper

- Semua teks memenuhi kontras AA (tabel di atas); focus ring: biru di kertas, oranye
  di atas biru; skip link + `main#main`.
- Urutan heading: 1×h1, h2 per seksi, h3 per proyek/peran; semua SVG informatif
  `role="img"` + `aria-label`; ikon dekoratif `aria-hidden`.
- Tidak ada target non-inline < 24px (dicek otomatis via Playwright); tombol/chip 44–46px.
- Form: `<label for="chat-input">`, `aria-live="polite"`, jawaban model via `textContent`
  (diuji dengan payload `<img onerror>` → tidak dieksekusi).
- Timeline & spans punya teks alternatif (daftar peran di bawahnya).
- `prefers-reduced-motion` diverifikasi (semua animasi `none`, pulse `display:none`).

## 6. Implementasi (file)

- `web/views/modern.html` — halaman baru (inline SVG, data template `{{.Medium}}`,
  `{{.Revised}}`, `{{.GoVersion}}`).
- `web/public/css/site.css`, `web/public/js/site.js`, font WOFF2, `images/{favicon-32.png,
  apple-touch-icon.png, og.png}`.
- `pkg/medium` — `Client` timeout 5 s, TTL 10 mnt, `Cached()`, `Refresh()` background
  (coalesced, stale-on-error); handler tidak pernah menunggu Medium.
- `internal/handlers` — `BuildInfo`, `Sitemap`, `Robots`, pembersihan query link Medium.
- `main.go` — `/assets` static (menutup `/web/views`), `/favicon.ico`, `/robots.txt`,
  `/sitemap.xml`, header `nosniff`/`Referrer-Policy`/`X-Frame-Options`, prefetch Medium
  saat start, `-ldflags` untuk `revised`/`commit`.
- `web/views/error.html` — lembar biru dengan kode status asli.
- Aset lama (`web/public/{css,js,fonts,images,scss}`, `web/views/index.html`) dihapus.

## 7. Verifikasi (2026-12-14)

- `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `go test -race ./pkg/medium ./internal/handlers` — semua lolos (15 test).
- Screenshot Chromium headless (playwright-core + Chromium lokal):
  - desktop 1440×900 fold + seluruh seksi (hero, 7 proyek, experience, writing, closing);
  - mobile 390×844 fold + seksi (work, experience, writing, closing);
  - console errors: `[]`; scrollWidth == innerWidth di 1440 dan 390.
- Interaksi diuji: hover node → wire `rgb(143,217,242)` → `rgb(255,91,30)`; Tab pertama →
  skip link dengan outline 2px; form Ask stubbed → jawaban tampil sebagai teks;
  nowplaying stubbed → "Listening to Feather by Nujabes."; reduced-motion → animasi off.
- Struktur: 1 h1, 0 SVG tanpa nama, 0 target kecil non-inline, semua landmarks/label ada.

## 7.1 V2.1 — konten lama dikembalikan + asisten LLM + audit gerak (2026-12-15)

Umpan balik: chat LLM dengan knowledge base dan informasi umum tentang diri dianggap
hilang terlalu sederhana. Yang dikembalikan di atas desain "Working Drawings":

- **Section About**: dua paragraf bio dari situs lama, panel fakta pribadi (lokasi
  Gemuruh–Banjarnegara–Jawa Tengah, umur, bahasa, pendidikan S1 Unsoed GPA 3.81, SMA,
  email), chip kontak (Email, GitHub, LinkedIn, Medium, Instagram, CV), dan tabel
  **Skills & technologies** (6 baris dari KB + situs lama).
- **Experience**: bullet lengkap tiap peran di dalam `<details>` (Protergo PE, Protergo TW,
  Moladin, BRI, Bangkit) + 3 penghargaan dengan detail.
- **Chat LLM dikembalikan penuh**: log percakapan multi-turn (`role=log`, `aria-live`),
  bubble aman (`textContent`, hanya `**bold**` yang di-parse), 4 saran pertanyaan,
  indikator mengetik, riwayat 10 pesan terakhir dikirim ke `/api/bot` (server tetap
  menambahkan `BASE_KNOWLEDGE` sebagai system prompt), tombol/input disabled saat mengirim,
  pesan error ramah, dan 3 sel KB facts (knowledge base, grounded answers, conversation).
- **Kontak di closing**: fakta Location / Email / Open to di bawah CTA.
- **Hero/title block/OG** diselaraskan: "Product Engineer — Indonesia",
  "Central Java, Indonesia (UTC+7)", JSON-LD dapat `address` + `sameAs` Instagram.

Audit gerak memakai aturan `improve-animations/AUDIT.md` (nilai langsung dari katalog):

| Temuan | Perbaikan |
|---|---|
| Token easing tidak konsisten (`--ease` ad hoc, `ease-out` bawaan) | Tambah `--ease-out: cubic-bezier(0.23, 1, 0.32, 1)`, `--ease-in-out: cubic-bezier(0.77, 0, 0.175, 1)`, `--dur-press: 160ms`, `--dur-enter: 220ms`; hero rise 700ms `--ease-out`, wire draw 900ms, node fade 300ms |
| Tombol/chip tanpa press feedback | `:active { transform: scale(.97) }` dengan transisi `transform 160ms var(--ease-out)`; dimatikan di reduced-motion |
| Pesan chat muncul mendadak | `@keyframes msgin` 220ms: opacity 0→1, `translateY(6px)`→0, `both`; hanya transform+opacity |
| Tidak ada indikator proses ketik | Tiga `.tdot` dengan animasi opacity/translateY 1s ease-in-out, stagger 150ms; reduced-motion: statis |
| Hover/transisi lain | Tidak ada `transition: all`; semua transisi properti eksplisit 160–180ms `ease` (hover warna/border); scroll chat instan (bukan smooth) |
| Reduced motion | Semua animasi baru dinonaktifkan; pulse SMIL disembunyikan; press scale dihapus |

## 7.2 Perbaikan cache aset (2026-12-15)

Laporan klien: section About tampil polos (tanpa grid/panel). Penyebab: HTML V2.1
memakai class baru (`.about-grid`, `.facts`, `.skill-rows`) sementara browser masih
memegang `/assets/css/site.css` lama dari V2.0 — URL aset tidak berversi dan tidak ada
`Cache-Control` eksplisit. Perbaikan:

- `computeAssetVersion()` di `main.go` menghitung sha256 dari `site.css` + `site.js`
  (10 hex pertama) dan menyuntikkannya ke URL aset di HTML, error page, favicon, dan
  apple-touch-icon (`?v=bf1a4c2a73`).
- `Cache-Control`: HTML → `no-cache`; CSS/JS berversi → `public, max-age=31536000, immutable`;
  aset lain di `/assets/` → `public, max-age=86400`.
- Test `TestComputeAssetVersionChangesWithContent` memastikan versi berubah saat CSS berubah.
- Verifikasi Playwright: resource yang diminta adalah `site.css?v=<hash>` dan `site.js?v=<hash>`;
  computed `.about-grid` = `grid / 2 cols`, `.facts` border `1px solid`, `.skill-rows` 2 kolom;
  halaman 404 memakai CSS berversi dan tampil biru/Archivo.

## 7.3 V2.3 — refinement dari 5 catatan klien (2026-12-15)

Sumber: `docs/DESIGN-REFINEMENT-RESEARCH.md`, delta spec `spec/SPEC-v2.3-refinement.md`.

1. **Lebar konten & display type**: `--wrap` 1240 → **1480px**, gutter `clamp(20px, 3.6vw, 64px)`,
   hero grid 7.4/4.6, h1 `clamp(52px, 8.4vw, 120px)`. Terukur: tidak ada clipping
   (`scrollWidth <= clientWidth`) dan tidak ada overflow-x di 320/390/768/1024/1280/1440/1920/2560;
   `.wrap` = 1480px di ≥1544px (sebelumnya 1240px memotong `HELYANDIKA` di ≥1920).
2. **Selected work jadi grid lembar kerja**: 3 kolom (≥1340px), 2 kolom (<1340), 1 kolom (≤760);
   deskripsi dipendekkan ke satu kalimat, caption dihapus (aria-label tetap), stack+chip di foot;
   kartu ke-8 CTA biru `More on GitHub` (span 2 kolom, tanda `K` oranye). Tinggi section work
   turun dari ±3.300px menjadi **±1.700px**; tinggi dokumen desktop 9.140 → ±7.480px.
3. **Foto diri kembali**: `web/public/images/me-portrait.webp` (640×769, 17.794 B, dari
   `gambar.jpg` git HEAD) di About grid 3 kolom (portrait | bio | fakta), `<img alt="Kelana
   Chandra Helyandika" width="640" height="769" loading="lazy" decoding="async">`, frame
   blueprint + caption `Fig. 00`.
4. **Thumbnail Medium**: `cleanLinks` menulis ulang `Image` `/max/1024/` →
   `/v2/resize:fit:320/` (14 KB vs 76 KB; diuji `TestMediumThumbRewrite`); kartu Writing jadi
   horizontal (thumb 156px, grayscale → warna saat hover), `<img alt="" width="320" height="213"
   loading="lazy" decoding="async" referrerpolicy="no-referrer">`; 6/6 gambar ter-load (naturalWidth 320).
5. **Asisten AI dipindah ke atas**: section `#assistant` tepat setelah hero (sebelum About);
   kiri copy + 3 poin KB (`.kb-list`), kanan panel chat biru solid; nav jadi
   Assistant, About, Work, Experience, Writing, Contact; section `#contact` (closing) kini hanya
   CTA + contact facts + footer. Chat multi-turn, saran, XSS-safe tetap lolos tes Playwright.

## 7.4 V2.4 — timeline interaktif, dua foto, chat OpenCode Go, interaktivitas (2026-12-15)

Sumber: `docs/DESIGN-V3-RESEARCH.md`, delta spec `spec/SPEC-v2.4-interactivity.md`.

1. **Timeline Experience interaktif** (HTML/CSS/JS, menggantikan SVG statis): 5 baris peran
   dengan bar `a.tbar` posisi persen (48 bulan, Feb 2023–Des 2026), cap oranye peran aktif.
   Hover/focus menampilkan tooltip (judul, meta, dampak), bar lain diredupkan (opacity .35),
   item peran pasangan disorot (`is-linked`); `Escape` menutup; klik bar melompat ke
   `#role-<slug>` (item peran `:target` highlight oranye); hover item peran menyorot bar.
   Mobile: label baris di atas track, tooltip disembunyikan pada pointer kasar.
2. **Dua foto**: `me-portrait-white.webp` 640×800 (34.432 B, dari `ws.jpg` crop 80px bawah →
   watermark hilang) ditambahkan di `.portrait-stack` About bersama `me-portrait.webp`;
   kedua `<img>` width/height eksplisit + `loading="lazy" decoding="async"`; mobile 2 kolom.
3. **Chat → OpenCode Go**: paket baru `pkg/llm` (`OpenCode.Chat`), endpoint
   `https://opencode.ai/inference/go/openai/v1/chat/completions`, model default
   `deepseek-v4.1-flash`, header `Authorization`, `User-Agent: kelanach-portfolio-assistant/1.0`,
   `x-opencode-session` per percakapan. `main.go` wajib `OPENCODE_API_KEY` (ditambahkan ke
   `.env` lokal dari auth agen; nilai tidak dicetak) + `OPENCODE_MODEL`. Handler: `ChatClient`
   interface, system prompt `utils.BASE_KNOWLEDGE` selalu di depan, role asing dibuang,
   batas 12 pesan / 2000 char per pesan / 8000 total, `session_id` divalidasi/digenerate;
   frontend mengirim `session_id` stabil. go-llmbridge dihapus via `go mod tidy`.
   Uji live: POST `/api/bot` → 200, 1,81 s, konten jawaban nyata dari `deepseek-v4.1-flash`.
4. **Interaktivitas umum**: scroll progress bar 3px via `animation-timeline: scroll(root)`
   (progresif, `@supports`); nav scrollspy `IntersectionObserver` → `aria-current="true"`;
   tombol **Copy email** (Clipboard API + fallback `execCommand` untuk http Tailscale,
   feedback "Copied" 1,6 dtk + `aria-live`); judul kartu proyek berubah biru saat hover.
   `prefers-reduced-motion` mematikan transisi/animasi baru.

## 7.5 V2.5 — review fixes, prompt rewrite, E2E/axe (2026-12-15)

Delta spec: `spec/SPEC-v2.5-fixes-review.md`.

- **Role highlight spacing**: `.role` padding `28px 20px` (mobile `22px 16px`) → garis
  highlight 3px oranye berjarak 20px dari konten (terukur `paddingLeft 20px`,
  `gapContentToEdge 20`).
- **Footer colophon dihapus** (`<p class="foot-meta">` + CSS) — tidak ada "Built with" /
  "Record revised" di halaman; `Revised` tetap di titleblock & sitemap.
- **Satu foto**: About hanya `me-portrait-white.webp` (640×800, alt "Kelana Chandra
  Helyandika"); `me-portrait.webp` dihapus dari `web/public/images` (404); `.portrait-stack`
  dihapus; mobile `max-width: 280px`.
- **Prompt rewrite** (`pkg/utils/prompt.go`): struktur `<<KNOWLEDGE BASE>>` +
  `<<INSTRUCTIONS>>`; peran asisten (bukan Kelana), scope, grounding, anti prompt-injection,
  gaya 2–4 kalimat, bahasa mengikuti pengguna, privasi, fallback email. Test
  `pkg/utils/prompt_test.go`. Verifikasi live: in-scope dijawab akurat, out-of-scope ditolak,
  permintaan system prompt ditolak (3× HTTP 200, 2,4–3,1 s).
- **A11y (axe-core)**: 0 violations (sebelumnya 3 serious: footer link contrast,
  label-content-name-mismatch pada `.tbar--bri`/`.tbar--moladin`, nested-interactive
  `.schematic`). Perbaikan: `.tbar` pakai `<span class="sr">` + tooltip `aria-hidden`,
  `.schematic` `role="group"`, `.titleblock` & `#chat-suggestions` `role="group"`.
  Sisa: incomplete color-contrast (background grid) diverifikasi manual via token kontras.
- **JS chat**: payload riwayat selalu dimulai `user` dan ≤10 pesan (diuji 6 ronde → payload
  terakhir 9 pesan: user,assistant,…,user).
- **CSS dedupe**: grid background `.sheet-dark`/`.ask-panel`/`.project-cta` memakai token
  `--grid-lines` + `--grid-sizes`.
- **README.md** di-refresh sesuai setup sekarang (route, env OpenCode Go, test, catatan aset).

## 7.6 V2.6 — hardening dari code-review (2026-12-15)

Delta spec: `spec/SPEC-v2.6-hardening.md`.

- **`/api/bot` dilindungi**: limiter 15 req / 5 menit per IP (429 JSON), `BodyLimit` 32 KiB
  (413 JSON untuk `/api/*`), CORS allowlist (`CORS_ALLOWED_ORIGINS`, default
  kelanach.xyz + localhost), CSP ketat (tanpa inline script/style; `img-src` self + Medium
  CDN), `/health` 200 `{"status":"ok"}`, timeout Fiber 10s/60s/60s + metrics server
  timeout & graceful shutdown.
- **Dependency**: Fiber v2.52.16, brotli v1.3.0, klauspost/compress v1.21.0, gofiber/utils
  v1.2.0; `go.mod` go 1.25; Dockerfile Go 1.27.5; `govulncheck` → 0 callable vuln.
- **Kebersihan**: `BuildInfo.Commit/GoVersion` dihapus; error asisten di-log
  (`assistant chat failed: …`); `.stroke-accent` dihapus; `.env` tanpa `OPENAI_*`;
  `.gitignore` tidak lagi meng-ignore `.dockerignore`; `og.png` Rev 2026-12-15.
- **Landmark**: `<header>` sebelum `<main>`, `<footer>` setelah `</main>`.
- **Test baru**: `pkg/lastfm` (state machine + cache, 7 test), handler health/log/landmark,
  main limiter/error-handler/origins, dan `e2e/` (Playwright + axe-core, 31 check).

## 7.7 V2.7 — perbaikan review kedua (2026-12-16)

Delta spec: `spec/SPEC-v2.7-review-fixes.md`.

- **Rate limiter per klien di belakang proxy**: Fiber `EnableTrustedProxyCheck` +
  `TrustedProxies` (default GFE `130.211.0.0/22`, `35.191.0.0/16`, loopback; override
  `TRUSTED_PROXIES`) + `ProxyHeader: X-Forwarded-For` + validasi IP. Uji live: 15 req XFF A
  → 400, req ke-16 XFF A → 429, req pertama XFF B → 400.
- **Label metrics terbatas**: `PromMiddleware` memakai `c.Route().Path` (404 → `/`),
  bukan `c.Path()`; test memastikan dua path 404 tidak menambah label.
- **LLM dapat dibatalkan**: `llm.OpenCode.Chat(ctx, …)` + `http.NewRequestWithContext`,
  handler meneruskan `c.UserContext()`; test pembatalan context.
- **Shutdown**: sleep 5 dtk dihapus; budget shutdown 8 dtk (< grace Cloud Run 10 dtk);
  metrics server ikut dimatikan.
- **Metrics bind loopback**: `METRICS_ADDR` default `127.0.0.1:3001`; compose set `:3001`
  + port host `127.0.0.1:3001`; target basi `myapp:3082` dihapus.
- **CORS default produksi** hanya `https://kelanach.xyz` + `www`; origin dev lewat
  `CORS_ALLOWED_ORIGINS`.
- **Log Last.fm bersih**: `*url.Error` di-unwrap → `api_key` tidak pernah ikut ter-log
  (ada test).
- **Docs/Docker**: HEALTHCHECK aktif ke `/health` di :3002; klaim CSP README diperbaiki;
  env baru terdokumentasi.
- **E2E**: tambah cek kontrak server non-LLM (`/health`, CSP/security headers, preflight
  CORS allow/deny) → sekarang **36 check**.
- **Git**: semua perubahan di-commit di branch baru `feat/portfolio-v2` (bukan `prod`,
  tanpa push); `prod` tetap di `7e7b799`.

## 8. Ditunda (di luar perubahan ini)

- CSP header + P0 `/api/bot` (rate limit, body limit, origin allowlist) + `/health`.
- Deploy/commit; CV PDF statis (masih link Drive).
- Halaman `/now` `/uses` `/colophon`, RSS, dark mode.
- Audit axe-core otomatis (belum ada dependensi; pengecekan manual + Playwright di atas).
