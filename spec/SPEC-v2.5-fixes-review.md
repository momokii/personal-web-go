# Spec Delta: V2.5 — review fixes, prompt & E2E hardening

Status: implemented (2026-12-15)
Basis: `spec/SPEC-v2.3-refinement.md`, `spec/SPEC-v2.4-interactivity.md`, `docs/DESIGN-V2.md`

## Objective

Menutup catatan klien + hasil code-review/e2e:

1. Highlight peran (`:target` / `.is-linked`) terlalu mepet ke kiri — konten menempel
   pada garis oranye.
2. Footer colophon line ("Built with go1.27.5 … Record revised …") tidak perlu ditampilkan.
3. Prompt asisten (`pkg/utils/prompt.go`) perlu disusun ulang mengikuti praktik baik:
   struktur jelas, grounding ketat, ketahanan prompt-injection, gaya/jawaban konsisten.
4. Foto: cukup satu — **foto kemeja putih** (`me-portrait-white.webp`); foto kedua
   (`me-portrait.webp`) dihapus.
5. Code review dua sumbu (Standards & Spec) atas working tree vs `7e7b799` + audit E2E
   (axe-core, interaksi, responsif, reduced-motion, prompt live).

## Current behavior

- `.role` padding vertikal saja (`padding: 28px 0`); box-shadow inset 3px oranye
  (`:target` / `.is-linked`) menempel ke teks "DEC 2025 — NOW".
- Footer `<p class="foot-meta">Built with {{.GoVersion}} … Source … Revised …</p>`
  ditampilkan (dan tautan `GitHub` di dalamnya gagal kontras 2,16:1 di atas `#07183A`).
- `BASE_KNOWLEDGE`: campuran KB dan instruksi dengan format tidak konsisten; tidak ada
  aturan eksplisit anti prompt-injection, gaya jawaban, atau penanganan ketidakpastian.
- About menampilkan dua foto bertumpuk (`me-portrait.webp` + `me-portrait-white.webp`).
- Temuan axe-core (baseline 2026-12-15): `color-contrast` (.foot-meta > a),
  `label-content-name-mismatch` (.tbar--bri, .tbar--moladin), `nested-interactive`
  (.schematic), `aria-prohibited-attr` (.titleblock, #chat-suggestions).
- `site.js` `payload = history.concat([user]).slice(-10)` dapat mengirim payload yang
  dimulai dengan pesan `assistant` saat riwayat penuh.

## New behavior

1. `.role` diberi padding horizontal `20px` (mobile `16px`) sehingga garis highlight
   berjarak dari konten; tidak ada layout shift saat highlight aktif.
2. Hapus `<p class="foot-meta">` dan CSS `.foot-meta`; footer tinggal brand + nav kontak.
   `{{.GoVersion}}` tidak lagi dirender; `Revised` tetap di titleblock hero + sitemap.
3. `pkg/utils/prompt.go` ditulis ulang: bagian `<<KNOWLEDGE BASE>>` (identity, links,
   profile, skills, education, experience, projects, awards, writing) dan
   `<<INSTRUCTIONS>>` (peran asisten bukan Kelana, scope, grounding, anti prompt-injection,
   gaya 2–4 kalimat, bahasa mengikuti pengguna, privasi, ketidakpastian → email). Test baru
   `pkg/utils/prompt_test.go`. Kontrak handler tetap memprepend `BASE_KNOWLEDGE`.
4. About memakai satu foto: `me-portrait-white.webp` 640×800, alt "Kelana Chandra
   Helyandika", caption `Fig. 00 — Kelana Chandra Helyandika`; `me-portrait.webp` dihapus
   dari `web/public/images`; CSS `.portrait-stack` dihapus; mobile max-width 280px.
5. Aksesibilitas:
   - `.tbar` tanpa `aria-label`; nama aksesibel = label terlihat + `<span class="sr">`
     (deskripsi lengkap); `.tbar-tip` diberi `aria-hidden="true"` (tooltip visual).
   - `<svg class="schematic" role="group" aria-label="...">` (bukan `role="img"`).
   - `.titleblock` dan `#chat-suggestions` diberi `role="group"`.
   - Audit axe-core target: 0 violations (incomplete color-contrast karena background
     grid diverifikasi manual dengan rasio terhitung).
6. JS chat: payload dibangun dari riwayat yang dipangkas agar selalu dimulai role `user`
   dan total ≤ 10 pesan; riwayat setelah sukses tetap pasangan user/assistant (maks 10).
7. E2E: Playwright (desktop 1440, mobile 390) + axe-core; uji live prompt (in-scope,
   out-of-scope refusal, prompt-injection) via `/api/bot` OpenCode Go.
8. `README.md` diperbarui sesuai setup saat ini (route, env, test).

## Boundaries

Sama seperti V2.4. Tidak mengubah perilaku API `/api/bot` (shape respons tetap); tidak
mengubah `Dockerfile`/`cloudbuild.yaml`; tidak commit/push/deploy; tetap Go 1.21.

## Success criteria

1. `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` bersih.
2. axe-core: 0 violations pada halaman utama (desktop & mobile).
3. Role highlight: computed padding-left 20px; teks tidak menempel garis highlight.
4. Footer tanpa `.foot-meta`; tidak ada teks "Built with" / "Record revised" di halaman.
5. Hanya satu `<img>` portrait (`me-portrait-white.webp` 640×800) & file `me-portrait.webp`
   tidak ada; 200 untuk aset yang ada, 404 untuk yang dihapus.
6. Prompt test lolos; panggilan live: pertanyaan in-scope dijawab sesuai KB, pertanyaan
   di luar scope ditolak sopan, permintaan membocorkan system prompt ditolak.
7. Interaksi V2.4 tetap lolos (tooltip timeline, klik → `#role-*`, copy email, scrollspy,
   scroll-progress, chat multi-turn + `session_id`), reduced-motion, tanpa overflow 320–2560,
   console errors kosong.

## Out of Scope (Deferred)

- P0 `/api/bot` rate limit/body limit, CSP, `/health` (masih terbuka; makin penting karena
  kuota OpenCode Go).
- Commit/push/deploy.
