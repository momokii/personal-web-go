# DESIGN-V3-RESEARCH — interaktivitas & routing LLM (primary sources)

Tanggal: 2026-12-15. Diverifikasi lewat fetch/curl langsung. Relevan untuk 4 catatan klien:
timeline interaktif, dua foto, routing chat ke OpenCode Go (`deepseek-v4.1-flash`),
dan push interaktivitas umum.

## 1. OpenCode Go — endpoint, model, session header, batasan

Sumber: https://opencode.ai/docs/console/go.md (dokumen resmi OpenCode Go, di-fetch 2026-12-15).

- Model `deepseek-v4.1-flash` ada di provider `opencode-go`, API `openai-completions`,
  base URL `https://opencode.ai/inference/go/openai/v1` (dari `~/.pi/agent/models-store.json`,
  provider aktif Pi; id `deepseek-v4.1-flash`).
- Endpoint resmi: "You can also access Go models through the API at
  `https://opencode.ai/inference/go`." dan "every text model also works through the other
  APIs, which Console translates." (docs §Endpoints).
- Header sesi wajib untuk chat: "Send a stable session ID in `x-opencode-session` for each
  conversation so we can optimize routing and prompt caching." (docs §Where can I use it).
- User-agent: "Identify itself with its own user agent, such as `my-coding-agent/1.0`,
  rather than a generic SDK or HTTP-library name." (docs §Where can I use it).
- Batasan penggunaan: "OpenCode Go is designed for OpenCode and other coding agents that
  produce similar types of requests. Traffic is monitored for abuse that degrades the
  experience for other users." → endpoint publik tanpa rate limit berisiko; tetap perlu P0
  rate limit/body limit. Limit paket: 5-hour window = 20% allowance, weekly 50%, monthly allowance.
- Verifikasi empiris (curl, 2026-12-15): `POST https://opencode.ai/inference/go/openai/v1/chat/completions`
  dengan `Authorization: Bearer <key opencode-go dari ~/.pi/agent/auth.json>`,
  `User-Agent: kelanach-portfolio-assistant/1.0`, `x-opencode-session: ses_<64hex>`,
  body `{"model":"deepseek-v4.1-flash", ...}` → **HTTP 200**, `content: "ok"`,
  `usage.opencode.billing_source: "go"`. Tanpa `x-opencode-session` → HTTP 400
  `MissingSessionID` ("Request is missing x-opencode-session and cannot be routed efficiently").
- Key: sama dengan key `opencode-go` yang dipakai agen ini (`~/.pi/agent/auth.json`,
  panjang 51; nilai tidak dicetak). Untuk produksi pakai env `OPENCODE_API_KEY`.

## 2. Konten pada hover/focus (tooltip timeline)

- WCAG 2.2 **1.4.13 Content on Hover or Focus** (AA): konten yang muncul karena hover/focus
  harus **Dismissible** (bisa ditutup, mis. Escape, tanpa memindah fokus), **Hoverable**
  (pointer bisa pindah ke konten itu), dan **Persistent** (tetap sampai hover/focus hilang
  atau ditutup) — https://www.w3.org/TR/WCAG22/#content-on-hover-or-focus (daftar SC
  terverifikasi di dokumen; heading 1.4.13 ada di guideline 1.4).
- Karena itu tooltip bar timeline: muncul saat hover/focus, tidak menutupi pointer/bar
  (posisi di atas/bawah bar), dan informasi lengkapnya tetap tersedia di daftar peran
  statis di bawah chart (bukan satu-satunya sumber) + `Escape` menutup tooltip (via JS).

## 3. Clipboard / interaksi salin email

- `navigator.clipboard.writeText()` hanya tersedia di **secure context** (HTTPS atau
  localhost): "Secure context: This feature is available only in secure contexts (HTTPS)"
  — https://developer.mozilla.org/en-US/docs/Web/API/Clipboard/writeText
- Karena dev server Tailscale (`http://100.x:3002`) bukan secure context, tombol "Copy email"
  memakai `navigator.clipboard` bila ada dan fallback `textarea` + `document.execCommand('copy')`.

## 4. Scrollspy & scroll progress

- **IntersectionObserver API** (MDN) dipakai untuk menandai nav aktif (`aria-current`)
  berdasarkan section yang berada di tengah viewport — https://developer.mozilla.org/en-US/docs/Web/API/Intersection_Observer_API
- **Scroll-driven animations** `animation-timeline: scroll(root)` — Baseline 2026 newly
  available (MDN `animation-timeline`) → dipakai progresif (`@supports`) untuk garis
  progres baca 3px di atas; browser lama tidak menampilkan apa-apa (degrade).
- `prefers-reduced-motion` tetap mematikan transisi/transform yang tidak esensial
  (sudah ada di `site.css`).

## 5. Foto kedua & performa gambar

- Foto `ws.jpg` (960×1280, 76.341 B) di-crop 80px bawah (watermark tool di tepi bawah
  terpotong) → 640×800 WebP 34.432 B (PIL q84). Ditampilkan bersama `me-portrait.webp`
  (640×769, 17.794 B) dalam `.portrait-stack`, keduanya `width`/`height` eksplisit +
  `loading="lazy" decoding="async"` (CLS 0; web.dev optimize-cls).

## Sumber

- https://opencode.ai/docs/console/go.md (di-fetch 2026-12-15; versi HTML: https://opencode.ai/docs/console/go/)
- https://www.w3.org/TR/WCAG22/#content-on-hover-or-focus
- https://developer.mozilla.org/en-US/docs/Web/API/Clipboard/writeText
- https://developer.mozilla.org/en-US/docs/Web/API/Intersection_Observer_API
- https://developer.mozilla.org/en-US/docs/Web/CSS/animation-timeline
- https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/img
- https://web.dev/articles/optimize-cls
- `~/.pi/agent/auth.json` (key name `opencode-go`; nilai tidak dicetak) & `~/.pi/agent/models-store.json`
