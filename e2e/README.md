# E2E checks

Playwright + axe-core checks for the portfolio. They stub `/api/bot` and
`/api/nowplaying` in the browser, so a run never spends OpenCode Go quota or
calls Last.fm.

## Run

```bash
cd e2e
npm install
npm test                                   # targets http://127.0.0.1:3002
E2E_URL=http://100.124.184.116:3002 npm test
CHROME_PATH=/path/to/chrome npm test       # if Chromium is not in ~/.cache/ms-playwright
E2E_SKIP_AXE=1 npm test                    # skip the axe-core scans
```

The script looks for a Chromium binary in `$CHROME_PATH`, then the Playwright
cache (`~/.cache/ms-playwright/chromium-*/...`), then common system paths
(`google-chrome`, `chromium`). To install one locally:

```bash
npx playwright install chromium
```

## What is checked

- Server contract (plain `fetch`, no LLM calls): `/health` 200 `{"status":"ok"}`, CSP and
  security headers on `/`, CORS preflight allows `https://kelanach.xyz` and sends no
  `Access-Control-Allow-Origin` for an unknown origin.
- Landmarks: header before `<main>`, footer after `<main>`; no footer colophon.
- One portrait (`me-portrait-white.webp`, 640×800, lazy, alt) that loads.
- Medium cards: lazy 320×213 thumbnails with empty alt when posts are cached.
- Timeline: hover/focus tooltip, dimmed siblings, role highlight, Escape,
  click -> `#role-*`, 20 px highlight padding.
- Copy email feedback, nav scrollspy, chat contract (`session_id`, user-first
  payload, safe **bold** rendering, suggestions hidden after first message).
- Layout at 320, 390, 768, 1024, 1280, 1440, 1920 and 2560 px: no horizontal
  overflow, no clipped headline.
- axe-core: zero violations at 1440 and 390, plus `prefers-reduced-motion`.
- No console errors during the desktop run.

Requires the server to be running (locally: `go run .`).
