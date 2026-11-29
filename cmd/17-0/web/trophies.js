"use strict";

const trophyKey = "17-0:trophy-room:v1";
const trophyWeek = 7 * 24 * 60 * 60 * 1000;
const trophyRevealGrace = 60 * 60 * 1000;
const trophyLockPrefix = "17-0:trophy-reveal:";
const trophyOwnerPattern = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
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
      const owner = typeof item.revealOwner === "string" && trophyOwnerPattern.test(item.revealOwner) ? item.revealOwner : "";
      if (Number.isSafeInteger(item.revealAfter) && item.revealAfter <= item.until && (owner || item.revealAfter > now)) {
        earned[id].revealAfter = item.revealAfter;
        if (owner) earned[id].revealOwner = owner;
      }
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

const trophyBackupLimit = 16_384;
const trophyBackupIDs = new Set("perfect sixteen injured homecoming winless elite hospital first pro streak road clean".split(" "));

function restoreTrophyBackup(text, current, now, origin) {
  if (typeof text !== "string" || text.length > trophyBackupLimit) return null;
  let parsed;
  try { parsed = JSON.parse(text); } catch { return null; }
  if (parsed?.version !== 1 || !parsed.earned || typeof parsed.earned !== "object" || Array.isArray(parsed.earned)) return null;
  const source = Object.fromEntries(Object.entries(parsed.earned).filter(([id]) => trophyBackupIDs.has(id))
    .map(([id, item]) => [id, {until: item?.until, url: item?.url}]));
  const imported = trophyState({earned: source, theme: parsed.theme}, now, origin);
  const earned = Object.assign(Object.create(null), current.earned);
  for (const [id, entry] of Object.entries(imported.earned)) {
    const existing = earned[id];
    if (!existing || entry.until > existing.until) earned[id] = {...existing, ...entry, url: entry.url || existing?.url || ""};
    else if (!existing.url && entry.url) earned[id] = {...existing, url: entry.url};
  }
  return {earned, theme: Object.keys(imported.earned).length ? imported.theme : current.theme};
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
  const concealed = new Map();
  let storageBlocked = false;
  const catalog = new Map();
  let catalogReady = false;
  const locks = globalThis.navigator?.locks;
  const watched = new Set();
  let revealOwner, releaseOwner, requestedOwner;

  function holdRevealLock() {
    if (!locks || requestedOwner) return;
    const owner = globalThis.crypto?.randomUUID?.();
    if (!owner) return;
    requestedOwner = owner;
    void locks.request(trophyLockPrefix + owner, () => {
      if (requestedOwner !== owner) return;
      return new Promise((resolve) => {
        revealOwner = owner;
        releaseOwner = resolve;
      });
    }).catch(() => {});
  }
  function watchOrphanedReveals(state) {
    for (const {revealOwner: owner} of Object.values(state.earned)) {
      if (!owner || owner === revealOwner || watched.has(owner)) continue;
      watched.add(owner);
      // A queued request is granted only once the original page releases the lock or dies.
      const clear = (hasLock) => {
        if (storageBlocked) return;
        const latest = read();
        let changed = false;
        for (const entry of Object.values(latest.earned)) {
          if (entry.revealOwner !== owner) continue;
          delete entry.revealOwner;
          if (hasLock || entry.revealAfter <= Date.now()) delete entry.revealAfter;
          changed = true;
        }
        if (changed) { save(latest); refresh(latest); }
      };
      if (locks) void locks.request(trophyLockPrefix + owner, () => clear(true)).catch(() => clear(false)).finally(() => watched.delete(owner));
      else void Promise.resolve().then(() => clear(false)).finally(() => watched.delete(owner));
    }
  }

  function read() {
    if (!storageBlocked) {
      let stored;
      try { stored = localStorage.getItem(trophyKey); }
      catch { storageBlocked = true; }
      if (!storageBlocked) {
        try { return memory = trophyState(JSON.parse(stored), Date.now(), origin); }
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
  function visible(state) {
    const earned = Object.create(null);
    for (const [id, entry] of Object.entries(state.earned)) {
      if (!concealed.has(id) && !entry.revealAfter) earned[id] = entry;
    }
    const hiddenTheme = trophyThemes.some(({id, award}) => id === state.theme && award && !earned[award]);
    return {earned, theme: hiddenTheme ? "light" : state.theme};
  }
  function releaseConcealment() {
    if (!concealed.size) return;
    const state = read();
    let changed = false;
    for (const [id, deadline] of concealed) {
      if (state.earned[id]?.revealAfter === deadline) {
        delete state.earned[id].revealAfter;
        delete state.earned[id].revealOwner;
        changed = true;
      }
    }
    concealed.clear();
    if (changed) save(state);
  }
  function renderStorageWarning() {
    const message = "Trophy Room progress is not saved in this browser. Export a backup before leaving.";
    for (const id of ["results-storage-warning", "unlock-storage-warning", "trophy-storage-warning"]) {
      const notice = by(id);
      notice.hidden = !storageBlocked;
      notice.textContent = storageBlocked ? message : "";
    }
  }
  function refresh(state = read()) {
    watchOrphanedReveals(state);
    renderStorageWarning();
    const {theme} = visible(state);
    document.documentElement.dataset.theme = theme;
    by("game-wordmark").textContent = theme === "reverse" ? "0–17" : "17–0";
    clearTimeout(expiryTimer);
    const next = Math.min(...Object.values(state.earned).map(({until, revealAfter, revealOwner: owner}) => owner ? until : revealAfter ?? until));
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
    const url = visible(read()).earned[id]?.url;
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
    by("trophy-export").disabled = !Object.keys(state.earned).length;
    state = visible(state);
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

  const backupInput = by("trophy-import-file");
  const backupStatus = by("trophy-backup-status");
  by("trophy-export").addEventListener("click", () => {
    // Export the full save, even when a new award is hidden to avoid a spoiler.
    const {earned, theme} = read();
    if (!Object.keys(earned).length) return;
    const awards = Object.fromEntries(Object.entries(earned).map(([id, {until, url}]) => [id, {until, url}]));
    const blob = new Blob([JSON.stringify({version: 1, earned: awards, theme})], {type: "application/json"});
    const url = URL.createObjectURL(blob);
    const link = make("a", "");
    link.href = url;
    link.download = "17-0-trophy-room.json";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 30_000);
    backupStatus.textContent = "Backup download started.";
  });
  by("trophy-import").addEventListener("click", () => backupInput.click());
  backupInput.addEventListener("change", async () => {
    const file = backupInput.files?.[0];
    backupInput.value = "";
    if (!file) return;
    try {
      if (file.size > trophyBackupLimit) throw new Error("Oversized file");
      const text = await file.text();
      const now = Date.now();
      const imported = restoreTrophyBackup(text, trophyState(null, now, origin), now, origin);
      if (!imported) throw new Error("Invalid backup");
      if (!Object.keys(imported.earned).length) {
        backupStatus.textContent = "This backup has no unexpired unlocks.";
        return;
      }
      const state = restoreTrophyBackup(text, read(), now, origin);
      save(state);
      refresh(state);
      backupStatus.textContent = storageBlocked ? "Backup opened for this visit only." : "Backup restored. Original expiry dates are unchanged.";
    } catch {
      backupStatus.textContent = "Couldn’t open this Trophy Room backup.";
    }
  });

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
  addEventListener("pageshow", () => { holdRevealLock(); refresh(); });
  addEventListener("pagehide", () => {
    releaseConcealment();
    releaseOwner?.();
    revealOwner = releaseOwner = requestedOwner = undefined;
  });
  holdRevealLock();
  refresh();
  return {
    collect(awards, hideUntilResultsClose = false) {
      if (!awards?.length) return;
      for (const award of awards) if (!catalog.has(award.id)) catalog.set(award.id, award);
      const state = read();
      const fresh = recordTrophies(state, awards, Date.now(), origin);
      pending.push(...fresh);
      if (hideUntilResultsClose) {
        unlockDeferred = true;
        // Keep sibling tabs from exposing this result. Page exit or dismissal
        // clears the marker; the deadline also covers a killed browser process.
        const deadline = Date.now() + trophyRevealGrace;
        for (const {id} of fresh) {
          state.earned[id].revealAfter = deadline;
          if (revealOwner) state.earned[id].revealOwner = revealOwner;
          concealed.set(id, deadline);
        }
      }
      save(state);
      refresh(state);
    },
    deferUnlock() { unlockDeferred = true; },
    showUnlock() {
      unlockDeferred = false;
      if (concealed.size) {
        releaseConcealment();
        refresh();
      }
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
