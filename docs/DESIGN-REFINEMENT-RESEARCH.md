# DESIGN-REFINEMENT-RESEARCH — primary sources

Tanggal: 2026-12-15. Metode: fetch langsung tiap URL (web_fetch / curl); kutipan verbatim.
Konteks: 5 catatan klien atas halaman "Working Drawings" V2 (panjang catatan proyek, lebar
konten, foto diri, gambar Medium, posisi asisten AI).

## 1. About page, foto, kepercayaan

- Panduan membaca web menyatakan pengguna memindai, bukan membaca kata per kata, dan
  menyarankan "half the word count (or less) than conventional writing" serta "one idea per
  paragraph"; kredibilitas naik dengan "high-quality graphics, good writing, and use of
  outbound hypertext links" — https://www.nngroup.com/articles/how-users-read-on-the-web/
  ("People rarely read Web pages word by word; instead, they scan the page").
- Faktor kredibilitas yang stabil sejak 1999: "design quality, up-front disclosure,
  comprehensive and current content, and connection to the rest of the web" —
  https://www.nngroup.com/articles/trustworthy-design/
  ("In our study, we observed that these very same factors continue to influence users.").
  Implikasi untuk sini: foto diri asli, data yang akurat, tautan keluar yang nyata.
- Progressive disclosure untuk konten padat: "Initially, show users only a few of the most
  important options." — https://www.nngroup.com/articles/progressive-disclosure/
  (detail lengkap tetap ada di `<details>` / halaman, bukan dihapus).

## 2. Gambar: CLS, lazy, format, ukuran

- Penyebab umum CLS buruk: "The most common causes of a poor CLS are: Images without
  dimensions." Target: "CLS of 0.1 or less for at least 75% of page visits" —
  https://web.dev/articles/optimize-cls (diperbarui 7 Feb 2025).
- `loading="lazy"` ditangani browser tanpa pustaka JS: "You can use the loading attribute to
  defer images without needing to write custom lazy-loading code or use a separate JavaScript
  library." — https://web.dev/articles/browser-level-image-lazy-loading
- `alt` pada `<img>`: "Setting this attribute to an empty string (alt=\"\") indicates that this
  image is not a key part of the content" — thumbnails Medium yang berpasangan dengan judul
  artikel memenuhi kondisi ini — https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/img
- `aspect-ratio` Baseline widely available sejak September 2021 —
  https://developer.mozilla.org/en-US/docs/Web/CSS/aspect-ratio
- Observasi first-party Medium CDN (curl -L, 2026-12-15): `max/1024` me-redirect 301 ke
  `/v2/resize:fit:<w>/...`; untuk gambar pertama, ukuran 320w = 14.203 B (320×213) vs
  640w = 38.558 B vs 1024w = 76.441 B. Jadi thumbnail 320w cukup untuk kartu ±156 px.
- Gambar diri: `gambar.jpg` asli 720×865 (143.392 B) → WebP 640×769 = 17.794 B (q84) dengan
  `PIL`; dimensi eksplisit `width=640 height=769`.

## 3. Measure & tipe fluida

- WCAG 2.2 1.4.8 (AAA): "Width is no more than 80 characters or glyphs (40 if CJK)." —
  https://www.w3.org/TR/WCAG22/#visual-presentation
- Practical Typography: "Aim for an average line length of 45–90 characters, including
  spaces." — https://practicaltypography.com/line-length.html
- Lebar kontainer boleh lebih lebar (mis. 1480px) selama kolom prosa tetap dibatasi `ch`
  (68–72ch) dan display type diskalakan agar tidak terpotong. Display memakai `clamp()`
  (fungsi CSS standar) dan diverifikasi terukur lewat Playwright pada 320–2560px.

## 4. Chatbot / fitur asisten AI

- Chatbot adalah antarmuka percakapan domain-spesifik untuk tugas terbatas: "A chatbot is a
  domain-specific text-based conversational interface that supports users with a limited set
  of tasks." — https://www.nngroup.com/articles/chatbots/
  Karena itu asisten ini ditampilkan sebagai fitur unggulan di atas (dekat hero), dengan
  cakupan yang dinyatakan jelas (knowledge base tentang Kelana) dan riwayat percakapan.
- Progressive disclosure relevan untuk saran pertanyaan: tampil sebelum pesan pertama, lalu
  disembunyikan setelah percakapan dimulai — https://www.nngroup.com/articles/progressive-disclosure/

## 5. Sumber

- https://www.nngroup.com/articles/how-users-read-on-the-web/
- https://www.nngroup.com/articles/trustworthy-design/
- https://www.nngroup.com/articles/progressive-disclosure/
- https://www.nngroup.com/articles/chatbots/
- https://web.dev/articles/optimize-cls
- https://web.dev/articles/browser-level-image-lazy-loading
- https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/img
- https://developer.mozilla.org/en-US/docs/Web/CSS/aspect-ratio
- https://practicaltypography.com/line-length.html
- https://www.w3.org/TR/WCAG22/#visual-presentation

URL yang gagal: `https://www.nngroup.com/articles/about-us-information/` (404) dan
`https://www.nngroup.com/articles/about-us-pages/` (tidak dipakai).
