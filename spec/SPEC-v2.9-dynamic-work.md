# Spec Delta: V2.9 — Dynamic GitHub work sheet

Status: implemented (2026-12-18 revision: hover/focus popovers + Medium warm-up + AI rate-limit hardening)
Riset & design contract: `docs/GITHUB-DYNAMIC-RESEARCH.md`

## Objective

Mengganti flow Work yang statis/berlapis menjadi satu alur dinamis ala section Medium:
**GitHub overview** (ringkasan akun + charts dari seluruh repo publik) diikuti **Selected work**
yang dipilih otomatis dari metadata GitHub (seperti post Medium baru otomatis muncul).
Ilustrasi SVG statis tujuh proyek lama dan explorer terpisah dihapus agar tidak overlap.

## New behavior

1. **Snapshot `/api/github` baru** (`pkg/github`):
   - `selected`: maks 6 repo dinamis, skor 0–100 (recency 55, description 20, homepage 8,
     license 7, stars 10), eligibility non-fork/non-archived, exclude `username` dan
     `personal-web-go`, description ≥20 karakter; tie-break `pushed_at` desc → `name` asc.
   - Tiap selected membawa `rank`, `name`, `description`, `url`, `homepage` (http/https valid),
     `license`, `language`, `languages` (top 4 + Other, byte/percent/start), `language_summary`,
     `commits`, `stars`, `forks`, `created_at`, `pushed_at`, label absolut, `latest_release`,
     `score`. Detail languages/commits/release di-fetch hanya untuk 6 repo terpilih
     (profile 1 + repos 1–3 + 6×3; 20 request untuk akun saat ini). 404/409 pada detail
     menghasilkan data kosong/0; error lain → stale cache.
   - `overview`: `total_stars`, `total_forks`, `active_last_12_months`, `languages_used`,
     `pushed_by_month` (12 bulan terakhir, count/percent/Y/peak/full_label), `top_languages`
     (8 teratas, count/share/bar_percent), plus ringkasan teks sr untuk kedua charts.
   - `last_push`, `profile`, `fetched_at`, `username` tetap. Field legacy `featured`, `recent`,
     `languages` top-level, `featured_by_slug` dihapus dari JSON.
2. **Template Work** (`web/views/modern.html`):
   - `h2#work-title` = "Open source"; header live line `GitHub live: N public repos · last push
     ... · Jump to selected work`.
   - `section#github-overview`: stat ledger, pulse plot 12 bulan (SVG rect height/Y precomputed,
     peak orange, label "latest push per month"), language mix 8 baris (SVG width), link ke
     GitHub profile. Semua SSR dari cache; chart `aria-hidden` dengan teks setara `.sr`.
   - `h3#selected-work` + loop `.Selected`: grid kartu drawing plate `.work-card` dengan
     `id="work-{{.Name}}"`, nomor rank, path repo, nama besar, deskripsi GitHub, panel
     signature (SVG language bar + legend + stats commits/last push/release/created/stars/
     forks/license), link homepage (bila ada) + repository. CSS murni (tanpa inline style).
   - Cold cache: overview tidak dirender; pesan fallback + link GitHub profile; `selected-work`
     anchor tetap ada; `#work` tetap 200. Tidak ada ilustrasi SVG statis proyek lama.
   - Hero system map tidak lagi menyebut tujuh proyek statis; node mengarah ke section situs
     (`#work`, `#assistant`, `#about`, `#experience`, `#writing`, `#contact`, `#selected-work`).
3. **JS** (`web/public/js/site.js`): explorer client-side (fetch, search, chips, sort, show all,
   reset) dihapus. Yang tersisa hanya helper waktu relatif untuk `time[data-relative]`
   (overview/cards), chat, timeline, copy, scrollspy. Tidak ada request browser ke `/api/github`
   atau `api.github.com`.
4. **Accessibility**: heading hierarchy h2 Open source → h3 GitHub overview / Selected work →
   h4 nama repo; charts punya teks sr; tabel/legend data tertulis; fokus terlihat; axe
   desktop/mobile 0 violations; reduced motion tetap menonaktifkan transisi/animasi.

## Success criteria

- `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `go test -race ./...` bersih;
  `gofmt -l .` kosong; e2e Playwright + axe lulus (desktop/mobile, 320–2560, reduced motion).
- Dengan cache live: overview menampilkan 4 stat + 12 kolom pulse + minimal 1 baris mix;
  selected menampilkan maks 6 kartu unik berisi bahasa/commits/last push/rank/link, tanpa
  `.project-grid`, `.fig-card`, `<details class="repo-live">`, atau explorer lama.
- Tanpa cache: halaman 200, pesan fallback tampil, tidak ada console error / broken anchor.
- `/api/github` tidak memuat token/secret; payload lebih kecil dari budget sebelumnya (≤20 KB);
  scoring/eligibility deterministik dan dites unit.
- README dan docs/research diperbarui; commit di `feat/portfolio-v2` (bukan production).

## Revision 2026-12-18 — interactive detail popovers + Medium warm-up

- `MonthCount.Repos` and `LanguageCount.Repos` carry repository names per overview bucket
  (from the same repos-list payload); `SelectedRepo.ScoreParts` carries the score breakdown.
- SSR buttons in the overview pulse plot, language mix rows and selected-work score badge
  expose hover/focus popovers (month + repos; language share + repos; score breakdown).
  Popovers are hoverable (`pointer-events:auto` while visible), Escape-dismissible without
  moving focus (`is-tip-dismissed`), hidden on coarse pointers and ≤760px, and paired with
  sr-only text equivalents (WCAG 2.2 SC 1.4.13 / 1.1.1).
- Medium cache is warmed synchronously in `main` before listening (bounded by the existing
  5s client timeout) so the first render after restart has posts instead of the empty state.
- E2E extended to hover/focus/Escape checks for all three popover types.

## Revision 2026-12-18 — AI/rate-limit hardening

- `/api/bot` adds a global limiter **30 requests/hour per process** after the existing
  per-IP **15/5 minutes** limiter; Cloud Run service is capped at **max-instances=1** so
  the global cap and upstream caches are service-wide in practice. Limiter state remains
  process-local (resets on cold start/replacement); see
  `docs/SECURITY-RATE-LIMIT-AUDIT.md`.
- OpenCode chat requests set `max_tokens=1024` (reasoning + completion) so one public
  request cannot consume a huge part of the shared Go allowance.
- Last.fm `NowPlaying` coalesces concurrent in-flight fetches (singleflight) to avoid
  cache-miss stampedes.
- Rate-limit/usage findings and residual risks are documented in
  `docs/SECURITY-RATE-LIMIT-AUDIT.md`.

## Out of scope

- Deploy production/push ke `prod`/`main`; perubahan token/GCP.
- GraphQL pinned repos, events/commit-history chart (tidak andal dari REST publik; sudah
  dijelaskan di riset).
