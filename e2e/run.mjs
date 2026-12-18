// End-to-end checks for kelanach.xyz. Usage:
//   cd e2e && npm install && npm test
//   E2E_URL=http://100.124.184.116:3002 npm test
//   CHROME_PATH=/path/to/chrome npm test
//
// The assistant and now-playing endpoints are stubbed in the browser, so the
// run never spends OpenCode Go quota or calls Last.fm. The GitHub overview and
// selected work are server-rendered from the in-memory cache; when the cache is
// warm the run validates all dynamic cards and charts, otherwise it validates
// the explicit cold fallback. No browser request is made to /api/github.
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
      !!ghBody.overview &&
      Array.isArray(ghBody.overview.pushed_by_month) &&
      Array.isArray(ghBody.overview.top_languages) &&
      Array.isArray(ghBody.selected) &&
      !("featured" in ghBody) &&
      !("recent" in ghBody),
    `status=${ghRes.status} body=${JSON.stringify(ghBody).slice(0, 160)}`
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
  const apiRequests = [];
  page.on("request", (req) => {
    const url = req.url();
    if (url.includes("/api/github") || url.includes("api.github.com")) apiRequests.push(url);
  });
  const botBodies = [];
  await page.route("**/api/bot", async (route) => {
    botBodies.push(JSON.parse(route.request().postData()));
    await new Promise((r) => setTimeout(r, 40));
    route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ error: false, data: { content: "Kelana builds **Go** backends." } }) });
  });

  await page.goto(BASE + "/", { waitUntil: "load" });
  await page.waitForTimeout(600);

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
  const mapNodes = await page.evaluate(() => [...document.querySelectorAll(".schematic .node[data-href]")].map((n) => ({ href: n.getAttribute("data-href"), role: n.getAttribute("role"), tabindex: n.getAttribute("tabindex"), exists: !!document.querySelector(n.getAttribute("data-href")) })));
  check("site map nodes target existing sections", mapNodes.length === 7 && mapNodes.every((n) => n.exists && n.role === "link" && n.tabindex === "0"), JSON.stringify(mapNodes));
  await page.locator(".schematic .node[data-href]").first().focus();
  await page.keyboard.press("Enter");
  await page.waitForTimeout(250);
  const mapNav = await page.evaluate(() => location.hash);
  check("site map keyboard navigation", mapNav === "#work", mapNav);

  await page.locator("#about").scrollIntoViewIfNeeded();
  await page.waitForTimeout(500);
  const portraitLoaded = await page.evaluate(() => { const i = document.querySelector(".portrait img"); return i.complete && i.naturalWidth === 640; });
  check("portrait image loads", portraitLoaded);

  if (structure.posts > 0) {
    await page.locator("#writing").scrollIntoViewIfNeeded();
    await page.waitForTimeout(2000);
    const thumbs = await page.evaluate(() => [...document.querySelectorAll(".post-thumb")].map((i) => ({ w: i.getAttribute("width"), h: i.getAttribute("height"), lazy: i.getAttribute("loading"), alt: i.getAttribute("alt") })));
    check("medium thumbnails", thumbs.length === structure.posts && thumbs.every((t) => t.w === "320" && t.h === "213" && t.lazy === "lazy" && t.alt === ""), JSON.stringify(thumbs.slice(0, 2)));
  }

  // Work: GitHub overview + dynamic selected work (SSR from cache)
  await page.locator("#work").scrollIntoViewIfNeeded();
  await page.waitForTimeout(250);
  const work = await page.evaluate(() => {
    const cards = [...document.querySelectorAll(".work-card")].map((card) => {
      const nameLink = card.querySelector(".work-name a");
      const time = card.querySelector("time");
      const footLinks = [...card.querySelectorAll(".work-card-foot a")].map((a) => ({ text: a.textContent.trim(), href: a.getAttribute("href") }));
      return {
        id: card.id,
        rank: card.querySelector(".work-rank")?.textContent.trim(),
        name: card.querySelector(".work-name")?.textContent.trim(),
        href: nameLink?.getAttribute("href"),
        desc: card.querySelector(".work-desc")?.textContent.trim(),
        svgRects: card.querySelectorAll("svg.lang-bar rect").length,
        legendItems: card.querySelectorAll(".lang-legend li").length,
        statCells: card.querySelectorAll(".repo-stats > div").length,
        commits: card.querySelector(".repo-stats > div dd")?.textContent.trim(),
        score: card.querySelector(".work-score")?.textContent.trim(),
        timeDt: time?.getAttribute("datetime"),
        timeText: time?.textContent,
        timeTitle: time?.getAttribute("title"),
        footLinks,
      };
    });
    return {
      cards,
      title: document.getElementById("work-title")?.textContent.trim(),
      selectedTitle: document.getElementById("selected-work")?.textContent.trim(),
      overview: !!document.querySelector("#github-overview"),
      overviewTitle: document.querySelector("#overview-title")?.textContent.trim(),
      stats: [...document.querySelectorAll(".ov-stats > div")].map((d) => ({ label: d.querySelector("dt")?.textContent.trim(), value: d.querySelector("dd")?.textContent.trim() })),
      pulse: [...document.querySelectorAll(".pulse-col")].map((col) => ({
        label: col.querySelector(".pulse-month")?.textContent.trim(),
        count: col.querySelector(".pulse-count")?.textContent.trim(),
        height: parseFloat(col.querySelector(".pulse-bar rect")?.getAttribute("height") || "0"),
        peak: col.querySelector(".pulse-bar")?.classList.contains("is-peak"),
      })),
      mix: [...document.querySelectorAll(".mix-row")].map((row) => ({
        name: row.querySelector(".mix-name")?.textContent.trim(),
        count: Number((row.querySelector(".mix-count")?.textContent || "").trim()),
        width: parseFloat(row.querySelector(".mix-track rect")?.getAttribute("width") || "0"),
      })),
      pulseTriggers: document.querySelectorAll(".pulse-trigger").length,
      pulseTips: document.querySelectorAll(".pulse-tip").length,
      mixTriggers: document.querySelectorAll(".mix-trigger").length,
      mixTips: document.querySelectorAll(".mix-tip").length,
      scoreTriggers: document.querySelectorAll(".work-score").length,
      scoreTips: document.querySelectorAll(".work-tip").length,
      liveLine: document.querySelector(".work-live-line")?.textContent.replace(/\s+/g, " ").trim() || "",
      jump: document.querySelector(".work-live-line a")?.getAttribute("href") || "",
      srPulse: document.querySelector(".ov-pulse .sr")?.textContent || "",
      srMix: document.querySelector(".ov-lang .sr")?.textContent || "",
      empty: document.querySelector("#work .empty-note")?.textContent.replace(/\s+/g, " ").trim() || "",
      hasLegacy: !!document.querySelector(".project-grid, .project-cta, .fig-card, .repo-live, .gh-explorer, [data-gh-load]"),
      relativeTimes: [...document.querySelectorAll("#work time[data-relative]")].map((t) => ({ dt: t.getAttribute("datetime"), text: t.textContent, title: t.getAttribute("title") })),
    };
  });
  check("work section headings", work.title === "Open source" && work.selectedTitle === "Selected work", `${work.title} / ${work.selectedTitle}`);
  check("no legacy static project cards or explorer", !work.hasLegacy);
  const warm = work.cards.length > 0;
  if (warm) {
    check(
      "github overview rendered with stats and charts",
      work.overview &&
        work.overviewTitle === "GitHub overview" &&
        work.stats.length === 4 &&
        work.stats.every((s) => !!s.label && /^\d+$/.test(s.value || "")) &&
        work.pulse.length === 12 &&
        work.pulseTriggers === 12 &&
        work.pulseTips === 12 &&
        work.mix.length >= 1 &&
        work.mixTriggers === work.mix.length &&
        work.mixTips === work.mix.length &&
        work.pulse.some((p) => p.peak) &&
        work.pulse.every((p) => p.height >= 0 && p.height <= 100 && !!p.label && /^\d+$/.test(p.count || "")) &&
        work.srPulse.includes("latest push month") &&
        work.srMix.includes("primary language"),
      JSON.stringify({ stats: work.stats, pulse: work.pulse.slice(-2), mix: work.mix.slice(0, 2) })
    );
    check(
      "github live summary visible in work header",
      work.liveLine.includes("GitHub live:") && work.liveLine.includes("public repos") && work.liveLine.includes("last push") && work.jump === "#selected-work",
      work.liveLine
    );
    check(
      "selected work renders six dynamic cards",
      work.cards.length === 6 &&
        work.scoreTriggers === 6 &&
        work.scoreTips === 6 &&
        new Set(work.cards.map((c) => c.id)).size === 6 &&
        work.cards.every(
          (c, i) =>
            c.rank === String(i + 1).padStart(2, "0") &&
            !!c.name &&
            c.id === "work-" + c.name &&
            c.href &&
            c.href.startsWith("https://github.com/momokii/") &&
            !!c.desc &&
            c.desc.length >= 20 &&
            c.svgRects > 0 &&
            c.legendItems > 0 &&
            c.statCells >= 2 &&
            /\d+/.test(c.commits || "") &&
            /^Score \d+/.test(c.score || "") &&
            !!c.timeDt &&
            !!c.timeText &&
            !!c.timeTitle &&
            c.footLinks.some((l) => l.text === "Repository" && l.href === c.href)
        ),
      JSON.stringify(work.cards.slice(0, 2))
    );
    check(
      "work relative timestamps enhanced",
      work.relativeTimes.length > 0 && work.relativeTimes.every((t) => !!t.dt && !!t.text && !!t.title && /ago|just now/.test(t.text)),
      JSON.stringify(work.relativeTimes.slice(0, 2))
    );
    check(
      "language mix rows have live counts and bar widths",
      work.mix.every((r) => !!r.name && r.count > 0 && r.width > 0 && r.width <= 100),
      JSON.stringify(work.mix)
    );

    const pulseCol = page.locator(".pulse-col").last();
    await pulseCol.locator(".pulse-trigger").hover();
    await page.waitForTimeout(180);
    const pulseTip = await pulseCol.locator(".pulse-tip").evaluate((el) => ({
      visible: getComputedStyle(el).visibility === "visible" && parseFloat(getComputedStyle(el).opacity) > 0.5,
      text: el.textContent.replace(/\s+/g, " ").trim(),
    }));
    check("pulse hover popover shows month + repositories", pulseTip.visible && /[A-Z][a-z]{2} 20\d{2}/.test(pulseTip.text) && /·\s*\d+\s*repos?/.test(pulseTip.text) && pulseTip.text.length > 30, JSON.stringify(pulseTip));

    const mixRow = page.locator(".mix-row").first();
    await mixRow.locator(".mix-trigger").hover();
    await page.waitForTimeout(180);
    const mixTip = await mixRow.locator(".mix-tip").evaluate((el) => ({
      visible: getComputedStyle(el).visibility === "visible" && parseFloat(getComputedStyle(el).opacity) > 0.5,
      text: el.textContent.replace(/\s+/g, " ").trim(),
    }));
    check("language hover popover shows share + repositories", mixTip.visible && mixTip.text.includes("%") && /\d+\s+repos?/.test(mixTip.text) && mixTip.text.length > 25, JSON.stringify(mixTip));

    const scoreWrap = page.locator(".work-card").first().locator(".work-score-wrap");
    await scoreWrap.locator(".work-score").hover();
    await page.waitForTimeout(180);
    const scoreTip = await scoreWrap.locator(".work-tip").evaluate((el) => ({
      visible: getComputedStyle(el).visibility === "visible" && parseFloat(getComputedStyle(el).opacity) > 0.5,
      text: el.textContent.replace(/\s+/g, " ").trim(),
    }));
    check("selected work score hover popover", scoreTip.visible && scoreTip.text.includes("Signal score") && scoreTip.text.includes("Recency") && scoreTip.text.includes("Stars"), JSON.stringify(scoreTip));

    await page.mouse.move(4, 4);
    await page.waitForTimeout(120);
    await scoreWrap.locator(".work-score").focus();
    await page.waitForTimeout(120);
    const focusedTip = await scoreWrap.locator(".work-tip").evaluate((el) => getComputedStyle(el).visibility === "visible");
    await page.keyboard.press("Escape");
    await page.waitForTimeout(260);
    const afterEscape = await scoreWrap.evaluate((el) => ({
      active: document.activeElement ? document.activeElement.className : "",
      visible: getComputedStyle(el.querySelector(".work-tip")).visibility === "visible",
    }));
    check("score popover keyboard focus + Escape", focusedTip && !afterEscape.visible, JSON.stringify({ focusedTip, afterEscape }));
  } else {
    check(
      "cold GitHub fallback is meaningful",
      work.empty.includes("Live GitHub data is unavailable right now.") && work.empty.includes("github.com/momokii") && !work.overview,
      JSON.stringify(work.empty)
    );
  }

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

  check("no browser requests to /api/github or api.github.com", apiRequests.length === 0, apiRequests.join(","));

  // accessibility (desktop)
  if (!process.env.E2E_SKIP_AXE) {
    const violations = await runAxe(page);
    check("axe desktop violations", violations.length === 0, violations.map((v) => v.id).join(","));
  }
  check("no console errors", consoleErrors.length === 0, consoleErrors.slice(0, 2).join(" | "));
  await ctx.close();

  // ---------- mobile ----------
  const mctx = await browser.newContext({ viewport: { width: 390, height: 844 } });
  await mctx.addInitScript({ path: AXE_PATH });
  const mobile = await mctx.newPage();
  await mobile.route("**/api/nowplaying", (r) => r.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ state: "off" }) }));
  await mobile.goto(BASE + "/", { waitUntil: "load" });
  await mobile.waitForTimeout(500);
  const mob = await mobile.evaluate(() => {
    const tip = document.querySelector(".pulse-tip");
    return {
      overflowX: document.documentElement.scrollWidth > window.innerWidth,
      cards: document.querySelectorAll(".work-card").length,
      pulse: document.querySelectorAll(".pulse-col").length,
      fallback: !!document.querySelector("#work .empty-note"),
      tipDisplay: tip ? getComputedStyle(tip).display : "none",
    };
  });
  const mobileWorkOK = mob.cards > 0 ? mob.cards === 6 : mob.fallback;
  check("mobile layout with dynamic work", !mob.overflowX && mobileWorkOK && (mob.cards === 0 || (mob.pulse === 12 && mob.tipDisplay === "none")), JSON.stringify(mob));
  if (!process.env.E2E_SKIP_AXE) {
    const violations = await runAxe(mobile);
    check("axe mobile violations", violations.length === 0, violations.map((v) => v.id).join(","));
  }
  await mobile.setViewportSize({ width: 320, height: 800 });
  await mobile.waitForTimeout(150);
  const mob320 = await mobile.evaluate(() => ({ overflowX: document.documentElement.scrollWidth > window.innerWidth }));
  check("mobile work layout @320", !mob320.overflowX, JSON.stringify(mob320));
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
