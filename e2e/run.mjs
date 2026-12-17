// End-to-end checks for kelanach.xyz. Usage:
//   cd e2e && npm install && npm test
//   E2E_URL=http://100.124.184.116:3002 npm test
//   CHROME_PATH=/path/to/chrome npm test
//
// The assistant and now-playing endpoints are stubbed in the browser, so the
// run never spends OpenCode Go quota or calls Last.fm.
// Set E2E_SKIP_AXE=1 to skip the axe-core accessibility scans.
import { createRequire } from "node:module";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { chromium } from "playwright-core";

const require = createRequire(import.meta.url);
const AXE_PATH = require.resolve("axe-core/axe.min.js");
const BASE = (process.env.E2E_URL || "http://127.0.0.1:3002").replace(/\/$/, "");

function findChrome() {
  if (process.env.CHROME_PATH && fs.existsSync(process.env.CHROME_PATH)) return process.env.CHROME_PATH;
  const cache = path.join(os.homedir(), ".cache", "ms-playwright");
  if (fs.existsSync(cache)) {
    const dirs = fs.readdirSync(cache).filter((d) => d.startsWith("chromium-")).sort().reverse();
    for (const dir of dirs) {
      for (const rel of ["chrome-linux64/chrome", "chrome-linux/chrome", "chrome-mac/Chromium.app/Contents/MacOS/Chromium"]) {
        const candidate = path.join(cache, dir, rel);
        if (fs.existsSync(candidate)) return candidate;
      }
    }
  }
  for (const candidate of ["/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"]) {
    if (fs.existsSync(candidate)) return candidate;
  }
  throw new Error("No Chromium binary found. Set CHROME_PATH or run: npx playwright install chromium");
}

const results = [];
function check(name, ok, detail) {
  results.push({ name, ok: !!ok, detail });
  if (!ok) console.error(`FAIL ${name}${detail ? " — " + detail : ""}`);
}

async function runAxe(page) {
  const result = await page.evaluate(async () => {
    if (!window.axe) throw new Error("axe-core was not injected");
    return await window.axe.run(document, { resultTypes: ["violations"] });
  });
  return result.violations;
}

function ghSnapshot() {
  const repo = (name, description, language, stars, pushed_at, score) => ({
    name, description, language, stars, forks: 0, pushed_at, created_at: "2026-11-01T08:00:00Z",
    has_homepage: true, has_license: true, score, url: `https://github.com/momokii/${name}`,
  });
  return {
    username: "momokii",
    fetched_at: "2026-12-16T15:00:00Z",
    profile: { public_repos: 78, followers: 5, account_created: "2021-01-25T08:50:19Z" },
    last_push: "2026-12-16T14:18:57Z",
    languages: [{ name: "Go", count: 16 }, { name: "JavaScript", count: 13 }, { name: "TypeScript", count: 10 }],
    featured: [],
    recent: [
      repo("kevelry", "Self-hosted CVE intelligence with explainable prioritization and replayable snapshots.", "TypeScript", 3, "2026-12-14T10:00:00Z", 96.4),
      repo("relay-nest", "Self-hosted WhatsApp operations center for scoped sessions and safe text scheduling.", "TypeScript", 2, "2026-12-12T09:00:00Z", 91.2),
      repo("artex-lab-setup", "Sandboxed reproducible ARTEX lab with pinned commit and per-task egress allowlist.", "Shell", 0, "2026-12-16T08:00:00Z", 88.1),
      repo("buktirilis", "Self-hosted Strix-powered security workspace for scoped builds and evidence.", "Python", 1, "2026-11-23T08:00:00Z", 85.3),
      repo("agentscope", "Mission control for coding agents with fleet view, transcripts and cost tracking.", "Go", 4, "2026-11-01T08:00:00Z", 82.0),
      repo("shirudo-poc", "Reproducible Docker and QEMU lab for booting a bpf-next target safely.", "Shell", 0, "2026-12-13T08:00:00Z", 79.4),
      repo("boxbox-replay", "Formula 1 telemetry race-replay and data visualization playground.", "TypeScript", 1, "2026-12-05T08:00:00Z", 76.2),
      repo("trace-lens", "Local-first OpenTelemetry trace explorer for small services.", "Go", 0, "2026-10-20T08:00:00Z", 72.5),
    ],
  };
}

// ---------- server contract (no browser, no LLM/Last.fm calls) ----------
{
  const health = await fetch(BASE + "/health");
  const healthBody = await health.json().catch(() => ({}));
  check("GET /health", health.status === 200 && healthBody.status === "ok", `status=${health.status} body=${JSON.stringify(healthBody)}`);

  const root = await fetch(BASE + "/");
  const h = root.headers;
  const csp = h.get("content-security-policy") || "";
  check("CSP header", csp.includes("default-src 'self'") && csp.includes("img-src 'self' data: https://cdn-images-1.medium.com"), csp);
  check("security headers", h.get("x-content-type-options") === "nosniff" && h.get("x-frame-options") === "DENY" && !!h.get("referrer-policy"));

  const preflight = async (origin) => {
    const res = await fetch(BASE + "/api/bot", {
      method: "OPTIONS",
      headers: { Origin: origin, "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type" },
    });
    return { status: res.status, allowOrigin: res.headers.get("access-control-allow-origin") };
  };
  const allowed = await preflight("https://kelanach.xyz");
  check("CORS preflight allowed origin", allowed.status === 204 && allowed.allowOrigin === "https://kelanach.xyz", JSON.stringify(allowed));
  const denied = await preflight("https://evil.example");
  check("CORS preflight denies unknown origin", !denied.allowOrigin, JSON.stringify(denied));

  const ghRes = await fetch(BASE + "/api/github");
  const ghBody = await ghRes.json().catch(() => null);
  check(
    "GET /api/github contract",
    ghRes.status === 200 &&
      (ghRes.headers.get("content-type") || "").startsWith("application/json") &&
      !!ghBody &&
      ghBody.username === "momokii" &&
      Array.isArray(ghBody.featured) &&
      Array.isArray(ghBody.recent) &&
      Array.isArray(ghBody.languages),
    `status=${ghRes.status} body=${JSON.stringify(ghBody).slice(0, 120)}`
  );
}

const browser = await chromium.launch({ executablePath: findChrome(), args: ["--no-sandbox", "--disable-gpu"] });

try {
  // ---------- desktop ----------
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    permissions: ["clipboard-read", "clipboard-write"],
  });
  await ctx.addInitScript({ path: AXE_PATH });
  const page = await ctx.newPage();
  const consoleErrors = [];
  page.on("console", (m) => { if (m.type() === "error") consoleErrors.push(m.text()); });
  page.on("pageerror", (e) => consoleErrors.push(String(e)));

  await page.route("**/api/nowplaying", (route) =>
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ state: "active", track: "Feather", artist: "Nujabes" }) })
  );
  const ghFixture = JSON.stringify(ghSnapshot());
  let ghRequests = 0;
  await page.route("**/api/github", async (route) => {
    ghRequests++;
    await route.fulfill({ status: 200, contentType: "application/json", body: ghFixture });
  });
  const githubApiRequests = [];
  page.on("request", (req) => { if (req.url().includes("api.github.com")) githubApiRequests.push(req.url()); });
  const botBodies = [];
  await page.route("**/api/bot", async (route) => {
    botBodies.push(JSON.parse(route.request().postData()));
    await new Promise((r) => setTimeout(r, 40));
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ error: false, data: { content: "Kelana builds **Go** backends." } }) });
  });

  await page.goto(BASE + "/", { waitUntil: "load" });
  await page.waitForTimeout(800);

  check("page title", (await page.title()).includes("Kelana Chandra Helyandika"), await page.title());

  // semantics & content invariants
  const structure = await page.evaluate(() => {
    const insideMain = (sel) => { const el = document.querySelector(sel); return el ? !!el.closest("main") : null; };
    const imgs = [...document.querySelectorAll(".portrait img")];
    return {
      headerInMain: insideMain("header.hero"),
      footerInMain: insideMain("footer.site-foot"),
      portraitCount: imgs.length,
      portrait: imgs.map((i) => ({ src: i.getAttribute("src"), w: i.getAttribute("width"), h: i.getAttribute("height"), lazy: i.getAttribute("loading"), alt: i.getAttribute("alt") })),
      footMeta: !!document.querySelector(".foot-meta"),
      hasBuiltWith: document.body.innerText.includes("Built with"),
      hasRecordRevised: document.body.innerText.includes("Record revised"),
      bars: document.querySelectorAll(".timeline .tbar").length,
      roles: document.querySelectorAll(".role[data-role]").length,
      posts: document.querySelectorAll(".post").length,
      emptyNote: !!document.querySelector(".empty-note"),
      brokenAnchors: [...document.querySelectorAll('a[href^="#"]')].map((a) => a.getAttribute("href")).filter((h) => h.length > 1 && !document.querySelector(h)),
      h1: document.querySelectorAll("h1").length,
    };
  });
  check("header outside main", structure.headerInMain === false);
  check("footer outside main", structure.footerInMain === false);
  check("single portrait image", structure.portraitCount === 1 && structure.portrait[0].src === "/assets/images/me-portrait-white.webp" && structure.portrait[0].w === "640" && structure.portrait[0].h === "800" && structure.portrait[0].lazy === "lazy" && structure.portrait[0].alt === "Kelana Chandra Helyandika", JSON.stringify(structure.portrait));
  check("no footer colophon", !structure.footMeta && !structure.hasBuiltWith && !structure.hasRecordRevised);
  check("timeline bars & roles", structure.bars === 5 && structure.roles === 5);
  check("no broken in-page anchors", structure.brokenAnchors.length === 0, structure.brokenAnchors.join(","));
  check("exactly one h1", structure.h1 === 1);
  check("medium posts or empty state", structure.posts > 0 || structure.emptyNote, `posts=${structure.posts}`);

  await page.locator("#about").scrollIntoViewIfNeeded();
  await page.waitForTimeout(500);
  const portraitLoaded = await page.evaluate(() => { const i = document.querySelector(".portrait img"); return i.complete && i.naturalWidth === 640; });
  check("portrait image loads", portraitLoaded);

  if (structure.posts > 0) {
    await page.locator("#writing").scrollIntoViewIfNeeded();
    await page.waitForTimeout(2000);
    const thumbs = await page.evaluate(() => [...document.querySelectorAll(".post-thumb")].map((i) => ({ w: i.getAttribute("width"), h: i.getAttribute("height"), lazy: i.getAttribute("loading"), alt: i.getAttribute("alt"), nw: i.naturalWidth })));
    check("medium thumbnails", thumbs.length === structure.posts && thumbs.every((t) => t.w === "320" && t.h === "213" && t.lazy === "lazy" && t.alt === ""), JSON.stringify(thumbs.slice(0, 2)));
  }

  // GitHub explorer + live repo snapshot checks
  await page.waitForFunction(() => document.querySelectorAll(".gh-repo").length > 0, null, { timeout: 4000 });
  await page.locator("#work-github").scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  const sources = await page.evaluate(() => [...document.querySelectorAll(".project .proj-links a")].filter((a) => a.textContent === "Source").length);
  check("source links on all seven project cards", sources === 7, `sources=${sources}`);
  const live = await page.evaluate(() => {
    const blocks = [...document.querySelectorAll(".repo-live")];
    return {
      count: blocks.length,
      visible: blocks.filter((d) => d.offsetParent !== null && !d.hidden).length,
      svgBars: blocks.filter((d) => d.querySelector("svg.lang-bar rect")).length,
      legendItems: blocks.filter((d) => d.querySelectorAll(".lang-legend li").length > 0).length,
      statCells: blocks.filter((d) => d.querySelectorAll(".repo-stats > div").length >= 2).length,
      times: blocks.map((d) => {
        const t = d.querySelector("time");
        return { dt: t && t.getAttribute("datetime"), text: t && t.textContent, title: t && t.getAttribute("title") };
      }),
      hasDetails: !!document.querySelector("details.repo-live"),
    };
  });
  if (live.count > 0) {
    check(
      "github live snapshots visible on seven cards",
      live.count === 7 && live.visible === 7 && live.svgBars === 7 && live.legendItems === 7 && live.statCells === 7 && live.times.every((t) => t.dt && t.text && t.title) && !live.hasDetails,
      JSON.stringify(live).slice(0, 260)
    );
    const workHead = await page.evaluate(() => {
      const line = document.querySelector(".work-live-line");
      return {
        text: line ? line.textContent.replace(/\s+/g, " ").trim() : "",
        summary: document.querySelector("[data-gh-summary]").textContent.replace(/\s+/g, " ").trim(),
        hist: [...document.querySelectorAll(".gh-hist-item")].map((el) => ({ name: el.firstChild && el.firstChild.textContent, count: el.lastChild && el.lastChild.textContent })),
      };
    });
    check(
      "github live summary visible in work header",
      workHead.text.includes("GitHub live:") && workHead.text.includes("public repos") && workHead.text.includes("Browse index") && workHead.summary.includes("78 public repositories") && workHead.hist.some((h) => h.name === "Go" && h.count === "16"),
      JSON.stringify(workHead)
    );
  } else {
    console.log("note: server GitHub cache is cold; live snapshot header checks skipped");
  }
  const ghLoaded = await page.evaluate(() => ({
    cards: document.querySelectorAll(".gh-repo").length,
    names: [...document.querySelectorAll(".gh-repo-name")].map((el) => el.textContent),
    firstHref: document.querySelector(".gh-repo-name") && document.querySelector(".gh-repo-name").getAttribute("href"),
    summary: document.querySelector("[data-gh-summary]").textContent,
    hist: [...document.querySelectorAll(".gh-hist-item")].map((el) => ({ name: el.firstChild && el.firstChild.textContent, count: el.lastChild && el.lastChild.textContent })),
    status: document.querySelector("[data-gh-status]").textContent,
    showAllVisible: !document.querySelector("[data-gh-show-all]").hidden,
    showAllText: document.querySelector("[data-gh-show-all]").textContent,
    errorHidden: document.querySelector("[data-gh-error]").hidden,
    hasLoadButton: !!document.querySelector("[data-gh-load]"),
  }));
  check("github explorer auto-loads once with six repos", ghRequests === 1 && ghLoaded.hasLoadButton === false && ghLoaded.errorHidden && ghLoaded.cards === 6, JSON.stringify(ghLoaded));
  check("github explorer default signal order", ghLoaded.names[0] === "kevelry" && ghLoaded.firstHref === "https://github.com/momokii/kevelry", JSON.stringify(ghLoaded.names));
  check("github explorer summary + histogram", ghLoaded.summary.includes("78 public repositories") && ghLoaded.summary.includes("last push") && ghLoaded.hist.some((h) => h.name === "Go" && h.count === "16"), JSON.stringify({ summary: ghLoaded.summary, hist: ghLoaded.hist }));
  check("github explorer show-all affordance", ghLoaded.showAllVisible && ghLoaded.showAllText === "Show all 8 repositories", JSON.stringify(ghLoaded.showAllText));
  const ghTime = await page.evaluate(() => {
    const t = document.querySelector(".gh-repo time");
    return { dt: t && t.getAttribute("datetime"), text: t && t.textContent, title: t && t.getAttribute("title") };
  });
  check("github explorer relative time", ghTime.dt === "2026-12-14T10:00:00Z" && !!ghTime.text && !!ghTime.title && /ago|just now/.test(ghTime.text), JSON.stringify(ghTime));

  await page.locator("#gh-search").fill("replayable");
  const ghSearch = await page.evaluate(() => ({
    names: [...document.querySelectorAll(".gh-repo-name")].map((el) => el.textContent),
    empty: !document.querySelector("[data-gh-empty]").hidden,
    reset: !document.querySelector("[data-gh-reset]").hidden,
  }));
  check("github explorer search", ghSearch.names.length === 1 && ghSearch.names[0] === "kevelry" && !ghSearch.empty && ghSearch.reset, JSON.stringify(ghSearch));

  await page.locator("#gh-search").fill("no-such-repo-zzzz");
  const ghEmpty = await page.evaluate(() => ({
    empty: !document.querySelector("[data-gh-empty]").hidden,
    text: document.querySelector("[data-gh-empty]").textContent.trim(),
    cards: document.querySelectorAll(".gh-repo").length,
  }));
  check("github explorer empty state", ghEmpty.empty && ghEmpty.cards === 0 && ghEmpty.text === "No repositories match those filters.", JSON.stringify(ghEmpty));

  await page.locator("[data-gh-reset]").click();
  const ghReset = await page.evaluate(() => ({
    cards: document.querySelectorAll(".gh-repo").length,
    query: document.querySelector("#gh-search").value,
    allPressed: document.querySelector('[data-gh-chips] button[data-lang=""]').getAttribute("aria-pressed"),
  }));
  check("github explorer reset filters", ghReset.cards === 6 && ghReset.query === "" && ghReset.allPressed === "true", JSON.stringify(ghReset));

  await page.locator('[data-gh-chips] button[data-lang="Go"]').click();
  const ghLang = await page.evaluate(() => ({
    names: [...document.querySelectorAll(".gh-repo-name")].map((el) => el.textContent),
    goPressed: document.querySelector('[data-gh-chips] button[data-lang="Go"]').getAttribute("aria-pressed"),
    allPressed: document.querySelector('[data-gh-chips] button[data-lang=""]').getAttribute("aria-pressed"),
  }));
  check("github explorer language filter", ghLang.names.length === 2 && ghLang.names.includes("agentscope") && ghLang.names.includes("trace-lens") && ghLang.goPressed === "true" && ghLang.allPressed === "false", JSON.stringify(ghLang));

  await page.locator("[data-gh-reset]").click();
  await page.locator("#gh-sort").selectOption("name");
  const ghName = await page.evaluate(() => [...document.querySelectorAll(".gh-repo-name")].map((el) => el.textContent));
  check("github explorer sort by name", ghName[0] === "agentscope" && ghName.slice(0, 6).join(",") === "agentscope,artex-lab-setup,boxbox-replay,buktirilis,kevelry,relay-nest", JSON.stringify(ghName));

  await page.locator("[data-gh-reset]").click();
  await page.locator("[data-gh-show-all]").click();
  const ghAll = await page.evaluate(() => ({
    cards: document.querySelectorAll(".gh-repo").length,
    showAllHidden: document.querySelector("[data-gh-show-all]").hidden,
    status: document.querySelector("[data-gh-status]").textContent,
  }));
  check("github explorer show all", ghAll.cards === 8 && ghAll.showAllHidden && ghAll.status.includes("Showing 8 of 8"), JSON.stringify(ghAll));
  await page.locator("[data-gh-reset]").click();
  check("github explorer reuses single snapshot", ghRequests === 1, `requests=${ghRequests}`);

  // timeline interaction
  await page.locator("#experience").scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  await page.locator(".tbar--tw .tbar-label").hover();
  await page.waitForTimeout(220);
  const hover = await page.evaluate(() => {
    const bar = document.querySelector(".tbar--tw");
    const tip = bar.querySelector(".tbar-tip");
    return {
      visible: getComputedStyle(tip).visibility === "visible",
      focusing: document.querySelector(".timeline").classList.contains("is-focusing"),
      roleLinked: document.querySelector("#role-protergo-tw").classList.contains("is-linked"),
      dim: parseFloat(getComputedStyle(document.querySelector(".tbar--pe")).opacity),
    };
  });
  check("timeline hover tooltip", hover.visible && hover.focusing && hover.roleLinked && hover.dim < 0.5, JSON.stringify(hover));
  await page.keyboard.press("Escape");

  await page.locator(".tbar--bri .tbar-label").click();
  await page.waitForTimeout(250);
  const role = await page.evaluate(() => {
    const el = document.querySelector("#role-bri");
    const cs = getComputedStyle(el);
    const when = el.querySelector(".role-when").getBoundingClientRect();
    return { hash: location.hash, paddingLeft: cs.paddingLeft, gap: Math.round(when.left - el.getBoundingClientRect().left) };
  });
  check("timeline bar click target", role.hash === "#role-bri", JSON.stringify(role));
  check("highlight text spacing", role.paddingLeft === "20px" && role.gap >= 16, JSON.stringify(role));

  // copy email
  await page.locator("#contact").scrollIntoViewIfNeeded();
  await page.locator("[data-copy]").click();
  await page.waitForTimeout(150);
  const copy = await page.evaluate(() => ({ label: document.querySelector("[data-copy]").textContent, status: document.getElementById("copy-status").textContent }));
  check("copy email feedback", copy.label === "Copied" && copy.status.length > 0, JSON.stringify(copy));

  // scrollspy
  await page.locator("#work").scrollIntoViewIfNeeded();
  await page.waitForTimeout(450);
  const current = await page.evaluate(() => [...document.querySelectorAll(".nav a[aria-current='true']")].map((a) => a.getAttribute("href")));
  check("nav scrollspy", current.includes("#work"), current.join(","));

  // chat (stubbed)
  await page.locator("#assistant").scrollIntoViewIfNeeded();
  await page.locator("#chat-suggestions button").first().click();
  await page.waitForFunction(() => document.querySelectorAll(".msg-assistant:not(.msg-typing)").length >= 2, null, { timeout: 4000 });
  const chat = await page.evaluate(() => ({
    suggestions: getComputedStyle(document.getElementById("chat-suggestions")).display,
    strong: !!document.querySelector("#chat-log .msg:last-child .msg-text strong"),
    msgs: document.querySelectorAll("#chat-log .msg").length,
  }));
  const firstBody = botBodies[0] || { messages: [], session_id: "" };
  check("chat request contract", /^web-[A-Za-z0-9_-]{4,}$/.test(firstBody.session_id || "") && firstBody.messages.length === 1 && firstBody.messages[0].role === "user", JSON.stringify(firstBody));
  check("chat response rendered", chat.msgs === 3 && chat.strong && chat.suggestions === "none", JSON.stringify(chat));

  // responsive widths
  for (const width of [320, 390, 768, 1024, 1280, 1440, 1920, 2560]) {
    const p = await ctx.newPage();
    await p.setViewportSize({ width, height: 900 });
    await p.goto(BASE + "/", { waitUntil: "load" });
    await p.waitForTimeout(200);
    const m = await p.evaluate(() => {
      const line = document.querySelector("h1.display .line:last-child > span");
      return { overflowX: document.documentElement.scrollWidth > window.innerWidth, clipped: line.scrollWidth > Math.ceil(line.clientWidth) + 1 };
    });
    check(`layout @${width}`, !m.overflowX && !m.clipped, JSON.stringify(m));
    await p.close();
  }

  check("no browser requests to api.github.com", githubApiRequests.length === 0, githubApiRequests.join(","));

  // accessibility (desktop)
  if (!process.env.E2E_SKIP_AXE) {
    const violations = await runAxe(page);
    check("axe desktop violations", violations.length === 0, violations.map((v) => v.id).join(","));
  }
  check("no console errors", consoleErrors.length === 0, consoleErrors.slice(0, 2).join(" | "));
  await ctx.close();

  // ---------- github explorer error + retry (auto-load failure) ----------
  {
    const ectx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const ep = await ectx.newPage();
    let attempts = 0;
    await ep.route("**/api/nowplaying", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ state: "off" }) }));
    await ep.route("**/api/github", async (route) => {
      attempts++;
      if (attempts === 1) {
        await route.fulfill({ status: 200, contentType: "application/json", body: "{}" });
        return;
      }
      await route.fulfill({ status: 200, contentType: "application/json", body: ghFixture });
    });
    await ep.goto(BASE + "/", { waitUntil: "load" });
    await ep.waitForFunction(() => !document.querySelector("[data-gh-error]").hidden, null, { timeout: 3000 });
    const err = await ep.evaluate(() => ({
      text: document.querySelector("[data-gh-error]").textContent.replace(/\s+/g, " ").trim(),
      retryVisible: !document.querySelector("[data-gh-retry]").hidden && document.querySelector("[data-gh-error]").offsetParent !== null,
      cards: document.querySelectorAll(".gh-repo").length,
    }));
    check("github explorer error state + retry affordance", err.text.includes("GitHub data is unavailable right now") && err.retryVisible && err.cards === 0, JSON.stringify(err));
    await ep.locator("[data-gh-retry]").click();
    await ep.waitForFunction(() => document.querySelectorAll(".gh-repo").length > 0, null, { timeout: 3000 });
    const recovered = await ep.evaluate(() => ({
      cards: document.querySelectorAll(".gh-repo").length,
      errorHidden: document.querySelector("[data-gh-error]").hidden,
    }));
    check("github explorer retry recovers", attempts === 2 && recovered.cards === 6 && recovered.errorHidden, JSON.stringify({ attempts, recovered }));
    await ectx.close();
  }

  // ---------- mobile ----------
  const mctx = await browser.newContext({ viewport: { width: 390, height: 844 } });
  await mctx.addInitScript({ path: AXE_PATH });
  const mobile = await mctx.newPage();
  await mobile.route("**/api/nowplaying", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ state: "off" }) }));
  await mobile.route("**/api/github", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(ghSnapshot()) }));
  await mobile.goto(BASE + "/", { waitUntil: "load" });
  await mobile.waitForFunction(() => document.querySelectorAll(".gh-repo").length > 0, null, { timeout: 4000 });
  const mob = await mobile.evaluate(() => ({ overflowX: document.documentElement.scrollWidth > window.innerWidth, cards: document.querySelectorAll(".gh-repo").length }));
  check("mobile layout with explorer", !mob.overflowX && mob.cards === 6, JSON.stringify(mob));
  if (!process.env.E2E_SKIP_AXE) {
    const violations = await runAxe(mobile);
    check("axe mobile violations", violations.length === 0, violations.map((v) => v.id).join(","));
  }
  await mobile.setViewportSize({ width: 320, height: 800 });
  await mobile.waitForTimeout(150);
  const mob320 = await mobile.evaluate(() => ({ overflowX: document.documentElement.scrollWidth > window.innerWidth }));
  check("mobile explorer layout @320", !mob320.overflowX, JSON.stringify(mob320));
  await mctx.close();

  // ---------- reduced motion ----------
  const rctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: "reduce" });
  const rm = await rctx.newPage();
  await rm.route("**/api/nowplaying", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ state: "off" }) }));
  await rm.goto(BASE + "/", { waitUntil: "load" });
  await rm.waitForTimeout(250);
  const reduced = await rm.evaluate(() => ({
    h1: getComputedStyle(document.querySelector("h1 .line > span")).animationName,
    wire: getComputedStyle(document.querySelector(".node .wire")).animationName,
    pulse: getComputedStyle(document.querySelector(".pulse")).display,
    msg: getComputedStyle(document.querySelector(".msg")).animationName,
    tbar: getComputedStyle(document.querySelector(".tbar")).transitionDuration,
  }));
  check("reduced motion", reduced.h1 === "none" && reduced.wire === "none" && reduced.pulse === "none" && reduced.msg === "none" && reduced.tbar === "0s", JSON.stringify(reduced));
  await rctx.close();
} finally {
  await browser.close();
}

const failed = results.filter((r) => !r.ok);
console.log(`\n${results.length - failed.length}/${results.length} checks passed`);
if (failed.length) {
  console.error("Failed checks:", failed.map((f) => f.name).join(", "));
  process.exit(1);
}
