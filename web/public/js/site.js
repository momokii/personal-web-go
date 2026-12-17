(function () {
  "use strict";

  // --- now playing line in the title block ---
  var trackEl = document.getElementById("now-track");
  if (trackEl && window.fetch) {
    fetch("/api/nowplaying", { cache: "no-store" })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (data) {
        if (!data || !data.track) return;
        if (data.state !== "active" && data.state !== "idle") return;
        var text = "Listening to " + data.track + (data.artist ? " by " + data.artist : "") + ".";
        trackEl.textContent = text;
        trackEl.hidden = false;
      })
      .catch(function () {});
  }

  // --- nav scrollspy ---
  var navLinks = Array.prototype.slice.call(document.querySelectorAll(".nav a[href^='#']"));
  if (navLinks.length && "IntersectionObserver" in window) {
    var visible = {};
    var applyCurrent = function () {
      var current = null;
      navLinks.forEach(function (a) {
        if (visible[a.getAttribute("href").slice(1)]) current = a.getAttribute("href");
      });
      navLinks.forEach(function (a) {
        if (a.getAttribute("href") === current) a.setAttribute("aria-current", "true");
        else a.removeAttribute("aria-current");
      });
    };
    var spy = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) { visible[entry.target.id] = entry.isIntersecting; });
      applyCurrent();
    }, { rootMargin: "-35% 0px -55% 0px", threshold: 0 });
    navLinks.forEach(function (a) {
      var section = document.getElementById(a.getAttribute("href").slice(1));
      if (section) spy.observe(section);
    });
  }

  // --- copy email button (clipboard API + fallback for non-secure contexts) ---
  var copyBtn = document.querySelector("[data-copy]");
  var copyStatus = document.getElementById("copy-status");
  if (copyBtn) {
    var copyValue = copyBtn.getAttribute("data-copy") || "";
    var copyTimer = null;
    var finishCopy = function (ok) {
      copyBtn.textContent = ok ? "Copied" : "Copy failed";
      copyBtn.classList.toggle("is-copied", ok);
      if (copyStatus) copyStatus.textContent = ok ? "Email address copied to clipboard." : "Could not copy email; use the Email me link instead.";
      clearTimeout(copyTimer);
      copyTimer = setTimeout(function () {
        copyBtn.textContent = "Copy email";
        copyBtn.classList.remove("is-copied");
      }, 1600);
    };
    var legacyCopy = function (text) {
      var area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      var ok = false;
      try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
      if (area.parentNode) area.parentNode.removeChild(area);
      return ok;
    };
    copyBtn.addEventListener("click", function () {
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(copyValue).then(
          function () { finishCopy(true); },
          function () { finishCopy(legacyCopy(copyValue)); }
        );
      } else {
        finishCopy(legacyCopy(copyValue));
      }
    });
  }

  // --- interactive experience timeline ---
  var timeline = document.querySelector("[data-timeline]");
  if (timeline) {
    var bars = Array.prototype.slice.call(timeline.querySelectorAll(".tbar"));
    var roleFor = function (bar) {
      return document.querySelector('.role[data-role="' + bar.getAttribute("data-role") + '"]');
    };
    var clearTimeline = function () {
      timeline.classList.remove("is-focusing");
      bars.forEach(function (bar) {
        bar.classList.remove("is-active");
        var role = roleFor(bar);
        if (role) role.classList.remove("is-linked");
      });
    };
    var activateBar = function (bar) {
      clearTimeline();
      timeline.classList.add("is-focusing");
      bar.classList.add("is-active");
      var role = roleFor(bar);
      if (role) role.classList.add("is-linked");
    };
    var barFrom = function (target) {
      return target && target.closest ? target.closest(".tbar") : null;
    };
    timeline.addEventListener("pointerover", function (e) {
      var bar = barFrom(e.target);
      if (bar) activateBar(bar);
    });
    timeline.addEventListener("pointerout", function (e) {
      var bar = barFrom(e.target);
      if (bar && !bar.contains(e.relatedTarget)) clearTimeline();
    });
    timeline.addEventListener("focusin", function (e) {
      var bar = barFrom(e.target);
      if (bar) activateBar(bar);
    });
    timeline.addEventListener("focusout", function (e) {
      if (barFrom(e.target)) clearTimeline();
    });
    document.addEventListener("keydown", function (e) {
      if (e.key === "Escape") clearTimeline();
    });
    Array.prototype.forEach.call(document.querySelectorAll(".role[data-role]"), function (role) {
      var bar = timeline.querySelector('.tbar[data-role="' + role.getAttribute("data-role") + '"]');
      if (!bar) return;
      var link = function () { bar.classList.add("is-linked"); };
      var unlink = function () { bar.classList.remove("is-linked"); };
      role.addEventListener("pointerenter", link);
      role.addEventListener("pointerleave", unlink);
      role.addEventListener("focusin", link);
      role.addEventListener("focusout", unlink);
    });
  }

  // --- relative timestamps for server-rendered GitHub snapshots ---
  function parseDate(value) {
    if (!value) return null;
    var date = new Date(value);
    return isNaN(date.getTime()) ? null : date;
  }
  function relativeTime(value) {
    var date = parseDate(value);
    if (!date) return value || "";
    var diff = Date.now() - date.getTime();
    if (diff < 0) diff = 0;
    var minutes = Math.floor(diff / 60000);
    if (minutes < 1) return "just now";
    if (minutes < 60) return minutes + (minutes === 1 ? " minute ago" : " minutes ago");
    var hours = Math.floor(minutes / 60);
    if (hours < 24) return hours + (hours === 1 ? " hour ago" : " hours ago");
    var days = Math.floor(hours / 24);
    if (days < 30) return days + (days === 1 ? " day ago" : " days ago");
    var months = Math.floor(days / 30);
    if (months < 12) return months + (months === 1 ? " month ago" : " months ago");
    var years = Math.floor(days / 365);
    return years + (years === 1 ? " year ago" : " years ago");
  }
  function absoluteTitle(date) {
    try {
      return date.toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
    } catch (e) {
      return date.toISOString().slice(0, 10);
    }
  }
  function enhanceRelativeTimes(root) {
    var times = (root || document).querySelectorAll("time[data-relative]");
    Array.prototype.forEach.call(times, function (time) {
      var raw = time.getAttribute("datetime");
      var date = parseDate(raw);
      if (!date) return;
      time.textContent = relativeTime(raw);
      time.setAttribute("title", absoluteTitle(date));
    });
  }
  enhanceRelativeTimes(document);

  // --- GitHub project explorer (one same-origin fetch, client-side filter/sort) ---
  var explorer = document.querySelector("[data-gh-explorer]");
  if (explorer) {
    var loadBtn = explorer.querySelector("[data-gh-load]");
    var ghPanel = explorer.querySelector("[data-gh-panel]");
    var ghStatus = explorer.querySelector("[data-gh-status]");
    var ghError = explorer.querySelector("[data-gh-error]");
    var retryBtn = explorer.querySelector("[data-gh-retry]");
    var summaryEl = explorer.querySelector("[data-gh-summary]");
    var histEl = explorer.querySelector("[data-gh-hist]");
    var searchEl = explorer.querySelector("#gh-search");
    var sortEl = explorer.querySelector("#gh-sort");
    var chipsEl = explorer.querySelector("[data-gh-chips]");
    var reposEl = explorer.querySelector("[data-gh-repos]");
    var emptyEl = explorer.querySelector("[data-gh-empty]");
    var showAllBtn = explorer.querySelector("[data-gh-show-all]");
    var resetBtn = explorer.querySelector("[data-gh-reset]");

    var ghState = {
      loaded: false,
      loading: false,
      username: "momokii",
      repos: [],
      languages: [],
      profile: {},
      lastPush: "",
      query: "",
      language: "",
      sort: "signal",
      showAll: false,
      pageSize: 6
    };

    if (loadBtn) loadBtn.hidden = false;

    function setStatus(text) {
      if (ghStatus) ghStatus.textContent = text || "";
    }
    function showError(show) {
      if (ghError) ghError.hidden = !show;
      if (show && ghPanel) ghPanel.hidden = true;
    }
    function repoLink(name) {
      var user = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$/.test(ghState.username) ? ghState.username : "momokii";
      var repo = /^[A-Za-z0-9._-]+$/.test(String(name || "")) ? String(name) : "";
      return repo ? "https://github.com/" + user + "/" + encodeURIComponent(repo) : "https://github.com/" + user;
    }
    function renderSummary() {
      if (summaryEl) {
        var count = typeof ghState.profile.public_repos === "number" ? ghState.profile.public_repos : ghState.repos.length;
        var text = count + " public repositories";
        if (ghState.lastPush) text += " · last push " + relativeTime(ghState.lastPush);
        summaryEl.textContent = text;
      }
      if (histEl) {
        histEl.textContent = "";
        ghState.languages.slice(0, 8).forEach(function (lang) {
          if (!lang || !lang.name) return;
          var item = document.createElement("span");
          item.className = "gh-hist-item";
          item.setAttribute("role", "listitem");
          var name = document.createElement("span");
          name.textContent = String(lang.name);
          var cnt = document.createElement("b");
          cnt.textContent = String(typeof lang.count === "number" ? lang.count : 0);
          item.appendChild(name);
          item.appendChild(cnt);
          histEl.appendChild(item);
        });
        histEl.hidden = histEl.childNodes.length === 0;
      }
    }
    function renderChips() {
      if (!chipsEl) return;
      chipsEl.textContent = "";
      var counts = {};
      ghState.repos.forEach(function (repo) {
        if (typeof repo.language === "string" && repo.language) counts[repo.language] = (counts[repo.language] || 0) + 1;
      });
      var langs = Object.keys(counts).sort(function (a, b) {
        if (counts[b] !== counts[a]) return counts[b] - counts[a];
        return a.localeCompare(b);
      });
      var makeChip = function (label, value) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "chip chip-sm gh-chip";
        btn.setAttribute("data-lang", value);
        btn.setAttribute("aria-pressed", ghState.language === value ? "true" : "false");
        btn.textContent = label;
        return btn;
      };
      chipsEl.appendChild(makeChip("All (" + ghState.repos.length + ")", ""));
      langs.forEach(function (lang) {
        chipsEl.appendChild(makeChip(lang + " (" + counts[lang] + ")", lang));
      });
    }
    function syncChips() {
      if (!chipsEl) return;
      Array.prototype.forEach.call(chipsEl.querySelectorAll("button[data-lang]"), function (btn) {
        btn.setAttribute("aria-pressed", btn.getAttribute("data-lang") === ghState.language ? "true" : "false");
      });
    }
    function buildRepoCard(repo) {
      var li = document.createElement("li");
      li.className = "gh-repo";
      var head = document.createElement("div");
      head.className = "gh-repo-head";
      var nameLink = document.createElement("a");
      nameLink.className = "gh-repo-name";
      nameLink.href = repoLink(repo.name);
      nameLink.textContent = String(repo.name || "");
      head.appendChild(nameLink);
      if (typeof repo.language === "string" && repo.language) {
        var lang = document.createElement("span");
        lang.className = "gh-lang";
        lang.textContent = repo.language;
        head.appendChild(lang);
      }
      li.appendChild(head);
      var desc = document.createElement("p");
      desc.className = "gh-repo-desc";
      desc.textContent = String(repo.description || "");
      li.appendChild(desc);
      var meta = document.createElement("p");
      meta.className = "gh-repo-meta";
      var prefix = document.createElement("span");
      prefix.textContent = "pushed ";
      meta.appendChild(prefix);
      var time = document.createElement("time");
      time.setAttribute("datetime", String(repo.pushed_at || ""));
      time.textContent = relativeTime(repo.pushed_at);
      var date = parseDate(repo.pushed_at);
      if (date) time.setAttribute("title", absoluteTitle(date));
      meta.appendChild(time);
      if (typeof repo.stars === "number" && repo.stars > 0) {
        var stars = document.createElement("span");
        stars.textContent = "· " + repo.stars + (repo.stars === 1 ? " star" : " stars");
        meta.appendChild(stars);
      }
      li.appendChild(meta);
      return li;
    }
    function renderRepos() {
      if (!reposEl) return;
      var query = ghState.query.trim().toLowerCase();
      var filtered = ghState.repos.filter(function (repo) {
        if (ghState.language && repo.language !== ghState.language) return false;
        if (!query) return true;
        var hay = (String(repo.name || "") + " " + String(repo.description || "")).toLowerCase();
        return hay.indexOf(query) !== -1;
      });
      var sorted = filtered.slice().sort(function (a, b) {
        if (ghState.sort === "name") return String(a.name || "").localeCompare(String(b.name || ""));
        if (ghState.sort === "stars") {
          var starsDiff = (Number(b.stars) || 0) - (Number(a.stars) || 0);
          if (starsDiff !== 0) return starsDiff;
        }
        if (ghState.sort === "pushed" || ghState.sort === "signal") {
          var bDate = parseDate(b.pushed_at);
          var aDate = parseDate(a.pushed_at);
          var pushedDiff = (bDate ? bDate.getTime() : 0) - (aDate ? aDate.getTime() : 0);
          if (ghState.sort === "pushed" && pushedDiff !== 0) return pushedDiff;
          if (ghState.sort === "signal") {
            var scoreDiff = (Number(b.score) || 0) - (Number(a.score) || 0);
            if (scoreDiff !== 0) return scoreDiff;
            if (pushedDiff !== 0) return pushedDiff;
          }
        }
        return String(a.name || "").localeCompare(String(b.name || ""));
      });
      var hasFilter = query !== "" || ghState.language !== "";
      if (resetBtn) resetBtn.hidden = !(hasFilter || ghState.sort !== "signal" || ghState.showAll);
      if (showAllBtn) {
        var canExpand = sorted.length > ghState.pageSize && !ghState.showAll;
        showAllBtn.hidden = !canExpand;
        showAllBtn.textContent = "Show all " + sorted.length + " repositories";
      }
      reposEl.textContent = "";
      if (emptyEl) emptyEl.hidden = sorted.length !== 0;
      var visible = ghState.showAll ? sorted : sorted.slice(0, ghState.pageSize);
      visible.forEach(function (repo) { reposEl.appendChild(buildRepoCard(repo)); });
      setStatus(sorted.length === 0 ? "0 repositories match." : "Showing " + visible.length + " of " + sorted.length + " repositories.");
    }
    function loadGitHub() {
      if (ghState.loading || ghState.loaded) return;
      ghState.loading = true;
      if (loadBtn) { loadBtn.disabled = true; loadBtn.textContent = "Loading…"; }
      if (retryBtn) retryBtn.disabled = true;
      showError(false);
      setStatus("Loading repositories…");
      fetch("/api/github", { cache: "no-store" })
        .then(function (response) {
          if (!response.ok) throw new Error("github endpoint status " + response.status);
          return response.json();
        })
        .then(function (data) {
          if (!data || !Array.isArray(data.recent) || !Array.isArray(data.languages) || !data.fetched_at || data.recent.length === 0) {
            throw new Error("github snapshot is not ready");
          }
          ghState.loaded = true;
          ghState.repos = data.recent.slice();
          ghState.languages = data.languages;
          ghState.profile = data.profile || {};
          ghState.lastPush = data.last_push || "";
          if (typeof data.username === "string" && data.username) ghState.username = data.username;
          if (loadBtn) loadBtn.hidden = true;
          if (ghPanel) ghPanel.hidden = false;
          renderSummary();
          renderChips();
          renderRepos();
          enhanceRelativeTimes(explorer);
        })
        .catch(function () {
          setStatus("");
          showError(true);
          if (loadBtn) loadBtn.hidden = false;
        })
        .then(function () {
          ghState.loading = false;
          if (loadBtn) { loadBtn.disabled = false; loadBtn.textContent = "Load repositories"; }
          if (retryBtn) retryBtn.disabled = false;
        });
    }
    if (searchEl) searchEl.addEventListener("input", function () {
      ghState.query = searchEl.value || "";
      ghState.showAll = false;
      renderRepos();
    });
    if (sortEl) sortEl.addEventListener("change", function () {
      ghState.sort = sortEl.value || "signal";
      renderRepos();
    });
    if (chipsEl) chipsEl.addEventListener("click", function (event) {
      var btn = event.target.closest ? event.target.closest("button[data-lang]") : null;
      if (!btn) return;
      ghState.language = btn.getAttribute("data-lang") || "";
      ghState.showAll = false;
      syncChips();
      renderRepos();
    });
    if (showAllBtn) showAllBtn.addEventListener("click", function () {
      ghState.showAll = true;
      renderRepos();
    });
    if (resetBtn) resetBtn.addEventListener("click", function () {
      ghState.query = "";
      ghState.language = "";
      ghState.sort = "signal";
      ghState.showAll = false;
      if (searchEl) searchEl.value = "";
      if (sortEl) sortEl.value = "signal";
      syncChips();
      renderRepos();
    });
    if (loadBtn) loadBtn.addEventListener("click", loadGitHub);
    if (retryBtn) retryBtn.addEventListener("click", loadGitHub);
  }

  // --- assistant chat (multi-turn, KB-backed by /api/bot via OpenCode Go) ---
  var form = document.getElementById("ask-form");
  var input = document.getElementById("chat-input");
  var button = form ? form.querySelector("button[type=submit]") : null;
  var log = document.getElementById("chat-log");
  var panel = document.getElementById("assistant-panel") || document.getElementById("assistant");
  var suggestions = document.getElementById("chat-suggestions");
  if (!form || !input || !button || !log) return;

  var sessionId = "web-" + (function () {
    if (window.crypto && typeof window.crypto.randomUUID === "function") return window.crypto.randomUUID();
    return Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10);
  })();
  var history = [];
  var sending = false;
  var MAX_HISTORY = 10;
  var ERROR_TEXT = "The assistant is not answering right now. Email kelanachandra7@gmail.com and I'll reply.";

  function scrollToLatest() {
    log.scrollTop = log.scrollHeight;
  }

  // Safe markdown-lite: only **bold** becomes <strong>; everything else is text.
  function renderText(el, text) {
    text.split(/(\*\*[^*\n]+\*\*)/g).forEach(function (part) {
      if (!part) return;
      if (part.length > 4 && part.slice(0, 2) === "**" && part.slice(-2) === "**") {
        var strong = document.createElement("strong");
        strong.textContent = part.slice(2, -2);
        el.appendChild(strong);
      } else {
        el.appendChild(document.createTextNode(part));
      }
    });
  }

  function addMessage(role, text, opts) {
    opts = opts || {};
    var box = document.createElement("div");
    box.className = "msg " + (role === "user" ? "msg-user" : "msg-assistant") + (opts.error ? " msg-error" : "");
    var label = document.createElement("p");
    label.className = "msg-role";
    label.textContent = role === "user" ? "You" : "Kelana AI";
    var body = document.createElement("p");
    body.className = "msg-text";
    renderText(body, text);
    box.appendChild(label);
    box.appendChild(body);
    log.appendChild(box);
    scrollToLatest();
    return box;
  }

  function addTyping() {
    var box = document.createElement("div");
    box.className = "msg msg-assistant msg-typing";
    var label = document.createElement("p");
    label.className = "msg-role";
    label.textContent = "Kelana AI";
    var body = document.createElement("p");
    body.className = "msg-text";
    var sr = document.createElement("span");
    sr.className = "sr";
    sr.textContent = "Kelana AI is answering";
    body.appendChild(sr);
    for (var i = 0; i < 3; i++) {
      var dot = document.createElement("span");
      dot.className = "tdot";
      dot.setAttribute("aria-hidden", "true");
      body.appendChild(dot);
    }
    box.appendChild(label);
    box.appendChild(body);
    log.appendChild(box);
    scrollToLatest();
    return box;
  }

  function setBusy(busy) {
    sending = busy;
    button.disabled = busy;
    input.disabled = busy;
    button.textContent = busy ? "Sending…" : "Send question";
  }

  function ask(rawQuestion) {
    var question = (rawQuestion || "").trim();
    if (!question || sending) return;

    if (panel) panel.classList.add("has-messages");
    input.value = "";
    addMessage("user", question);
    var typing = addTyping();
    setBusy(true);

    var recent = history.slice(-(MAX_HISTORY - 1));
    if (recent.length && recent[0].role !== "user") recent = recent.slice(1);
    var payload = recent.concat([{ role: "user", content: question }]);

    fetch("/api/bot", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ messages: payload, session_id: sessionId })
    })
      .then(function (response) {
        return response.json().then(
          function (data) { return { ok: response.ok, data: data }; },
          function () { return { ok: false, data: null }; }
        );
      })
      .then(function (result) {
        var content = result.ok && result.data && result.data.data && result.data.data.content;
        if (typeof content !== "string" || content.length === 0) throw new Error("empty response");
        typing.remove();
        addMessage("assistant", content);
        history.push({ role: "user", content: question });
        history.push({ role: "assistant", content: content });
        if (history.length > MAX_HISTORY) history = history.slice(-MAX_HISTORY);
      })
      .catch(function () {
        if (typing.parentNode) typing.remove();
        addMessage("assistant", ERROR_TEXT, { error: true });
      })
      .then(function () {
        setBusy(false);
        input.focus();
      });
  }

  form.addEventListener("submit", function (event) {
    event.preventDefault();
    ask(input.value);
  });

  if (suggestions) {
    suggestions.addEventListener("click", function (event) {
      var btn = event.target.closest ? event.target.closest("button[data-question]") : null;
      if (!btn || sending) return;
      ask(btn.getAttribute("data-question") || "");
    });
  }
})();
