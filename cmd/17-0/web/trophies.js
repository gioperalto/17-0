"use strict";

const trophyKey = "17-0:trophy-room:v1";
const trophyWeek = 7 * 24 * 60 * 60 * 1000;
const trophyThemes = [
  {id: "light", name: "Classic", line: "The original green and white field."},
  {id: "dynasty", name: "Gold Standard", line: "Midnight and champagne under the stadium lights.", award: "perfect"},
  {id: "reverse", name: "Wrong End Zone", line: "Wine, charcoal and a 0–17 wordmark.", award: "winless"},
  {id: "emerald", name: "Emerald Club", line: "Deep pine, fresh mint and diamond hash marks.", award: "elite"},
  {id: "triage", name: "Blue Tent", line: "Ice blue, navy and a sideline pulse trace.", award: "hospital"},
];

function trophyURL(value, origin, id) {
  if (typeof value !== "string" || value.length > 512 || !validTrophyID(id)) return "";
  try {
    const url = new URL(value);
    const path = `/achievements/${id}`;
    if (url.origin === origin && url.pathname === path && /^\?proof=[A-Za-z0-9_-]{43}$/.test(url.search) &&
        value === origin + path + url.search) return value;
  } catch { /* Ignore missing or malformed share URLs. */ }
  return "";
}

function validTrophyID(id) {
  return typeof id === "string" && /^[a-z]{1,32}$/.test(id) && !Object.hasOwn(Object.prototype, id);
}

function trophyState(raw, now, origin) {
  const earned = Object.create(null);
  for (const [id, item] of Object.entries(raw?.earned ?? {}).slice(0, 32)) {
    if (validTrophyID(id) && Number.isSafeInteger(item?.until) && item.until > now && item.until <= now + trophyWeek) {
      earned[id] = {until: item.until, url: trophyURL(item.url, origin, id)};
    }
  }
  const theme = trophyThemes.find((choice) => choice.id === raw?.theme && (!choice.award || earned[choice.award]));
  return {earned, theme: theme?.id ?? "light"};
}

function recordTrophies(state, awards, now, origin) {
  const fresh = [];
  for (const award of awards) {
    if (!validTrophyID(award?.id) || typeof award.name !== "string") continue;
    const url = trophyURL(award.url, origin, award.id);
    if (state.earned[award.id]) {
      if (url) state.earned[award.id].url = url;
    } else {
      state.earned[award.id] = {until: now + trophyWeek, url};
      fresh.push(award);
    }
  }
  return fresh;
}

function initTrophies() {
  const by = (id) => document.getElementById(id);
  const room = by("trophy-room"), unlock = by("unlock-dialog"), open = by("trophy-open");
  const origin = document.querySelector('meta[name="achievement-share-origin"]')?.content;
  const make = (tag, className, text = "") => {
    const node = document.createElement(tag);
    node.className = className;
    node.textContent = text;
    return node;
  };
  let memory, expiryTimer, tab = "achievements", pending = [], afterRoom, returnFocus, request;
  let unlockDeferred = false;
  let storageBlocked = false;
  const catalog = new Map();
  let catalogReady = false;

  function read() {
    if (!storageBlocked) {
      let stored;
      try { stored = localStorage.getItem(trophyKey); }
      catch { storageBlocked = true; }
      if (!storageBlocked) {
        try { return trophyState(JSON.parse(stored), Date.now(), origin); }
        catch { return trophyState(null, Date.now(), origin); }
      }
    }
    return trophyState(memory, Date.now(), origin);
  }
  function save(state) {
    memory = state;
    if (!storageBlocked) {
      try { localStorage.setItem(trophyKey, JSON.stringify(state)); } catch { storageBlocked = true; }
    }
  }
  function refresh(state = read()) {
    document.documentElement.dataset.theme = state.theme;
    by("game-wordmark").textContent = state.theme === "reverse" ? "0–17" : "17–0";
    clearTimeout(expiryTimer);
    const next = Math.min(...Object.values(state.earned).map(({until}) => until));
    if (Number.isFinite(next)) expiryTimer = setTimeout(() => { save(read()); refresh(); }, Math.max(1, next - Date.now()));
    if (room.open) renderRoom(state);
  }
  function loadCatalog() {
    if (request || catalogReady) return;
    request = fetch("/api/achievements", {signal: AbortSignal.timeout(5000)}).then(async (response) => {
      if (!response.ok) throw new Error("Catalog unavailable");
      const awards = await response.json();
      for (const award of awards) catalog.set(award.id, award);
      catalogReady = true;
    }).catch(() => {}).finally(() => {
      request = null;
      if (room.open) renderRoom(read());
    });
  }
  function showRoom(nextTab = "achievements") {
    if (room.open) return;
    tab = nextTab;
    clearShare();
    loadCatalog();
    renderRoom(read());
    room.showModal();
    room.scrollTop = 0;
  }
  function clearShare() {
    by("trophy-share-status").textContent = "";
    by("trophy-manual").hidden = true;
    by("trophy-url").value = "";
  }
  async function copyAward(id) {
    const url = read().earned[id]?.url;
    if (!url) return;
    clearShare();
    const stillOpen = () => room.open && tab === "achievements" && read().earned[id]?.url === url;
    try {
      await navigator.clipboard.writeText(url);
      if (stillOpen()) by("trophy-share-status").textContent = "Achievement link copied.";
    } catch {
      if (!stillOpen()) return;
      const input = by("trophy-url");
      by("trophy-manual").hidden = false;
      input.value = url;
      input.focus();
      input.select();
      by("trophy-share-status").textContent = "Copy the selected achievement link.";
    }
  }
  function awardRow(award, entry) {
    const row = make("li", `trophy-item ${entry ? "is-earned" : "is-locked"}`);
    const mark = make("span", "trophy-mark", award.mark);
    mark.setAttribute("aria-hidden", "true");
    const copy = make("div", "trophy-copy");
    const theme = trophyThemes.find((choice) => choice.award === award.id);
    copy.append(make("strong", "", award.name), make("p", "", award.criteria),
      make("small", "", `${entry ? "Earned" : "Locked"}${theme ? ` · ${theme.name} theme` : ""}`));
    row.append(mark, copy);
    if (entry?.url) {
      const share = make("button", "button secondary trophy-share", "Share");
      share.type = "button";
      share.id = `share-achievement-${award.id}`;
      share.setAttribute("aria-label", `Copy share link for ${award.name}`);
      share.addEventListener("click", () => void copyAward(award.id));
      row.append(share);
    }
    return row;
  }
  function renderRoom(state) {
    const focusedID = room.contains(document.activeElement) ? document.activeElement.id : "";
    const themesShown = tab === "themes";
    by("trophy-tab").setAttribute("aria-pressed", String(!themesShown));
    by("theme-tab").setAttribute("aria-pressed", String(themesShown));
    by("trophy-list").hidden = themesShown;
    by("theme-list").hidden = !themesShown;
    const known = [...catalog.values()];
    const count = known.filter(({id}) => state.earned[id]).length;
    by("trophy-progress").textContent = themesShown ? "Equip a theme to change the look of the game." :
      catalogReady ? `${count} of ${known.length} earned` : request ? "Loading achievements…" : "Couldn’t load all achievements. Reopen the Trophy Room to retry.";
    if (themesShown) {
      by("theme-list").replaceChildren(...trophyThemes.map((theme) => {
        const locked = Boolean(theme.award && !state.earned[theme.award]);
        const equipped = state.theme === theme.id;
        const tile = make("button", "theme-choice");
        tile.type = "button";
        tile.id = `equip-${theme.id}`;
        tile.dataset.preview = theme.id;
        tile.disabled = locked;
        tile.setAttribute("aria-pressed", String(equipped));
        const swatches = make("span", "theme-swatches");
        swatches.setAttribute("aria-hidden", "true");
        swatches.append(make("i", ""), make("i", ""), make("i", ""));
        const copy = make("span", "theme-copy");
        copy.append(make("strong", "", theme.name), make("span", "", theme.line),
          make("small", "", equipped ? "Equipped" : locked ? `Locked${catalog.has(theme.award) ? ` · ${catalog.get(theme.award).name}` : ""}` : "Equip"));
        tile.append(swatches, copy);
        tile.addEventListener("click", () => {
          const next = read();
          if (theme.award && !next.earned[theme.award]) return refresh(next);
          next.theme = theme.id;
          save(next);
          refresh(next);
        });
        return tile;
      }));
    } else {
      by("trophy-list").replaceChildren(...known.map((award) => awardRow(award, state.earned[award.id])));
    }
    if (focusedID && document.activeElement === document.body) {
      const replacement = by(focusedID);
      (replacement && !replacement.disabled ? replacement : by(themesShown ? "theme-tab" : "trophy-tab")).focus();
    }
  }
  function dismissRoom() {
    room.close();
    open.focus();
    clearShare();
    const callback = afterRoom;
    afterRoom = null;
    callback?.();
    showUnlock();
  }
  function showUnlock() {
    if (unlockDeferred || !pending.length || room.open || unlock.open || by("results-dialog").open) return;
    returnFocus = document.activeElement;
    const awards = pending;
    pending = [];
    by("unlock-list").replaceChildren(...awards.map((award) => {
      const row = make("li", "trophy-item is-earned");
      const mark = make("span", "trophy-mark", award.mark);
      mark.setAttribute("aria-hidden", "true");
      const copy = make("div", "trophy-copy");
      copy.append(make("strong", "", award.name), make("p", "", award.criteria));
      const theme = trophyThemes.find((choice) => choice.award === award.id);
      if (theme) copy.append(make("small", "", `Theme unlocked: ${theme.name}`));
      row.append(mark, copy);
      return row;
    }));
    unlock.showModal();
    unlock.scrollTop = 0;
  }
  function dismissUnlock() {
    unlock.close();
    if (returnFocus?.isConnected && returnFocus !== document.body) returnFocus.focus(); else open.focus();
  }

  open.hidden = false;
  open.addEventListener("click", () => showRoom());
  by("trophy-close").addEventListener("click", dismissRoom);
  room.addEventListener("cancel", (event) => { event.preventDefault(); dismissRoom(); });
  for (const [id, name] of [["trophy-tab", "achievements"], ["theme-tab", "themes"]]) {
    by(id).addEventListener("click", () => { tab = name; clearShare(); renderRoom(read()); });
  }
  by("unlock-continue").addEventListener("click", dismissUnlock);
  by("unlock-room").addEventListener("click", () => { dismissUnlock(); showRoom(); });
  unlock.addEventListener("cancel", (event) => { event.preventDefault(); dismissUnlock(); });
  addEventListener("storage", (event) => { if (event.key === trophyKey || event.key === null) refresh(); });
  addEventListener("pageshow", () => refresh());
  refresh();
  return {
    collect(awards) {
      if (!awards?.length) return;
      for (const award of awards) if (!catalog.has(award.id)) catalog.set(award.id, award);
      const state = read();
      pending.push(...recordTrophies(state, awards, Date.now(), origin));
      save(state);
      refresh(state);
    },
    deferUnlock() { unlockDeferred = true; },
    showUnlock() {
      unlockDeferred = false;
      showUnlock();
    },
    whenRoomCloses(callback) {
      if (!room.open) return false;
      afterRoom = callback;
      return true;
    },
  };
}

if (typeof document !== "undefined") globalThis.trophies = initTrophies();
