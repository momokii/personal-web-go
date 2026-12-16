# Spec Delta: Working Drawings — V2.4 interactivity + OpenCode Go

> Note: the two-portrait part of this delta was superseded by `SPEC-v2.5-fixes-review.md`
> (single white-shirt portrait). Everything else remains current.

Status: implemented (2026-12-15)
Basis: `docs/DESIGN-V2.md`, `docs/DESIGN-V3-RESEARCH.md`

## Objective

Empat catatan klien di atas V2.3:

1. Timeline Experience (bar per peran) terlalu statis — buat interaktif (hover/focus
   menampilkan detail, klik melompat ke peran); pastikan desain satu-baris-per-peran tidak
   terlalu panjang.
2. Ada dua foto diri; tampilkan keduanya (termasuk foto kemeja putih `ws.jpg`).
3. Routing chat LLM dipindah dari OpenAI ke **OpenCode Go** dengan API key yang sama yang
   dipakai agen ini (env `OPENCODE_API_KEY`), model `deepseek-v4.1-flash`, endpoint
   `https://opencode.ai/inference/go/openai/v1/chat/completions`, header `x-opencode-session`
   per percakapan + user-agent sendiri.
4. Push interaktivitas umum: nav scrollspy, scroll progress bar (scroll-driven), copy email,
   hover state lebih hidup — tanpa melanggar a11y/reduced-motion/performa.

## Current behavior

- Experience: SVG statis (`viewBox 1000 250`), bar tidak bisa di-hover/diklik, tooltip tidak ada.
- About: hanya `me-portrait.webp` (gambar.jpg, kemeja hitam).
- Chat: `openai.New(OPENAI_API_KEY, ..., WithModel(OPENAI_MODEL_NAME))` via go-llmbridge;
  body request `{messages}`; tanpa session id; tanpa validasi role/length di server.
- Nav: tanpa status aktif; tidak ada scroll progress; email hanya tautan mailto.
- `web/public/images/me-portrait-white.webp` belum ada.

## New behavior

1. **Interactive timeline (HTML/CSS/JS, tanpa library)**
   - `.timeline` dalam border kartu: baris bulan (2023–2026 grid 4 kolom = 25% tiap tahun),
     5 baris peran; tiap bar `a.tbar` (kelas posisi `tbar--bangkit|bri|moladin|tw|pe`)
     dengan `href="#role-<slug>"` dan label singkat di dalam bar; peran aktif (TW, PE) punya
     cap kanan oranye.
   - `.tbar-tip` (role=tooltip) muncul saat `:hover`/`:focus-visible`/`.is-active`:
     judul peran, meta (org · bulan · lokasi), satu baris dampak. Animasi opacity +
     translateY 140ms `--ease-out`; `prefers-reduced-motion` tanpa transisi.
   - JS: hover/focus bar menambah `.is-active` + `.timeline.is-focusing` (bar lain opacity .4)
     dan menyorot item peran pasangan (`.is-linked`); hover/focus item peran menyorot bar.
     `Escape` menutup sorotan/tooltip. Klik bar = anchor native ke `#role-<slug>`; item peran
     punya `scroll-margin-top`, `:target` highlight (border kiri oranye + bg tipis).
   - Layout tetap satu baris per peran (~5×34px + axis), total tinggi kartu ±260px — tidak
     memanjangkan halaman. Mobile: label baris di atas track (grid 1 kolom), label bar
     disembunyikan, tooltip dinonaktifkan di hover kasar; detail tetap di daftar peran.
2. **Dua foto**
   - `web/public/images/me-portrait-white.webp` (640×800, 34.432 B) dari `ws.jpg` git HEAD,
     crop 80px bawah (watermark hilang), WebP q84.
   - About: `.portrait-stack` berisi dua `<figure class="portrait">` (masing-masing frame +
     figcaption `Fig. 00` / `Fig. 00b`), img `width/height` eksplisit, `loading="lazy"
     decoding="async"`, alt deskriptif. Mobile ≤720px: dua foto berdampingan (2 kolom).
3. **LLM routing → OpenCode Go**
   - Paket baru `pkg/llm`: `OpenCode` client (stdlib `net/http`, timeout 45s) dengan
     `Chat(messages []Message, sessionID string) (string, error)`; request ke
     `OPENCODE_BASE_URL` (default `https://opencode.ai/inference/go/openai/v1/chat/completions`),
     model `OPENCODE_MODEL` (default `deepseek-v4.1-flash`), header `Authorization: Bearer`,
     `Content-Type: application/json`, `User-Agent: kelanach-portfolio-assistant/1.0`,
     `x-opencode-session: <sessionID>`.
   - `main.go`: wajib `OPENCODE_API_KEY` (log.Fatal jika kosong); konstruksi `llm.NewOpenCode`.
     go-llmbridge tidak lagi dipakai (go mod tidy bila perlu).
   - Handler: field `chatClient` interface `Chat(messages []llm.Message, sessionID string)`.
     `BotMessagesReq` = `{messages: [{role, content}], session_id?}`; server memprepend
     `utils.BASE_KNOWLEDGE` (role system); hanya role `user`/`assistant` dari klien yang
     diteruskan; batas: maks 12 pesan klien, tiap konten ≤ 2000 char, total ≤ 8000 char
     (400 bila lebih); `session_id` divalidasi `[A-Za-z0-9_-]{8,80}` atau generate
     `web-<32hex>`; response shape tetap `{error, message, data:{content}}`.
   - Frontend mengirim `session_id` stabil per percakapan (`web-<uuid>`).
   - `.env` lokal ditambah `OPENCODE_API_KEY` (nilai dari auth agen, tidak dicetak) dan
     `OPENCODE_MODEL=deepseek-v4.1-flash`; `OPENAI_*` lama dibiarkan (tidak dipakai).
4. **Interaktivitas umum**
   - Scroll progress bar 3px oranye fixed di atas via `animation-timeline: scroll(root)`
     (dibungkus `@supports`; tanpa dukungan → tidak tampil).
   - Nav scrollspy via `IntersectionObserver`: `aria-current="true"` pada link aktif; gaya
     underline oranye; fallback tanpa dukungan → tidak ada state aktif.
   - Tombol `Copy email` di contact (clipboard API + fallback execCommand untuk http),
     feedback teks "Copied" 1.6s + status `aria-live` tersembunyi.
   - Hover kartu proyek: judul berubah biru (kecuali CTA card tetap terang); nav link
     underline animasi sudah ada; `details summary` tetap native.
   - Semua transisi baru memakai token `--ease-out`/`--dur-press` dan dimatikan di
     `prefers-reduced-motion`.

## Commands / Structure / Code style

Sama seperti `spec/SPEC-v2.3-refinement.md`; tambahan file:
`pkg/llm/opencode.go`, `pkg/llm/opencode_test.go`, `.env` (lokal, untracked).

## Testing strategy

- `pkg/llm`: httptest — method/headers/body benar (model, session, UA, Authorization),
  parse `choices[0].message.content`, error non-200, JSON invalid/kosong, timeout.
- Handler: stub `ChatClient` — sukses (KB system prompt di depan, role asing dibuang,
  session diteruskan), `session_id` invalid → digenerate, batas panjang/pesan → 400,
  upstream error → 500, body invalid → 400. Test template: kedua foto, elemen timeline
  (`tbar--`, `tbar-tip`, `role-...`), tombol copy email, scroll progress, nav urutan baru.
- Playwright: hover bar timeline → tooltip terlihat + bar lain dim; klik bar → URL hash
  `#role-...` & item ter-target; dua foto ter-load (naturalWidth 640); copy email menyalin
  isi dan menampilkan "Copied"; scrollspy mengubah `aria-current` saat scroll; chat
  mengirim `session_id` (route stub) dan jawaban tampil; reduced-motion; 320–2560 tanpa
  clipping/overflow; screenshot desktop & mobile direview.
- Live: satu panggilan `POST /api/bot` ke server lokal dengan provider OpenCode Go asli
  (model deepseek-v4.1-flash) → 200 + konten; tanpa mencetak API key.

## Success criteria

1. `go build ./...`, `go vet ./...`, `go test ./... -count=1`, `gofmt -l .` bersih.
2. Timeline: hover/focus menampilkan tooltip; klik bar mengubah hash ke `#role-*`; item
   peran target tersorot; Escape menutup; semua bar dapat difokus keyboard.
3. About memuat dua `<img>` (`me-portrait.webp` 640×769, `me-portrait-white.webp` 640×800)
   dengan lazy/decoding/alt; keduanya `naturalWidth === 640`.
4. `/api/bot` memakai OpenCode Go (model `deepseek-v4.1-flash`, header `x-opencode-session`
   & UA), test stub membuktikan kontrak; panggilan live mengembalikan `data.content` non-kosong.
5. Copy email bekerja (clipboard/fallback) + feedback; scrollspy & scroll progress aktif;
   reduced-motion mematikan transisi; console errors kosong; tidak ada overflow 320–2560.
6. Semua konten V2.3 tetap ada (assistant, about+skills, work grid+CTA, experience 5 peran
   + awards, writing 6 thumb, contact/footer).

## Out of Scope (Deferred)

- P0 rate limit/body limit `/api/bot`, CSP, `/health` (semakin penting karena memakai kuota
  Go pribadi; dicatat, belum diimplementasikan di turn ini).
- Commit/push/deploy; streaming response; multi-bahasa switch UI; timeline drag/zoom.
