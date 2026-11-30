"use strict";

(() => {
  const by = (id) => document.getElementById(id);
  const account = by("h2h-account-view"), match = by("h2h-match-view");
  const accountTab = by("h2h-account-tab"), matchTab = by("h2h-match-tab");
  const modeToggle = by("h2h-mode-toggle");
  const modes = {quickplay: by("h2h-mode-quickplay"), pro: by("h2h-mode-pro")};
  const viewToggle = by("h2h-view-toggle"), playTools = by("h2h-play-tools"), betaNotice = by("h2h-beta-notice");
  const params = new URL(location.href).searchParams;
  let handle, matchID, mode = params.get("mode") === "pro" ? "pro" : "quickplay", drafting = false, modeLocked = false;
  const presence = by("h2h-presence"), count = by("h2h-presence-count");
  let socket, reconnect, online, retryDelay = 1000, leaving = false;
  let pageVisit = 0, resumePlay = false;

  function renderPresence() {
    presence.hidden = playTools.hidden || online === undefined;
    const label = online === undefined ? "" : `${online} ${online === 1 ? "player" : "players"} online`;
    if (count.textContent !== label) count.textContent = label;
  }

  function stopPresence() {
    clearTimeout(reconnect);
    reconnect = undefined;
    const previous = socket;
    socket = undefined;
    previous?.close();
    retryDelay = 1000;
    online = undefined;
    renderPresence();
  }

  function startPresence() {
    if (socket || reconnect || leaving || !handle || match.hidden || mode !== "pro" || !globalThis.WebSocket) return;
    const url = new URL("/api/h2h/presence", location.href);
    url.searchParams.set("mode", "pro");
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const connection = socket = new WebSocket(url);
    connection.addEventListener("message", ({data}) => {
      if (socket !== connection) return;
      try {
        const message = JSON.parse(data);
        if (!Number.isSafeInteger(message?.online) || message.online < 1) return;
        online = message.online;
        retryDelay = 1000;
        renderPresence();
      } catch { /* Ignore malformed presence data. */ }
    });
    connection.addEventListener("close", () => {
      if (socket !== connection) return;
      socket = undefined;
      online = undefined;
      renderPresence();
      reconnect = setTimeout(() => { reconnect = undefined; startPresence(); }, retryDelay);
      retryDelay = Math.min(retryDelay * 2, 30000);
    });
  }
  const leaderboard = by("h2h-leaderboard-view"), leaderboardTab = by("h2h-leaderboard-tab");
  const standings = by("h2h-leaderboard-table"), rows = by("h2h-leaderboard-rows");
  const status = by("h2h-leaderboard-status"), previous = by("h2h-leaderboard-prev");
  const nextPage = by("h2h-leaderboard-next"), retry = by("h2h-leaderboard-retry");
  const quickTab = by("h2h-leaderboard-quickplay"), proTab = by("h2h-leaderboard-pro");
  const scoreHeading = by("h2h-leaderboard-score"), boardRules = by("h2h-leaderboard-rules");
  let page = 1, hasNext = false, generation = 0, failedPage, boardMode;

  async function request(path, method = "GET", body) {
    const res = await fetch(path, {
      method, cache: "no-store", signal: AbortSignal.timeout(15000),
      ...(body === undefined ? {} : {headers: {"Content-Type": "application/json"}, body: JSON.stringify(body)}),
    });
    if (res.status === 204) return null;
    const data = await res.json().catch(() => null);
    if (!res.ok) throw Object.assign(new Error("Online play request failed"), {status: res.status, code: data?.error});
    return data;
  }

  function syncControls() {
    const focusedDraft = drafting && !match.hidden;
    const active = document.activeElement;
    viewToggle.hidden = betaNotice.hidden = focusedDraft;
    modeToggle.hidden = playTools.hidden = match.hidden || !handle || focusedDraft;
    for (const [key, option] of Object.entries(modes)) {
      option.setAttribute("aria-pressed", String(key === mode));
      option.disabled = modeLocked;
    }
    renderPresence();
    if (focusedDraft && (viewToggle.contains(active) || playTools.contains(active))) {
      match.querySelector("h2")?.focus({preventScroll: true});
    }
  }
  function setMode(next) {
    if (next === mode) return;
    mode = next;
    stopPresence();
    startPresence();
  }
  const game = initH2HMatch(match, (path, method, body) => request(
    path === "/api/h2h/queue" ? `${path}?mode=pro` : path, method, body,
  ), {
    mode: () => mode,
    onFollowQueue() { matchID = undefined; },
    onState(state, locked) {
      if (["drafting", "waiting"].includes(state?.status) && Object.hasOwn(modes, state.mode)) setMode(state.mode);
      drafting = state?.status === "drafting";
      modeLocked = locked;
      syncControls();
    },
  });
  const identity = initH2HIdentity(account, request, {
    onSession(player) {
      const next = player?.handle;
      if (next !== handle) {
        game.stop();
        stopPresence();
        matchID = undefined;
        drafting = false;
        modeLocked = Boolean(next);
      }
      handle = next;
      if (leaving) return;
      globalThis.trophies?.setAccount(handle);
      matchTab.hidden = !handle;
      startPresence();
      if (handle) void game.start();
      else if (!match.hidden) switchView("account", true);
      syncControls();
    },
    onMatch(id) {
      if (leaving || !handle) return;
      switchView("match", true, id);
    },
  });

  async function loadStandings(target) {
    const token = ++generation;
    status.textContent = `Loading page ${target}…`;
    if ([previous, nextPage, retry].includes(document.activeElement)) status.focus();
    previous.disabled = nextPage.disabled = true;
    retry.hidden = true;
    try {
      const result = await request(`/api/h2h/leaderboard?mode=${boardMode}&page=${target}`);
      if (token !== generation) return;
      const items = result.entries.map(({rank, handle, score, wins, losses}) => {
        const row = document.createElement("tr");
        const place = document.createElement("th");
        place.scope = "row";
        place.textContent = rank;
        const player = document.createElement("td");
        const link = document.createElement("a");
        link.textContent = h2hDisplayName(handle);
        link.href = `/?player=${encodeURIComponent(handle)}`;
        player.append(link);
        const rating = document.createElement("td");
        rating.textContent = score;
        const record = document.createElement("td");
        record.textContent = `${wins}–${losses}`;
        row.append(place, player);
        if (boardMode === "pro") row.append(rating);
        row.append(record);
        return row;
      });
      page = result.page;
      hasNext = result.has_next;
      rows.replaceChildren(...items);
      standings.hidden = !items.length;
      status.textContent = items.length ? `Page ${page}` : `No players on page ${page}.`;
    } catch {
      if (token !== generation) return;
      status.textContent = `Could not load page ${target}.`;
      failedPage = target;
      retry.hidden = false;
    } finally {
      if (token === generation) {
        previous.disabled = page === 1;
        nextPage.disabled = !hasNext;
      }
    }
  }

  function switchMode(selected) {
    boardMode = selected;
    quickTab.setAttribute("aria-pressed", String(boardMode === "quickplay"));
    scoreHeading.hidden = boardMode !== "pro";
    standings.setAttribute("aria-label", boardMode === "quickplay" ? "Quick Play standings" : "Pro Arena standings");
    boardRules.textContent = boardMode === "quickplay" ? "Top 100 · Most wins, then fewest losses." : "Top 100 · Score first, then record.";
    proTab.setAttribute("aria-pressed", String(boardMode === "pro"));
    page = 1;
    hasNext = false;
    rows.replaceChildren();
    standings.hidden = true;
    void loadStandings(1);
  }

  function switchView(view, focus, id) {
    ++generation;
    account.hidden = view !== "account";
    match.hidden = view !== "match";
    leaderboard.hidden = view !== "leaderboard";
    matchTab.setAttribute("aria-pressed", String(!match.hidden));
    accountTab.setAttribute("aria-pressed", String(!account.hidden));
    leaderboardTab.setAttribute("aria-pressed", String(!leaderboard.hidden));
    syncControls();
    if (match.hidden) stopPresence();
    else startPresence();
    if (!match.hidden) {
      if (id) {
        matchID = id;
        void game.openMatch(id);
      } else void game.start();
    }
    if (!leaderboard.hidden) switchMode("pro");
    if (focus) {
      const target = view === "match" && viewToggle.hidden
        ? match.querySelector("h2")
        : {account: accountTab, match: matchTab, leaderboard: leaderboardTab}[view];
      target?.focus();
    }
  }

  async function start() {
    switchView("account", false);
    const initialView = generation;
    await identity.start();
    if (leaving || generation !== initialView) return;
    if (profile) await identity.showProfile(profile);
    else if (handle && identity.canOpenPlay()) switchView("match", false);
  }

  addEventListener("pagehide", () => {
    if (!leaving) resumePlay = !match.hidden;
    leaving = true;
    ++pageVisit;
    stopPresence();
    game.stop();
    identity.stop();
    globalThis.trophies?.setAccount(undefined);
    matchTab.hidden = true;
    drafting = false;
    // The leaderboard is public; leave its mode and page intact.
    if (leaderboard.hidden) switchView("account", false);
    else syncControls();
  });
  addEventListener("pageshow", async ({persisted}) => {
    if (!persisted || !leaving) return;
    const current = ++pageVisit, initialView = generation;
    await identity.start({forgetSession: true});
    if (current !== pageVisit) return;
    leaving = false;
    if (!identity.canOpenPlay()) {
      handle = matchID = undefined;
      syncControls();
      if (profile && !account.hidden && generation === initialView) await identity.showProfile(profile);
      return;
    }
    globalThis.trophies?.setAccount(handle);
    matchTab.hidden = !handle;
    startPresence();
    if (resumePlay && generation === initialView) switchView("match", false, matchID);
    else {
      void game.start();
      if (profile && !account.hidden && generation === initialView) await identity.showProfile(profile);
    }
  });
  accountTab.addEventListener("click", () => switchView("account", true));
  matchTab.addEventListener("click", () => { if (handle) switchView("match", true); });
  leaderboardTab.addEventListener("click", () => { if (leaderboard.hidden) switchView("leaderboard", true); });
  quickTab.addEventListener("click", () => { if (boardMode !== "quickplay") switchMode("quickplay"); });
  proTab.addEventListener("click", () => { if (boardMode !== "pro") switchMode("pro"); });
  previous.addEventListener("click", () => void loadStandings(page - 1));
  nextPage.addEventListener("click", () => void loadStandings(page + 1));
  retry.addEventListener("click", () => void loadStandings(failedPage));

  for (const [key, option] of Object.entries(modes)) {
    option.addEventListener("click", () => {
      if (!handle || option.disabled) return;
      if (key !== mode) {
        game.stop();
        matchID = undefined;
        modeLocked = true;
        setMode(key);
      }
      switchView("match", false);
    });
  }
  const playerParam = params.get("player");
  const profile = /^[a-z0-9-]{1,64}$/.test(playerParam ?? "") ? playerParam : null;
  void start();
})();
