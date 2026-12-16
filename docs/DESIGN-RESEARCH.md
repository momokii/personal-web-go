# DESIGN-RESEARCH — arah desain ulang kelanach.xyz

Riset read-only, 2026-12-14. Tidak ada kode yang diubah. Semua tautan di bawah diambil
langsung (`web_fetch` / `curl` read-only) pada tanggal tersebut; angka kontras dihitung
dengan rumus WCAG 2.x relatif luminans.

Pertanyaan: desain seperti apa yang **modern**, **jarang/unik**, dan **proper**
(tidak "AI slop") untuk portfolio ini?

---

## 0. Ringkasan

1. **"Modern" pada 2026 bukan gaya visual, tapi status platform.** Fitur dianggap aman
   dipakai kalau sudah **Baseline** (`newly available` = interoperable di Chrome/Edge/
   Firefox/Safari; `widely available` = ≥30 bulan setelahnya). Lihat §2.
2. **"Proper" adalah ambang yang terukur**, bukan selera: WCAG 2.2 AA, Core Web Vitals
   (LCP ≤2,5 s · INP ≤200 ms · CLS ≤0,1 pada p75), metadata sosial/SEO yang valid,
   dan `prefers-reduced-motion`. Lihat §1.
3. **"Unik" datang dari materi, bukan dari efek.** Materi yang sudah ada di
   kelanach.xyz sangat khas: backend Go/Node, observability (Grafana, TSDB Higth),
   keamanan/DevSecOps, dan dua proyek yang mencetak QR ke **printer termal**
   (Zerodrop, Thermavibe). Tidak ada portofolio template yang punya itu.
   Lihat §3–§4.
4. **Yang membuat situs ini terbaca templat** adalah strukturnya (hero + typed cursor +
   5 progress-bar skill + grid kartu proyek + 150 `rounded-full` + 39 `shadow-md`),
   bukan palet birunya. Ganti warna tidak akan menolong. Lihat §4.
5. Tiga arah desain dibedakan radikal di §5: **A "Dossier"**, **B "Instrument"**,
   **C "Home" (± IndieWeb)**. Rekomendasi sintesis di §6: **A sebagai kerangka, C
   sebagai isi/arsitektur informasi, satu momen dari B** (trace karier).
6. Roadmap bertahap tanpa rewrite ada di §7; daftar "jangan" ada di §8.

---

## 1. Ambang "proper" yang berlaku sekarang

| Dimensi | Ambang yang berlaku | Sumber (diverifikasi 2026-12-14) |
|---|---|---|
| Aksesibilitas | **WCAG 2.2** — W3C Recommendation (versi terbaru 12 Des 2024; pertama terbit 5 Okt 2023). 9 kriteria baru sejak 2.1, termasuk **2.4.11 Focus Not Obscured (Minimum, AA)**, **2.5.7 Dragging Movements (AA)**, **2.5.8 Target Size (Minimum, AA)**, **3.2.6 Consistent Help (A)**, **3.3.7 Redundant Entry (A)**, **3.3.8 Accessible Authentication (Minimum, AA)**. `4.1.1 Parsing` dihapus. | https://www.w3.org/TR/WCAG22/ · https://www.w3.org/WAI/standards-guidelines/wcag/new-in-22/ |
| Performa (lab & field) | **Core Web Vitals** (stabil): **LCP** mengukur loading (**≤ 2,5 s**), **INP** mengukur interaksi (**≤ 200 ms**), **CLS** mengukur stabilitas visual (**≤ 0,1**), ditargetkan pada **persentil ke-75** pemuatan halaman, dipisah mobile/desktop. | https://web.dev/articles/vitals (diperbarui 31 Okt 2024) · https://web.dev/articles/optimize-lcp (diperbarui 31 Mar 2025) |
| Kompatibilitas | **Baseline**: `newly available` = didukung semua browser inti (Chrome, Edge, Firefox, Safari); `widely available` = 30 bulan setelah tanggal interoperabilitas. Dikelola WebDX Community Group (dimulai tim Chrome). | https://web.dev/baseline |
| Font | `@font-face` yang lambat menunda FCP/LCP; font swap ↔ fallback yang beda metrik → layout shift (CLS). Praktik: `font-display`, preload font utama, `size-adjust` untuk fallback. | https://web.dev/articles/font-best-practices |
| Gerak | Hormati **`prefers-reduced-motion: reduce`** (Baseline *widely available* sejak Jan 2020). Animasi skala/panning besar adalah pemicu vestibular. | https://developer.mozilla.org/en-US/docs/Web/CSS/@media/prefers-reduced-motion |
| Sosial | **Open Graph** mewajibkan 4 properti: `og:title`, `og:type`, `og:image`, `og:url` (opsional: `og:description`, `og:locale`). | https://ogp.me/ |
| SEO | Sitemap protocol: `urlset` → `url` → `loc` (wajib), `lastmod` opsional format W3C Datetime, satu host per file, UTF-8. | https://www.sitemaps.org/protocol.html |
| Structured data | `schema.org/Person` (dipakai 10M+ domain menurut data Google Nov 2026) untuk identitas `name`, `jobTitle`, `url`, `sameAs`. | https://schema.org/Person |
| Kontras | Teks normal 4,5:1; indikator fokus / elemen grafis esensial 3:1 (WCAG 1.4.3, 1.4.11). | https://www.w3.org/TR/WCAG22/ |

Catatan: **INP sudah menggantikan FID**; jangan pakai angka FID (<100 ms) lagi.

---

## 2. Fitur platform yang "modern tapi aman" (2026)

Prinsip: pakai sebagai **enhancement**, bukan dependensi. Kalau fitur berstatus
`newly available`, situs harus tetap utuh tanpa itu.

| Fitur | Status Baseline (MDN) | Untuk apa di sini | Aturan pakai |
|---|---|---|---|
| `oklch()` | *widely available* sejak Mei 2023 | Token warna perseptual (terang/gelap konsisten) | Fallback hex bila perlu; warna final tetap dicek kontras 4,5:1 |
| `text-wrap: balance / pretty` | *widely available* sejak Mar 2024 (`balance` dibatasi beberapa baris: 6 Chromium, 10 Firefox) | Judul & paragraf pendek lebih rapi tanpa spasi manual | Hanya untuk heading/lead, bukan body panjang |
| **Container queries** (`@container`) | didukung browser inti (MDN) | Kartu/rail yang beradaptasi ke kolom, bukan viewport | Jangan jadi alasan memakai kartu |
| **Cross-document View Transitions** (`@view-transition`) | **Baseline 2026, newly available sejak Des 2026** | Transisi antar halaman (`/` → `/now` → `/blog`) tanpa SPA | Wajib same-origin; enhancer opsional; hormati reduced-motion |
| **Scroll-driven animations** (`animation-timeline: view()/scroll()`) | **Baseline 2026, newly available sejak Okt 2026** | Satu momen: timeline karier tumbuh saat masuk viewport | Bungkus `@supports` + `prefers-reduced-motion: no-preference`; konten tetap ada tanpa animasi |
| `fetchpriority="high"` / preload | cek kompatibilitas (Baseline) sebelum diandalkan | Elemen LCP (kalau berupa gambar) | Jangan dipakai untuk semua gambar |
| HTTP `103`/preload, `content-visibility` | bervariasi | Nanti; bukan prioritas | — |

Sumber: MDN `oklch()` · MDN `text-wrap` · MDN *Container queries* · MDN `@view-transition` ·
MDN `animation-timeline` · https://web.dev/articles/optimize-lcp

Tooling bantuan agen yang sekarang resmi: **Modern Web Guidance** (Chrome, v1.0, 200+
panduan review ahli, dikembangkan dengan Mozilla & Microsoft) —
https://developer.chrome.com/docs/modern-web-guidance. Bisa dipasang
(`npx modern-web-guidance@latest install`) kalau mau dipakai saat implementasi nanti.

---

## 3. Lanskap referensi: empat klaster yang layak dilihat

### 3.1 Craft minimalism — portofolio "desainer-engineer" yang tenang

- **https://rauno.me** — Rauno Freiberg. Hampir tanpa dekorasi: nama, satu kalimat
  peran, daftar kecil "Craft / Projects / Field Notes", lalu satu baris manifes
  ("Make it fast. Make it beautiful. …"). Kekuatannya di keputusan detail, bukan di
  jumlah elemen.
- **https://paco.me** — Paco Coursey (webmaster Linear; eks Vercel design system).
  Prosa pendek, lalu daftar proyek dan tulisan sebagai **daftar link polos**, plus
  blok **"Now"** dan "Connect". Tidak ada kartu, ikon, atau bayangan.
- **https://emilkowal.ski** — Emil Kowalski. Dua kolom daftar: Projects, Writing.
  Sama: struktur paling miskin, tipografi paling kaya.

Pelajaran: **hierarki dari ukuran, spasi, dan satu aksen; bukan dari bingkai.**
Tidak ada satu pun dari ketiganya yang memakai grid kartu.

### 3.2 Self-documenting hypertext — kedalaman, bukan hiasan

- **https://gwern.net/design** — halaman desain Gwern.net mendokumentasikan 4 prinsip:
  *aesthetically-pleasing minimalism, accessibility/progressive-enhancement, speed,
  dan "semantic zoom"*. Fiturnya: **sidenote** menggantikan footnote di layar lebar,
  popover/popup pratinjau tautan, bagian yang bisa dilipat, estetika monokrom,
  dropcaps, smallcaps. Semua fitur opsional (progressive enhancement); halaman
  tetap utuh tanpa JavaScript.

Pelajaran: **kedalaman informasi lewat lapisan yang bisa dibuka** (sidenote, detail
`<details>`, popover) adalah identitas yang hampir tidak pernah ditiru portofolio
generator. Cocok untuk orang yang menulis dokumentasi teknis.

### 3.3 The handmade / small web — kepemilikan sebagai identitas

- **https://indieweb.org** — prinsip: *own your domain* sebagai identitas utama;
  publikasikan di situs sendiri lebih dulu; konten milikmu; "design first,
  protocols and formats second".
- **https://nownownow.com/about** — halaman **`/now`**: apa yang sedang difokuskan
  sekarang; "what you'd tell a friend you hadn't seen in a year".
- **https://uses.tech** — direktori halaman **`/uses`**: perangkat keras, software,
  config, editor, server. 888 halaman terdaftar; tag populer: Go, Docker, self-hosted,
  Linux, Homelab, IndieWeb.
- **https://sive.rs** — Derek Sivers. Halaman putih, teks polos, "Everything here is
  100% me, no AI", `/now`, `/about`, artikel bertanggal. Sangat "unstyled" tapi sangat
  konsisten dan mudah dipercaya.
- **https://100r.co** dan **https://wiki.xxiivv.com** — Hundred Rabbits / Devine
  Lu Linvega. Log bulanan bertahun-tahun, wiki, gambar kecil, RSS. Identitas datang
  dari konsistensi jangka panjang, bukan dari satu hero.
- **https://webring.xxiivv.com** — webring ±100 situs pribadi. Pola komunitas
  (bukan iklan) yang membuat situs pribadi terasa "punya tetangga".

Pelajaran: **menyatakan posisi itu sendiri unik.** "Situs ini disajikan oleh binary
Go 3 MB, tanpa CDN, tanpa analytics, semua data dihitung di server" adalah klaim yang
tidak bisa dibuat template.

### 3.4 Galeri penghargaan — bukti tren, dengan peringatan

- **https://www.awwwards.com/websites/portfolio/** — daftar portfolio terbaru
  (Des 2026): "Yogi Suria — One Thread" (Site of the Day 2026-12-14), "Keny Zachelin
  – Portfolio 2026", "Dayeon Choi - Portfolio", dll. Mayoritas berat motion/3D/WebGL.
- **https://minimal.gallery** — taksonomi: Portfolio 1004 situs, Personal 835 situs.
  Lebih dekat ke estetika terang, tipografis, editorial.
- **https://godly.website** — galeri "design inspiration" dengan tag Motion/Web
  Interface/Branding.

Peringatan: galeri mengoptimalkan **kesan pertama 3 detik** untuk juri; itu bukan
definisi *proper* (aksesibilitas, performa, kejelasan isi). Pinjam **struktur**
(mis. grid editorial, daftar tipografis), jangan pinjam beban motion-nya.

### 3.5 Pola yang layak diadopsi (dengan sumber)

| Pola | Contoh terverifikasi | Kenapa cocok untuk Kelana |
|---|---|---|
| Daftar link polos, tanpa kartu | paco.me, emilkowal.ski, rauno.me | Isi proyeknya kuat; bingkai kartu hanya menambah noise |
| `/now` | nownownow.com/about, sive.rs, paco.me | Sudah punya data "sekarang": Last.fm now-playing + artikel terbaru |
| `/uses` | uses.tech, 100r.co | Skill grid sekarang statis & generik; `/uses` jauh lebih jujur dan lebih "engineer" |
| Sidenote / `<details>` | gwern.net/design | Detail teknis arsitektur (SOAR, BRIN, cache-aside) bisa ditaruh di lapisan kedua |
| Kolofon yang jujur | gwern.net/design, sive.rs | Situs yang menjelaskan cara ia sendiri disajikan — pas untuk backend engineer |
| RSS + webring | 100r.co, webring.xxiivv.com | Menandai situs sebagai bagian dari web pribadi, bukan brosur |
| Tanggal eksplisit & arsip | sive.rs, 100r.co, xxiivv | Menunjukkan konsistensi jangka panjang |

---

## 4. Diagnosis kelanach.xyz sekarang

### 4.1 Materi yang sudah khas (jangan dibuang)

- **Proyek dengan angka nyata**: Higth ("50 juta row, 200 ms → <5 ms, BRIN + Redis
  cache-aside"), Codecheck (Semgrep, desktop), Zerodrop (zero-knowledge, QR dicetak
  ke **printer termal**, burn protocol), Thermavibe (webcam + printer termal + QRIS),
  Grafana Monitor Setup, Go CLI Notes.
- **Pengalaman dengan hasil terukur**: "cut error investigation times by 50%",
  "infrastructure 50% smaller", "zero licensing costs", "reduced per-client
  integration development by 100%".
- **Sudah ada dua widget hidup**: `/api/nowplaying` (Last.fm, cache 60 s) dan
  chatbot `/api/bot` (OpenAI + `BASE_KNOWLEDGE`).
- **Menulis**: artikel Medium diambil di setiap `GET /`.
- **Nada**: "code isn't complete until it's documented", homelab, otomasi.

### 4.2 Penanda templat yang harus hilang (bukti dari `web/views/modern.html`)

| Penanda | Bukti |
|---|---|
| Typed-cursor hero ("I'm a …") | `#typedText` (baris 919) + loop JS `typedText` (2245) |
| 5 progress-bar "Skills" | `progress-bar` muncul 5×; skill list statis |
| Grid kartu + hover `translateY(-10px)` + shadow | `.card:hover` (baris ~135), 39 `shadow-md`, 15 `shadow-xl`, 14 `shadow-lg` |
| 150 `rounded-full` (pill untuk semuanya) | hitungan `grep -o rounded-full` |
| Tailwind **JIT CDN** di browser + jQuery CDN + Font Awesome CDN | `<script src="https://cdn.tailwindcss.com">` (baris 12), jQuery 3.6.0 (baris 23) |
| Ikon stok & emoji | ikon Font Awesome untuk semua hal (email, lokasi, LinkedIn, proyek) |
| Tanpa metadata sosial | tidak ada `og:*`, `twitter:*`, `canonical`, JSON-LD |
| 25 `target="_blank"` hanya 2 dengan `rel="noopener"` | hitungan `grep` |
| Favicon 3,3 MB | `web/public/images/logo-tab.png` = 3.318.848 B |
| 4 origin pihak ketiga, tanpa SRI | cdn.tailwindcss.com, code.jquery.com, cdnjs.cloudflare.com, fonts.googleapis.com |

Kesimpulan: **situs ini secara struktural adalah template "portfolio Tailwind"**.
Yang unik (isi) terkubur di bawah struktur yang paling generik (hero → about →
experience → skills → cards → contact). Perbaikan = mengganti **struktur & tipografi**,
bukan mengganti palet.

---

## 5. Tiga arah desain (saling berbeda radikal)

Aturan umum untuk ketiganya (tidak bisa dinegosiasikan, karena ini yang "proper"):
- Body ≥16 px, measure 60–70 karakter; line-height 1.5–1.65.
- Fokus keyboard selalu terlihat (ring 2 px, kontras ≥3:1, tidak tertutup sticky header).
- Target sentuh ≥24×24 px (WCAG 2.5.8) — idealnya 44×44 untuk navigasi utama.
- `prefers-reduced-motion` dihormati; tidak ada autoplay/scroll-jacking.
- Font & CSS di-self-host; tanpa Tailwind CDN / jQuery CDN.
- Semua angka kontras di bawah dihitung dengan rumus WCAG.

### A. "Dossier" — dokumen teknis yang melaporkan cara ia disajikan

**Tesis.** Situs ini sebuah dossier tentang satu engineer yang mengukur pekerjaannya.
Hitam di atas putih, tipografi serif + grotesk, satu aksen sinyal, tanpa kartu.
Yang bikin unik: **fact rail** — kolom kanan yang menampilkan fakta **yang benar-benar
dihitung server** untuk halaman ini.

**Perangkat luar biasa (satu-satunya).** *Fact rail*: di ≥1120 px ada rail 180 px di
kanan kolom 68ch. Isinya fakta nyata, bukan hiasan: durasi handler, versi Go, commit
hash (`-ldflags -X`), tanggal build, status cache Last.fm, jumlah peran/proyek/artikel.
Di bawah 1120 px rail runtuh menjadi catatan inline di bawah seksi. Ia juga menjadi
tempat jujur untuk **kolofon**: "disajikan Go X, dalam Y ms, tanpa CDN".

**Palet** (rasio kontras di atas `paper`):

| Token | Hex | Pakai | Kontras |
|---|---|---|---|
| `--ink` | `#111315` | teks utama | 18,62:1 |
| `--paper` | `#FFFFFF` | latar | — |
| `--muted` | `#6A6F74` | meta, caption | 5,07:1 |
| `--signal` | `#D1430F` | 1 aksen: bullet, link hover, mark | 4,65:1 |
| `--rule` | `#E2E0DB` | garis pemisah tabel (non-teks) | 1,32:1 |
| `--focus` | `#1D4ED8` | focus ring saja | 6,70:1 |

**Tipografi.** **Newsreader** (variable, opsz) untuk display & kutipan; **Instrument
Sans** untuk body/UI; **Geist Mono** hanya untuk literal (`commit 7e7b79`, `go test ./...`,
angka ms). Skala: 64/40 → 28 → 20 → 17 → 14 → 12; display line-height 1,05; body 1,6.
Sentence case di mana-mana (tanpa eyebrow ALL-CAPS).

**Layout.**

```
┌───────────────────────────────────────────────────────────────────────────┐
│ Kelana Chandra Helyandika            Work   Experience   Writing   Ask   │
├───────────────────────────────────────────────────────────────────────────┤
│                                                     │  NOW                │
│ Product engineer, Jakarta.                          │  ♪ track — artist   │
│ I build secure, observable backends in Go           │  ───────────────    │
│ and Node — and write down how they work.            │  3 roles · 2023—now │
│                                                     │  7 projects         │
│ Email ↗   GitHub ↗   CV (PDF)                       │  6 latest posts     │
│                                                     │  ───────────────    │
│                                                     │  served in 14 ms    │
│                                                     │  go1.24 · 7e7b79    │
├───────────────────────────────────────────────────────────────────────────┤
│ Selected work                                                             │
│                                                                           │
│ Higth — time-series store for 50M IoT rows          Go · Postgres · Redis │
│ 200 ms → < 5 ms p95                                       repo ↗          │
│ ─────────────────────────────────────────────────────────────────────────  │
│ Zerodrop — zero-knowledge sharing, QR on thermal   browser crypto        │
│ 0 bytes server-side                                       repo ↗          │
│                                                                           │
├───────────────────────────────────────────────────────────────────────────┤
│ Experience                                   (daftar <ol>, bukan kartu)   │
│ 2025-12 → now   Protergo — Junior Product Engineer                        │
│ 2025-01 → now   Protergo — Technical Writer                               │
│ 2024-02 → 2024-05  Moladin — SDET                                         │
│ ...                                                                       │
├───────────────────────────────────────────────────────────────────────────┤
│ Writing                            (6 artikel, tanggal + judul, server-cache)
├───────────────────────────────────────────────────────────────────────────┤
│ Ask   [ label + input ]                    (chat inline, bukan bubble)    │
├───────────────────────────────────────────────────────────────────────────┤
│ Colophon  This page: Go 1.24 · commit 7e7b79 · served in 14 ms · no CDN…  │
└───────────────────────────────────────────────────────────────────────────┘
```

**Motion.** Tidak ada animasi masuk. Hover = underline/warna. Chat: fade 120 ms.
Now-playing: crossfade 200 ms. (Opsional nanti: `@view-transition` untuk `/now`,
`/uses`, `/blog`; progressive, Baseline 2026.)

**Menolak:** gradient text, typed cursor, skill bar, kartu bergaya `rounded-xl + shadow`,
ikon Font Awesome, semua-ALL-CAPS label, nomor 01/02 dekoratif (nomor hanya di daftar
yang memang urut), kartu dengan bayangan seragam.

**Risiko.** Butuh copywriting yang disiplin (setiap teks harus punya pekerjaan) dan
implementasi tipografi yang rapi; "wow"-nya tenang, bukan untuk juri yang menilai 3 detik.
Mitigasi: fact rail + kolofon adalah objek unik yang dikerjakan dengan sangat benar.

---

### B. "Instrument" — situs sebagai permukaan observability

**Tesis.** Portofolio sebagai instrumen: hero adalah *state* saat ini, karier dibaca
sebagai **trace** (span durations), proyek sebagai **services** dengan hasil terukur.
Bukan grid kartu dashboard — satu dokumen vertikal gelap dengan readout.

**Perangkat luar biasa.** *Experience trace*: satu swimlane per peran, lebar bar
proporsional terhadap durasi nyata (2023-08 → sekarang), dengan callout metrik
("−50% error investigation", "−50% infra", "zero-cost ops") yang menempel pada bar.
Baris bisa difokus keyboard dan menjadi tautan ke `/experience`. Progres bar tumbuh
sekali saat masuk viewport lewat `animation-timeline: view()` — hanya bila
`@supports` + `prefers-reduced-motion: no-preference`; tanpa itu, bar statis.

**Palet** (kontras di atas `bg`):

| Token | Hex | Pakai | Kontras |
|---|---|---|---|
| `--bg` | `#0D1013` | latar | — |
| `--surface` | `#171A1F` | blok readout | — |
| `--text` | `#E9E7E1` | teks | 15,41:1 |
| `--muted` | `#8E949B` | label/axis | 6,22:1 |
| `--copper` | `#E0963F` | aksen utama | 7,81:1 |
| `--live` | `#5CC8A1` | status aktif | 9,28:1 |
| `--rule` | `#262B31` | garis | non-teks |

**Tipografi.** **Bricolage Grotesque** (display, 48–72, optical/width axes) untuk
judul; **Geist** (body 17/1.55); **Geist Mono** untuk semua readout (durasi, tanggal,
commit, metrik). Mono di sini legitimate karena halaman memang berperan sebagai
instrument.

**Layout.**

```
┌─────────────────────────────────────────────────────────────────────────────┐
│ ● LIVE   now playing: <track> — <artist>        last post 2026-11-19        │
├─────────────────────────────────────────────────────────────────────────────┤
│ Kelana Chandra Helyandika           product engineer / jakarta               │
│ Backends that stay cheap, secure and measurable.                           │
├─────────────────────────────────────────────────────────────────────────────┤
│ TRACE   2023 ─────── 2024 ─────── 2025 ─────── 2026 ─────── now            │
│ BRI     ███                                                                 │
│ Moladin     ███                                                             │
│ Protergo         ██████  █████████████████████████████████████████████       │
│          ├ error-investigation −50%   ├ infra −50%   ├ ops zero-cost       │
├─────────────────────────────────────────────────────────────────────────────┤
│ SERVICES                                                                    │
│ Higth        go · postgres · redis      50M rows, <5 ms p95      repo ↗     │
│ Zerodrop     browser crypto             0 bytes server-side      repo ↗     │
│ Codecheck    semgrep desktop            pre-commit scan          site ↗     │
│ Thermavibe   go · qris · thermal        autonomous photobooth    site ↗     │
├─────────────────────────────────────────────────────────────────────────────┤
│ WRITING  2026-11-19  <title>                                                │
│ ASK      [ input ]                                                          │
└─────────────────────────────────────────────────────────────────────────────┘
```

**Motion.** Satu momen (trace draw). Dot `--live` berdenyut hanya saat track benar-benar
`active`. Sisanya diam.

**Menolak:** dashboard card-grid, aksen hijau neon di atas hitam pekat (klise #2 di
skill frontend-design), chrome "terminal", ticker berjalan, jam digital, angka yang
tidak perlu dianimasikan, progress bar 0→100%.

**Risiko.** Paling dekat dengan "portofolio developer kegelapan yang keren" (default
umum), paling sulit dijaga aksesibel (konsentrasi di kontras & fokus), dan trace
proporsional bisa salah data kalau tanggal tidak presisi. Mitigasi: fakta tanggal
harus dari CV, bukan kira-kira; sediakan tabel teks biasa (`<table>` atau `<ol>`) di
`/experience`.

---

### C. "Home" — handmade web, situs sebagai rumah permanen

**Tesis.** Bukan resume deck, melainkan rumah pribadi di domain sendiri: surat
pendek bertanggal, `/now`, `/uses`, `/colophon`, daftar karya & tulisan, RSS, h-card.
Filosofi IndieWeb dijadikan keputusan visual.

**Perangkat luar biasa.** *Surat + "/now"*: 120–160 kata orang pertama, bertanggal,
dengan **sidenote** di margin lebar (bukan footnote) yang membawa bukti/angka; dan
"now strip" di atas yang mengambil data nyata dari cache Last.fm + artikel Medium
terakhir. Di `/now` ada "fokus sekarang" yang di-maintain manual (satu paragraf).

**Palet** (kontras di atas `paper`):

| Token | Hex | Pakai | Kontras |
|---|---|---|---|
| `--paper` | `#F1F1EC` | latar (kertas dingin, bukan krem) | — |
| `--ink` | `#15181B` | teks | 15,73:1 |
| `--muted` | `#5E646A` | meta | 5,28:1 |
| `--cobalt` | `#2B45FF` | aksen/link (risograph blue) | 5,45:1 |
| `--focus` | `#1D4ED8` | focus ring | 6,70:1 |

**Tipografi.** **Fraunces** (variable, opsz + SOFT/WONK; memakai WONK hanya pada
detail italic/judul) untuk display; **Instrument Sans** untuk body; **Geist Mono**
hanya untuk tanggal. Measure 68ch; body 17/1,6; heading Fraunces 44/1,05.

**Layout.**

```
┌──────────────────────────────────────────────────────────────┐
│ Kelana Chandra Helyandika          now  uses  writing  rss   │
├──────────────────────────────────────────────────────────────┤
│                                                              │
│  A quick note, 14 December 2026                              │
│                                                              │
│  I write backends in Go and spend most of my time making     │
│  systems cheaper and more observable.¹                       │
│                                                              │
│  Right now I'm [fokus saat ini].²                            │
│                                            ┌───────────────┐ │
│  Kelana                                      ¹ Protergo…     │ │
│                                             ² /now halaman  │ │
├──────────────────────────────────────────────────────────────┤
│ Work        Higth · Zerodrop · Codecheck · Thermavibe · …    │
│ Writing     2026-11-19  <title>   ·   archive →              │
│ Uses        NixOS/neovim/go/homelab/printer (link)           │
│ Elsewhere   GitHub · Medium · LinkedIn · Email · RSS         │
│ Colophon    how this site is built                           │
│ [webring ← →]                                                │
└──────────────────────────────────────────────────────────────┘
```

**Motion.** Hampir nol. Hover = underline digambar ulang. Opsional `@view-transition`
untuk navigasi multipage.

**Menolak:** hero besar + foto stok, kartu, ikon, animasi; "gradient text"; apapun
yang terasa seperti pitch deck. Tidak ada chatbot mengapung; asisten jadi halaman
`/ask` atau seksi di bawah.

**Risiko.** Kalau tipografi dan tulisan biasa saja, hasilnya terlihat "blog kosong".
Butuh (a) tulisan asli yang bagus, (b) konsistensi memelihara `/now` dan `/uses`,
(c) keberanian merilis halaman yang **tidak** punya hero visual. Tapi ini yang paling
sulit dipalsukan dan paling patuh pada "own your platform".

---

## 6. Sintesis & rekomendasi

Arah **A "Dossier"** paling pas sebagai **kerangka** karena: (i) unit strukturnya
adalah **daftar + tipografi**, yang langsung menghapus 5 penanda templat sekaligus
(typed cursor, progress bar, kartu, ikon, pill); (ii) *fact rail* adalah objek unik
yang hanya mungkin dibuat oleh orang yang benar-benar mengoperasikan backend-nya —
dan itu memang pekerjaan Kelana; (iii) ia paling dekat memenuhi ambang proper tanpa
berlaku syarat (kontras tinggi, tanpa JS untuk konten, tanpa animasi wajib).

Tapi A sendirian bisa terasa "portofolio editorial yang tenang" — sebuah genre yang
juga mulai ramai. Ambil **isi dan arsitektur informasi dari C**: halaman `/now`,
`/uses`, `/colophon`, RSS, h-card, webring opsional, nada "own your domain", dan tanda
tangan "100% ditulis sendiri, tanpa AI". Ini menjadikan situs sebuah *rumah*, bukan
*dokumen* — dan memberi alasan untuk kembali (arsip tulisan, now page).

Ambil **satu momen dari B**: *experience trace* untuk seksi Experience, hanya kalau
bisa dikerjakan dalam ≤150 baris HTML/CSS + progressive enhancement. Kalau tidak,
daftar `<ol>` dari A sudah cukup. Jangan ambil temanya (gelap, readout) — gelap
bukan pilihan di sini, karena materi (observability, log) sudah akan memunculkan
nuansa teknisnya sendiri lewat tipografi dan data.

**Yang saya tidak sarankan:** menjadikan B sebagai arah utama (paling mudah jatuh ke
"dev portfolio dark mode" generik), atau menjadikan C murni tanpa kerangka A (paling
sulit menjaga momen pertama bila tulisan belum banyak).

---

## 7. Roadmap bertahap (belum dikerjakan; menunggu persetujuan)

Diurutkan supaya setiap langkah bisa diverifikasi sendiri. **P0 keamanan dari audit
sebelumnya (`/api/bot`, secret Cloud Run) tetap urutan pertama keseluruhan**; pekerjaan
desain tidak bergantung padanya dan boleh berjalan paralel di branch terpisah.

### Fase 0 — Isi & urutan (tanpa CSS baru)
- Tulis ulang hero: identitas (nama) + kalimat posisi + 3 tautan. Hapus typed string.
- "Selected work": 7 proyek, tiap proyek = judul, satu baris nilai, stack, satu tautan.
- "Experience": `<ol>`/tabel semantik (peran, organisasi, bulan–bulan, satu callout).
- "Skills & Technologies" grid → pindahkan ke `/uses` atau hapus.
- Artikel Medium → tetap daftar tanggal + judul.
- Kriteria terima: tidak ada lagi `progress-bar`, `#typedText`, `.card`, `.social-icon`.

### Fase 1 — Fondasi tipografi & aset
- Self-host **Newsreader** + **Instrument Sans** (+ **Geist Mono** subset), WOFF2
  variable, `font-display: swap`, preload untuk display, ukuran total ≤220 KB.
- Hapus `cdn.tailwindcss.com`, jQuery CDN, Font Awesome CDN, Bootstrap CSS warisan;
  ganti dengan satu file CSS bertoken (custom properties `--ink`, `--paper`, …).
- Hapus `scss/`, CSS/JS yang tidak dipakai (`web/public/css` 760 KB, `js` 656 KB, `scss`
  468 KB, `fonts` 2,9 MB → target total aset situs <500 KB sebelum gambar).
- Gambar: favicon 32×32 + `apple-touch-icon` 180×180 (dari 3,3 MB → <5 KB),
  `defaultprojectimage`/`sso-logo` → AVIF/WebP <100 KB, `width/height` + `lazy`.
- `<head>`: canonical, OG 4 properti wajib, Twitter card, JSON-LD `Person`, `theme-color`.
- Kriteria terima: Lighthouse (mobile) Accessibility ≥95, LCP ≤2,5 s lokal, tidak ada
  request ke domain pihak ketiga selain yang diizinkan eksplisit.

### Fase 2 — Perangkat luar biasa (fact rail / kolofon)
- Go: ukur durasi handler untuk `/`, ukur `time.Since(start)`; `-ldflags -X main.commit` +
  `main.buildTime`; baca `runtime.Version()`; status cache Last.fm (`cacheAge`).
- Kirim sebagai `fiber.Map` ke template; render rail hanya bila nilainya ada.
- Tambah `/health` (sekaligus menutup P0 #4 audit), `sitemap.xml`, `robots.txt` dari Go.
- Kriteria terima: `curl -s https://…/ | grep commit` menampilkan hash build yang sama
  dengan `git rev-parse --short HEAD`; unit test untuk fungsi-fungsi ini.

### Fase 3 — Rumah (multipage)
- `/now`, `/uses`, `/colophon`; RSS/Atom dari daftar artikel (cache yang sama).
- `@view-transition { navigation: auto }` di semua halaman + `@media
  (prefers-reduced-motion: reduce)` menonaktifkan; tidak ada JS router.
- Chatbot jadi seksi `/ask` (atau tetap inline di bawah) dengan `<label for>`,
  `aria-live="polite"`, `maxlength`, dan perbaikan `if (!response.ok)`.
- Webring/badges opsional.

### Fase 4 — Verifikasi proper
- Audit aksesibilitas (axe + keyboard walkthrough), Lighthouse, CWV field setelah
  rilis, uji `prefers-reduced-motion`, uji 320/768/1024/1440.
- Scan: `govulncheck`, `go vet`, `go test ./...`, plus test perilaku untuk handler.

---

## 8. Anti-AI-slop checklist (untuk situs ini)

Diambil dari `~/.agents/skills/frontend-design/SKILL.md`, diterapkan ke konteks ini:

| Pola klise | Di sini |
|---|---|
| Krem `#F4F1EA` + serif kontras tinggi + aksen terakota `#D97757` | Ditolak di A (putih murni, aksen sinyal oranye `#D1430F`) dan C (kertas dingin `#F1F1EC`, cobalt) |
| Nyaris hitam + satu aksen hijau asam/vermilion | Ditolak; B memakai grafit + copper, dan tidak direkomendasikan sebagai arah utama |
| Broadsheet hairline, radius 0, kolom koran padat | Ditolak: A memakai rule hanya sebagai pemisah tabel/daftar, bukan grid koran |
| Kit kartu SaaS: radius sama untuk semua, bayangan abu yang sama | Ditolak eksplisit; tidak ada kartu di A/C |
| Eyebrow ALL-CAPS + meta dipisah `·` + label `WORD — fragment` | Dilarang; semua label sentence case; `·` hanya di readout data yang memang literal |
| Monospace untuk label data kecil | Diizinkan hanya untuk literal (commit, ms, path) di A/C; di B karena halaman = readout |
| `→` ditempel di semua link/CTA | Dilarang; panah hanya untuk tautan keluar (eksternal) dan tidak lebih dari 1 per baris |
| Gradien wash dekoratif / rounded-2xl semua | Ditolak |
| Animasi fade-up tiap seksi / hover di setiap kartu | Ditolak; satu momen saja (trace draw) dan itu opsional |
| Copy generik ("passionate about…", "crafting digital experiences") | Dilarang; angka dan fakta dari CV (contoh: "200 ms → <5 ms p95", "−50% error investigation") |

Dan prinsip "satu keberanian": di A, satu-satunya hal mencolok adalah fact rail dan
ketenangan tipografinya. Di C, satu-satunya hal mencolok adalah surat + sidenote.
Semua elemen lain harus biasa dan disiplin.

---

## 9. Pertanyaan terbuka (untuk manusia)

1. **Pilih arah**: A (Dossier), C (Home), atau sintesis A+C dengan satu momen B?
2. **Blog**: apakah artikel tetap di Medium, atau mulai menulis juga di domain sendiri
   (diperlukan untuk RSS/arsip/webring)? Desain C butuh ini; A bisa jalan tanpa.
3. **Chatbot**: setuju dipindah dari bubble mengapung menjadi seksi "Ask" (inline) atau
   halaman `/ask`? Ini menghapus salah satu penanda templat terbesar dan mempermudah a11y.
4. **Font**: boleh self-host Google Fonts (Newsreader, Instrument Sans, Fraunces,
   Geist Mono — semua open-license, bisa diunduh WOFF2) atau ada preferensi keluarga lain?
5. **Multi-halaman**: apakah boleh menambah `/now`, `/uses`, `/colophon` di handler Go
   (bukan SPA), meskipun `cloudbuild.yaml` / deploy belum dirapikan?
6. **Nada visual**: tetap terang (putih/kertas) atau ingin eksplorasi gelap? (Rekomendasi:
   terang — materi sudah teknis, tidak perlu kostum gelap.)

---

## 10. Sumber (semua diverifikasi 2026-12-14)

**Standar & pedoman**
- WCAG 2.2 (W3C Recommendation 12 Des 2024): https://www.w3.org/TR/WCAG22/
- What's New in WCAG 2.2 (9 SC baru + daftar): https://www.w3.org/WAI/standards-guidelines/wcag/new-in-22/
- Core Web Vitals (LCP ≤2,5 s, INP ≤200 ms, CLS ≤0,1, p75): https://web.dev/articles/vitals
- Optimize LCP (diperbarui 31 Mar 2025): https://web.dev/articles/optimize-lcp
- Best practices for fonts: https://web.dev/articles/font-best-practices
- Baseline (newly available vs widely available, 30 bulan, WebDX): https://web.dev/baseline
- Modern Web Guidance (Chrome, v1.0, 200+ panduan): https://developer.chrome.com/docs/modern-web-guidance
- `prefers-reduced-motion` (Baseline widely available sejak Jan 2020): https://developer.mozilla.org/en-US/docs/Web/CSS/@media/prefers-reduced-motion
- `oklch()` (Baseline widely available sejak Mei 2023): https://developer.mozilla.org/en-US/docs/Web/CSS/color_value/oklch
- `text-wrap` (Baseline widely available sejak Mar 2024): https://developer.mozilla.org/en-US/docs/Web/CSS/text-wrap
- Container queries: https://developer.mozilla.org/en-US/docs/Web/CSS/CSS_containment/Container_queries
- `@view-transition` (Baseline 2026, newly available Des 2026): https://developer.mozilla.org/en-US/docs/Web/CSS/@view-transition
- View Transition API: https://developer.mozilla.org/en-US/docs/Web/API/View_Transition_API
- `animation-timeline` (Baseline 2026, newly available Okt 2026): https://developer.mozilla.org/en-US/docs/Web/CSS/animation-timeline
- Open Graph protocol (4 properti wajib): https://ogp.me/
- Sitemap protocol: https://www.sitemaps.org/protocol.html
- Schema.org Person: https://schema.org/Person

**Praktik web pribadi**
- IndieWeb: https://indieweb.org/
- `/now` page: https://nownownow.com/about
- `/uses`: https://uses.tech/
- Webring xxiivv: https://webring.xxiivv.com/

**Referensi desain (situs nyata)**
- Rauno Freiberg: https://rauno.me/
- Paco Coursey: https://paco.me/
- Emil Kowalski: https://emilkowal.ski/
- Derek Sivers: https://sive.rs/
- Gwern.net — Design Of This Website: https://gwern.net/design
- Hundred Rabbits: https://100r.co/site/home.html
- Devine Lu Linvega (XXIIVV): https://wiki.xxiivv.com/site/home.html

**Galeri (bukti tren, bukan patokan)**
- Awwwards — Portfolio: https://www.awwwards.com/websites/portfolio/
- Minimal Gallery: https://minimal.gallery/
- Godly: https://godly.website/

**Font (spesimen tersedia)**
- Newsreader: https://fonts.google.com/specimen/Newsreader
- Instrument Sans: https://fonts.google.com/specimen/Instrument+Sans
- Geist Mono: https://fonts.google.com/specimen/Geist+Mono
- Bricolage Grotesque: https://fonts.google.com/specimen/Bricolage+Grotesque
- Fraunces: https://fonts.google.com/specimen/Fraunces

**Internal (repo)**
- `docs/SETUP-ANALYSIS.md` — audit teknis read-only 2026-12-14
- `web/views/modern.html` — sumber angka hitungan di §4.2
