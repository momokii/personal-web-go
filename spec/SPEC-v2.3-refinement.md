# Spec Delta: Working Drawings — V2.3 refinement

Status: implemented (2026-12-15)
Basis: `docs/DESIGN-V2.md`, `docs/DESIGN-REFINEMENT-RESEARCH.md`

## Objective

Memperbaiki lima catatan desain dari klien atas halaman V2.1 tanpa membuang identitas
"Working Drawings" (blueprint, Archivo + Spline Sans Mono, token warna & contrast yang
sudah terverifikasi, aset self-host, cache-busting, chat KB multi-turn).

1. Section Selected work terasa terlalu panjang/bertele-tele.
2. Lebar konten relatif viewport terlalu sempit ("aspect ratio content terlalu kecil"),
   dan pada ≥1920px judul `HELYANDIKA` terpotong (`scrollWidth 658 > clientWidth 625`).
3. Foto diri tidak ditampilkan padahal foto itu ada di repo sebelumnya (`gambar.jpg`).
4. Kartu Writing tidak menampilkan gambar artikel Medium padahal API menyertakan `image`.
5. Asisten AI (fitur unggulan berbasis KB) diletakkan di paling bawah, bukan di atas
   seperti pada situs sebelumnya.

## Current behavior

- `--wrap: 1240px` (konten 1128px) di semua viewport ≥1280px; h1 `clamp(52px, 8.3vw, 128px)`
  ter-clip di ≥1920px karena `.line { overflow: hidden }`.
- Selected work: 7 baris penuh masing-masing ~467px di desktop (701–757px di mobile);
  tinggi dokumen desktop 9.140px, mobile 12.997px. Deskripsi 2–3 baris + caption figur.
- About tanpa foto; hanya bio + panel fakta + tabel skill.
- Writing: kartu teks 2 kolom tanpa gambar (API `image` diabaikan).
- Chat berada di section `.closing` paling bawah, bercampur dengan CTA kontak.

## New behavior

1. **Layout & display type**
   - `--wrap: 1480px`, `--gutter: clamp(20px, 3.6vw, 64px)`; hero grid `7.4fr / 4.6fr`.
   - `h1.display` → `clamp(52px, 8.4vw, 120px)`; diverifikasi tidak ter-clip di
     320/390/768/1024/1280/1440/1920/2560px (`scrollWidth <= clientWidth`, no overflow-x).
   - Prosa tetap dibatasi `ch` (about 66ch, desc card ~65ch via kolom).
2. **Selected work menjadi grid lembar kerja 3 kolom**
   - `.project-grid`: 3 kolom ≥1280px, 2 kolom <1280px, 1 kolom ≤760px; gap 20px.
   - Kartu = border 1px, tanpa radius/shadow; figur flush di atas (figcaption dihapus,
     SVG `aria-label` dipertahankan); body: h3, deskripsi satu kalimat, metric ringkas,
     foot row (stack + chip kecil 36px min-height).
   - Deskripsi proyek dipendekkan ke satu kalimat (semua angka/fakta tetap).
   - Kartu ke-8 = CTA biru "More on GitHub" (link github.com/momokii).
   - `id="work-<slug>"` dipertahankan untuk anchor schematic hero.
3. **About dengan foto diri**
   - Grid 3 kolom: portrait (`minmax(0, 280px)`) | bio (`1.05fr`) | fakta (`0.85fr`);
     ≤1120px: portrait+bio lalu fakta full row; ≤720px: 1 kolom.
   - Foto `web/public/images/me-portrait.webp` (640×769, 17.794 B, dari `gambar.jpg`),
     `<img alt="Kelana Chandra Helyandika" width="640" height="769" loading="lazy"
     decoding="async">`, frame border + corner ticks + caption mono "Fig. 00 — Kelana
     Chandra Helyandika".
4. **Writing dengan thumbnail Medium**
   - Handler `cleanLinks` menulis ulang `Image`: prefix
     `https://cdn-images-1.medium.com/max/1024/` → `.../v2/resize:fit:320/` (14 KB vs 76 KB;
     diuji unit).
   - Kartu horizontal: wrapper thumb 156px (3:2, stretch) + body; `<img>` `width=320
     height=213`, `alt=""`, `loading="lazy"`, `decoding="async"`,
     `referrerpolicy="no-referrer"`, grayscale → warna saat hover. Tanpa `Image` → wrapper
     placeholder (tanpa img).
   - Tidak ada perubahan pada layout kartu di mobile (thumb 104px).
5. **Asisten AI jadi section unggulan di atas**
   - Section baru `#assistant` tepat setelah hero, sebelum About:
     grid `0.78fr / 1.22fr` — kiri: headline copy + 3 poin KB (`.kb-list`); kanan:
     `.ask-panel` (biru solid + grid) berisi log chat, 4 saran, form, noscript.
   - Nav: Assistant, About, Work, Experience, Writing, Contact (urutan = urutan halaman).
   - `.closing` (`#contact`) kini hanya CTA + contact facts + footer, dua kolom.
   - JS: panel target `#assistant-panel`; perilaku chat multi-turn/aman tidak berubah.
6. **Docs & cache**: `docs/DESIGN-V2.md` ditambah catatan V2.3; `AssetVersion` tetap
   menghitung hash CSS+JS sehingga versi berubah otomatis.

## Commands

```
Build:  go build ./...
Vet:    go vet ./...
Test:   go test ./... -count=1
Format: gofmt -l .
Run:    OPENAI_API_KEY=local-dev OPENAI_MODEL_NAME=local-dev go run .
```

## Project structure (touched)

```
web/views/modern.html                  section baru #assistant, About + portrait, project grid, post thumb
web/public/css/site.css                wrap/gutter/h1, about 3-col + portrait, project grid, writing thumbs,
                                       assistant grid, contact facts, responsive
web/public/js/site.js                  target panel chat #assistant-panel
web/public/images/me-portrait.webp     foto (WebP 640×769, 17.8 KB)
internal/handlers/dsahboard.handler.go       cleanLinks: rewrite Image Medium → resize 320
internal/handlers/dsahboard.handler_test.go  ekspektasi markup baru + thumbnail + portrait + urutan section
docs/DESIGN-REFINEMENT-RESEARCH.md     sumber primer (baru)
spec/SPEC-v2.3-refinement.md           delta spec (file ini)
docs/DESIGN-V2.md                      catatan V2.3
```

## Code style

```go
// cleanLinks copies posts, strips Medium's tracking query and rewrites the cover
// image to a 320px CDN variant so cards stay light without a second request.
func cleanLinks(posts []medium.Medium) []medium.Medium { ... post.Image = mediumThumb(post.Image) }
```

CSS: token yang sudah ada (`--line`, `--blue-600`, `--paper-2`, `--flame`); spasi 4/8/12/16/24/32;
tanpa nilai arbitrary baru di luar skala; selector mengikuti komponen yang ada.

## Testing strategy

- Go: `go test ./... -count=1` (termasuk test rewrite thumbnail, test urutan section
  Assistant sebelum About di HTML, test attribute `<img ... width="640" height="769"
  loading="lazy">`, test `post-thumb` + `v2/resize:fit:320`).
- Playwright headless (Chromium lokal): lebar 320/390/768/1024/1280/1440/1920/2560 —
  cek `scrollWidth <= clientWidth` untuk h1, `overflowX == false`, tinggi dokumen, jumlah
  kolom grid; cek `<img>` di About punya width/height/lazy & ter-load; cek thumbnail post;
  chat sukses multi-turn & saran; screenshot desktop 1440 (hero, assistant, about, work,
  writing, contact) dan mobile 390 untuk review visual; verifikasi kontras token tak berubah.

## Boundaries

- Always: `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` sebelum
  klaim; angka & fakta dari CV/KB; tetap self-host aset; tetap AA & reduced-motion.
- Ask first: menambah dependency Go/JS; mengubah `Dockerfile`/`cloudbuild.yaml`;
  menyentuh file di luar desain (kecuali rewrite URL gambar Medium di handler + test).
- Never: cetak/ubah `.env` atau secret; POST ke live site; rewrite framework; commit/push/deploy.

## Success criteria

1. `go build`, `go vet`, `go test -count=1` exit 0; `gofmt -l .` kosong.
2. Playwright 320–2560px: `h1` tidak ter-clip, tidak ada overflow-x; lebar `.wrap` = 1480
   pada ≥1544px; tinggi Selected work desktop turun ≥40% dari 7×467px; grid 3/2/1 kolom.
3. About memuat `<img src="/assets/images/me-portrait.webp" ... width="640" height="769"
   loading="lazy" decoding="async" alt="Kelana Chandra Helyandika">` dan gambar ter-load
   (naturalWidth > 0).
4. Setiap kartu post ber-thumbnail memakai URL `v2/resize:fit:320/` + `alt=""` +
   `loading="lazy"` + `width="320" height="213"`; rewrite diuji unit.
5. DOM order: `#assistant` sebelum `#about` sebelum `#work`; nav 6 item sesuai urutan;
   chat multi-turn & saran & XSS-safe masih lolos; `.closing` tak lagi memuat `#chat-log`.
6. Tidak ada teks/aset yang hilang: About bio, fakta, skills, 7 proyek + GitHub CTA,
   5 peran + awards, 6 Medium posts, kontak (Email/GitHub/LinkedIn/Medium/Instagram/CV).
7. Screenshot desktop/mobile direview; console errors kosong; headless test lama (hover
   wire, press feedback, reduced motion) tetap lolos.

## Out of Scope (Deferred)

- P0 security: `/api/bot` rate/body limit, CSP (nanti harus mengizinkan `img-src
  https://cdn-images-1.medium.com`), `/health`.
- Deploy/commit; mengganti foto lain atau menghapus watermark `ws.jpg`; gambar artikel lokal
  (tetap CDN Medium); infinite scroll / arsip Medium; dark mode.

## Open Questions

- Tidak ada yang blocking. Jika klien ingin foto hero (bukan hanya About) atau ingin
  deskripsi Medium ditampilkan juga, itu delta berikutnya.
