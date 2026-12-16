# Handoff — personal-web-go

**Status:** riset setup selesai · dokumen analisis lengkap · **belum ada perubahan kode/deploy/commit**
**Tanggal:** 14 Desember 2026
**Repo:** `~/Public/main-linux-kelanach/code-berkah-titipan-tuhan/code/personal_prjct/personal-web-go`
**Remote:** `https://github.com/momokii/personal-web-go.git`
**Live:** `https://kelanach.xyz`
**Analisis lengkap:** [`docs/SETUP-ANALYSIS.md`](docs/SETUP-ANALYSIS.md) — 659 baris

---

## 1. Apa yang berjalan

Satu halaman portfolio **Go + Fiber v2**:

```text
Cloudflare
  → Cloud Run `personal-web` (asia-southeast1)
    ├─ :3002  Fiber  /, /api/bot, /api/nowplaying, /web/*
    └─ :3001  net/http /metrics (Prometheus)
```

- Render server-side `web/views/modern.html` (2.797 baris).
- Chatbot `POST /api/bot` → OpenAI via `go-llmbridge`.
- Widget `GET /api/nowplaying` → Last.fm (60s cache).
- Artikel homepage diambil sinkron dari `mediumpostsapi.vercel.app`.
- Tidak ada database, auth, atau API tulis.
- Deploy: `cloudbuild.yaml` → Artifact Registry → Cloud Run.
- `cloudbuild.yaml` **gitignored dan tidak pernah di-commit**.
- Branch aktif `prod`; `main` == `prod` == `origin` di `7e7b799` (16 Jun 2026).
- `.env` tidak tracked; key yang ada: `OPENAI_API_KEY`, `OPENAI_MODEL_NAME`,
  `LASTFM_API_KEY`, `LASTFM_USERNAME` (nilai tidak dicetak).

---

## 2. Temuan paling penting

| # | Temuan | Bukti |
|---|---|---|
| 1 | `POST /api/bot` = proxy OpenAI **tanpa auth/rate limit/batas riwayat**; CORS default `*` | kode + preflight live |
| 2 | `cloudbuild.yaml` **gitignored & tak pernah di-commit** → deploy tidak reproducible | `git check-ignore`, `git log --all -- cloudbuild.yaml` |
| 3 | `/api/nowplaying` live `{"state":"off"}` padahal widget ter-deploy | GET live |
| 4 | Homepage bergantung sinkron pada Medium API **tanpa timeout/cache** | kode; TTFB live |
| 5 | `/web/views/modern.html` dan `index.html` **publik** karena `app.Static("/web", "./web")` | GET live 200 |
| 6 | Tidak ada test, linter, CI gate, `recover`, timeout server, CSP | repo + header live |
| 7 | `www.kelanach.xyz` → **HTTP 525** | GET live |
| 8 | **11 vulnerability** callable; GO-2025-3845 menelusuri `ChatBotMessages` → `BodyParser` → decoder crash-able; Docker build pakai Go 1.21.5 EOL | `govulncheck`, Dockerfile |
| 9 | 5 file Go belum `gofmt`; `.dockerignore` ikut di-ignore `.gitignore` | `gofmt -l`, `git check-ignore` |
| 10 | Favicon 3,3 MB; `defaultprojectimage.png` 3,4 MB; `sso-logo.png` 1,3 MB | ukuran file |
| 11 | `pkg/prometheus/prometheus.yaml` target `myapp:3082` tidak ada; `/metrics` tidak publik | config + live 404 |

`go build ./...` dan `go vet ./...` **exit 0**. Tidak ada test file.

---

## 3. Prioritas perbaikan

### P0 — murah, berdampak

1. Amankan `/api/bot`: rate limit per-IP, `BodyLimit`, validasi jumlah/panjang pesan, origin allowlist.
2. Commit `cloudbuild.yaml` (hapus dari `.gitignore`), pindahkan env ke Secret Manager,
   tambahkan `--port=3002`.
3. Perbaiki env Last.fm di Cloud Run; verifikasi `/api/nowplaying` bukan `off`.
4. Tambahkan `/health` + startup probe/healthcheck.

### P1 — reliabilitas & keamanan

5. `recover` middleware + read/write/idle timeout.
6. Timeout + cache untuk Medium, atau fetch client-side.
7. Jangan expose `web/views`; mount hanya `web/public`.
8. CSP/security headers (Cloudflare Transform Rules atau Fiber helmet).
9. Escape output chatbot; perbaiki bug `response.error` (harus `response.ok`).
10. Naikkan Go/Fiber; rebuild + scan image yang benar-benar deployed.

### P2 — kualitas & performa

11. Kompres gambar/favicon; lazy-load; width/height.
12. Self-host Tailwind; pertimbangkan hapus jQuery.
13. Tambah test minimal + `go vet`/golangci-lint di pipeline.
14. Observability: bucket histogram, `process_*`, structured log, alert.
15. SEO/akses: sitemap, canonical, OG/Twitter card, label input chat.
16. Hapus dead code: `web/views/index.html`, target `3082`, typo `dsahboard`.

---

## 4. Open questions

1. Bagaimana deploy sebenarnya dijalankan? `cloudbuild.yaml` tidak tracked; apakah manual
   `gcloud builds submit`, trigger inline, atau dari mesin lain?
2. Di mana env produksi disimpan (Secret Manager vs env Cloud Run manual)? Kapan terakhir diubah?
3. Kenapa `/api/nowplaying` `off`—env Last.fm belum di-set atau key/user invalid?
4. Apakah `www` 525 sengaja? Mau redirect `www` → apex di Cloudflare?
5. Siapa yang membaca metrik `:3001`? Ada Prometheus/Grafana produksi atau hanya artefak lokal?

---

## 5. Tugas thread baru

Turn pertama:

1. Baca `HANDOFF.md` + `docs/SETUP-ANALYSIS.md`.
2. Verifikasi ulang temuan utama (read-only), jangan percaya buta.
3. Ringkas arsitektur + risiko + urutan perbaikan.
4. Tanya user prioritas: security, reliability, performance, atau SEO/UI.
5. **Jangan ubah kode/deploy/commit** sebelum user setuju scope.

Jika user menyetujui, mulai dari P0 (rate limit/CORS/health/cloudbuild) dengan incremental
implementation + test. Jangan sentuh `.env` atau secret; jangan deploy tanpa izin.

---

## 6. Batas

- Tidak ada perubahan kode; hanya `docs/` (dan `HANDOFF.md` ini) yang baru/untracked.
- Tidak ada commit/push/deploy.
- Tidak ada nilai secret yang dicetak.
- Live hanya GET/HEAD; tidak ada POST/PUT/DELETE.
- `gcloud`/Docker tidak tersedia di mesin ini; kontrol-plane GCP ditandai `UNVERIFIED`.
