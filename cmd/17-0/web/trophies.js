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
const onlineBadges = [
  ["h2h-pro", "Called Up", "Earn promotion to Pro League in Pro Arena.", "↑"],
  ["h2h-elite", "Gold Jacket", "Earn promotion to Elite League in Pro Arena.", "★"],
  ["h2h-ten", "Ten Straight", "Win 10 Pro Arena matches in a row.", "10"],
  ["h2h-five", "Rebuild Year", "Lose 5 Pro Arena matches in a row.", "5"],
  ["h2h-upset", "Any Given Sunday", "Win a Pro Arena match against an opponent at least one league above you.", "1↑"],
  ["h2h-giant", "Giant Slayer", "Win a Pro Arena match against an opponent at least two leagues above you.", "2↑"],
  ["h2h-first", "King of the Hill", "Reach #1 on the Pro Arena leaderboard after playing at least one Pro Arena match.", "#1"],
  ["h2h-top-ten", "Playoff Picture", "Reach the top 10 on the Pro Arena leaderboard after playing at least one Pro Arena match.", "10"],
  ["quickplay-first", "Quick Play Royalty", "Reach #1 on the Quick Play leaderboard after completing a match.", "QP"],
];
const onlineBadgeNames = new Map(onlineBadges.map(([id, name]) => [id, name]));
// Remember only the selection for this tab, never trophies or backup data.
const accountThemeKey = "17-0:account-theme:v1";
const accountThemes = [
  {id: "legendary", name: "The Gold Throne", line: "Royal purple and gilded end zones. Earn King of the Hill in Pro Arena.", accountAward: "h2h-first"},
  {id: "mascot-mayhem", name: "Mascot Mayhem", line: "Bubblegum turf and confetti in the end zones. Earn Quick Play Royalty.", accountAward: "quickplay-first"},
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

function trophyAccountImport(state, now) {
  const earned = Object.create(null);
  for (const [id, item] of Object.entries(state.earned)) {
    if (trophyBackupIDs.has(id) && Number.isSafeInteger(item?.until) && item.until > now && item.until <= now + trophyWeek) {
      earned[id] = {until: item.until};
    }
  }
  return {version: 1, earned};
}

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
  let accountShelfDeferred = false;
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
      if (!notice) continue; // Solo results are not mounted on Head to Head.
      notice.hidden = !storageBlocked;
      notice.textContent = storageBlocked ? message : "";
    }
  }
  function canEquipAccountTheme(theme) {
    return Boolean(theme && accountHandle && onlineEarned?.has(theme.accountAward));
  }
  function savedAccountTheme(handle) {
    try {
      const choice = JSON.parse(sessionStorage.getItem(accountThemeKey));
      return choice?.handle === handle ? (accountThemes.find(({id}) => id === choice.id) ?? null) : null;
    } catch { return undefined; }
  }
  function selectAccountTheme(theme) {
    accountTheme = theme;
    try {
      if (theme) sessionStorage.setItem(accountThemeKey, JSON.stringify({handle: accountHandle, id: theme.id}));
      else sessionStorage.removeItem(accountThemeKey);
    } catch { /* The selection still works in this document. */ }
  }
  function equippedTheme(state) {
    return canEquipAccountTheme(accountTheme) ? accountTheme.id : state.theme;
  }
  function refresh(state = read()) {
    watchOrphanedReveals(state);
    renderStorageWarning();
    const theme = equippedTheme(visible(state));
    document.documentElement.dataset.theme = theme;
    const wordmark = by("game-wordmark");
    wordmark.textContent = theme === "reverse" ? "0–17" : "17–0";
    wordmark.setAttribute("aria-label", `${wordmark.textContent} home`);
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
    void loadAccountTrophies();
    void loadProfile();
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
    renderAccountTrophies(state);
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
      by("theme-list").replaceChildren(...[...trophyThemes, ...accountThemes].map((theme) => {
        const checking = theme.accountAward && accountRead;
        const locked = theme.accountAward ? Boolean(checking) || !canEquipAccountTheme(theme) : Boolean(theme.award && !state.earned[theme.award]);
        const equipped = equippedTheme(state) === theme.id;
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
        const unlock = theme.accountAward ? onlineBadgeNames.get(theme.accountAward) : catalog.get(theme.award)?.name;
        copy.append(make("strong", "", theme.name), make("span", "", theme.line),
          make("small", "", equipped ? "Equipped" : checking ? "Checking online trophy…" : locked ? `Locked${unlock ? ` · ${unlock}` : ""}` : "Equip"));
        tile.append(swatches, copy);
        tile.addEventListener("click", () => {
          const next = read();
          if (theme.accountAward) {
            if (!room.open || accountRead || !canEquipAccountTheme(theme)) return;
            selectAccountTheme(theme);
            return refresh(next);
          }
          if (theme.award && !visible(next).earned[theme.award]) return refresh(next);
          selectAccountTheme(null);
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
    if (!accountTheme || !accountRead || onlineEarned) clearAccountTrophies();
    clearProfile();
    open.focus();
    clearShare();
    const callback = afterRoom;
    afterRoom = null;
    callback?.();
    showUnlock();
  }
  function showUnlock() {
    if (unlockDeferred || !pending.length || room.open || unlock.open || by("results-dialog")?.open) return;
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
  const accountSave = by("trophy-save-account"), accountStatus = by("trophy-account-status");
  let accountHandle = null, accountRequest, accountRead;
  let accountEntries = null;
  let onlineEarned = null, onlineError = false, accountTheme = null;
  const accountList = by("trophy-account-list"), accountSummary = by("trophy-account-summary");
  const profile = by("player-profile"), profileStats = by("profile-stats");
  const profileStatus = by("profile-status"), profileShare = by("profile-share");
  const profileShareStatus = by("profile-share-status"), profileFallback = by("profile-share-fallback"), profileInput = by("profile-share-url");

  let profileRead, shareAttempt = 0;

  function clearProfile() {
    profileRead?.abort();
    profileRead = null;
    profileStats.hidden = profileStatus.hidden = profileShareStatus.hidden = profileFallback.hidden = true;
    profileStatus.textContent = profileShareStatus.textContent = profileInput.value = "";
    by("profile-pro-standing").hidden = by("profile-rank-row").hidden = true;
    for (const prefix of ["profile-", "profile-pro-"]) {
      for (const key of ["league", "score", "record", "rank"]) by(prefix + key).textContent = "";
    }
    shareAttempt++;
  }

  async function loadProfile() {
    clearProfile();
    const handle = accountHandle;
    if (!room.open || !handle) return;
    const controller = new AbortController();
    profileRead = controller;
    profileStatus.textContent = "Loading ranked standings…";
    profileStatus.hidden = false;
    try {
      const response = await fetch(`/api/h2h/profiles/${encodeURIComponent(handle)}`, {
        cache: "no-store", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]),
      });
      if (!response.ok) throw new Error("Profile unavailable");
      const player = await response.json();
      if (profileRead !== controller || !room.open) return;
      if (player?.handle !== handle || typeof player.league !== "string" || !player.league ||
          ![player.score, player.wins, player.losses].every(n => Number.isSafeInteger(n) && n >= 0)) throw new Error("Invalid standings");
      by("profile-league").textContent = player.league;
      by("profile-score").textContent = String(player.score);
      by("profile-record").textContent = `${player.wins}–${player.losses}`;
      if (Number.isSafeInteger(player.rank) && player.rank > 0) {
        by("profile-rank").textContent = `#${player.rank}`;
        by("profile-rank-row").hidden = false;
      }
      const pro = player.pro;
      if (pro && typeof pro.league === "string" && pro.league && Number.isSafeInteger(pro.rank) && pro.rank > 0 &&
          [pro.score, pro.wins, pro.losses].every(n => Number.isSafeInteger(n) && n >= 0)) {
        by("profile-pro-league").textContent = pro.league;
        by("profile-pro-score").textContent = String(pro.score);
        by("profile-pro-record").textContent = `${pro.wins}–${pro.losses}`;
        by("profile-pro-rank").textContent = `#${pro.rank}`;
        by("profile-pro-standing").hidden = false;
      }
      profileStatus.hidden = true;
      profileStats.hidden = false;
    } catch {
      if (profileRead === controller && room.open) profileStatus.textContent = "Couldn’t load ranked standings. Reopen your profile to retry.";
    }
  }

  profileShare.addEventListener("click", async () => {
    if (!accountHandle || !room.open) return;
    const attempt = ++shareAttempt;
    const url = new URL("/", origin || location.origin);
    url.searchParams.set("player", accountHandle);
    profileFallback.hidden = profileShareStatus.hidden = true;
    try {
      await navigator.clipboard.writeText(url.href);
      if (attempt !== shareAttempt || !room.open) return;
      profileShareStatus.textContent = "Profile link copied.";
    } catch {
      if (attempt !== shareAttempt || !room.open) return;
      profileFallback.hidden = false;
      profileInput.value = url.href;
      profileInput.focus();
      profileInput.select();
      profileShareStatus.textContent = "Copy the selected profile link.";
    }
    profileShareStatus.hidden = false;
  });

  const rankedShelf = by("ranked-badge-shelf"), rankedList = by("ranked-badge-list"), rankedProgress = by("ranked-badge-progress");
  by("ranked-badge-rules").textContent = "Quick Play and Pro Arena have separate leaderboards. Once earned, online trophies stay with your account.";

  function renderOnlineBadges() {
    rankedShelf.hidden = !accountHandle || tab === "themes";
    if (!accountHandle) {
      rankedList.replaceChildren();
      rankedProgress.textContent = "";
      return;
    }
    rankedProgress.textContent = onlineEarned ? `${onlineEarned.size} of ${onlineBadges.length} online trophies earned` :
      onlineError ? "Couldn’t load online trophies. Reopen My profile to retry." : "Loading online trophies…";
    rankedList.replaceChildren(...onlineBadges.map(([id, name, criteria, mark]) => {
      const earned = onlineEarned?.has(id);
      const row = make("li", `trophy-item${onlineEarned ? earned ? " is-earned" : " is-locked" : ""}`);
      row.dataset.badge = id;
      const emblem = make("span", "trophy-mark", mark);
      emblem.setAttribute("aria-hidden", "true");
      const copy = make("div", "trophy-copy");
      copy.append(make("strong", "", name), make("p", "", criteria),
        make("small", "", onlineEarned ? earned ? "Earned" : "Locked" : "Not checked"));
      row.append(emblem, copy);
      return row;
    }));
  }

  function clearAccountTrophies() {
    accountRead?.abort();
    accountRead = null;
    accountEntries = null;
    accountList.replaceChildren();
    accountSummary.textContent = "";
  }

  function renderAccountTrophies(state) {
    renderOnlineBadges();
    const section = by("trophy-account");
    section.hidden = !accountHandle || tab === "themes";
    // The account write can commit before the draft response arrives and
    // before the browser knows which award IDs need concealment.
    if (accountHandle && accountShelfDeferred) {
      accountList.replaceChildren();
      accountSummary.textContent = "Account trophies will show after you close your results or start a new draft.";
      return;
    }
    if (!accountHandle || !accountEntries || !catalogReady) return;
    const rows = accountEntries.flatMap(({id, source}) => {
      const award = catalog.get(id);
      if (!award || concealed.has(id) || state.earned[id]?.revealAfter) return [];
      const row = make("li", "trophy-item is-earned");
      const copy = make("div", "trophy-copy");
      copy.append(make("strong", "", award.name), make("small", "", source === "legacy" ? "Legacy · Imported from a browser" : "Earned in game"));
      row.append(copy);
      if (award.mark) row.prepend(make("span", "trophy-mark", award.mark));
      return [row];
    });
    accountList.replaceChildren(...rows);
    accountSummary.textContent = rows.length ? `Saved permanently to @${accountHandle}.` : "No account trophies to show yet.";
  }

  async function loadAccountTrophies() {
    clearAccountTrophies();
    if (!accountHandle || (!room.open && !accountTheme)) return renderOnlineBadges();
    onlineError = false;
    const controller = new AbortController();
    const handle = accountHandle;
    accountRead = controller;
    if (room.open) {
      accountSummary.textContent = "Loading account trophies…";
      renderRoom(read());
    }
    try {
      const res = await fetch(`/api/identity/trophies?handle=${encodeURIComponent(handle)}`, {
        cache: "no-store", credentials: "same-origin", signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]),
      });
      if (!res.ok) throw new Error("Account trophies unavailable");
      const body = await res.json();
      if (accountRead !== controller) return;
      if (room.open) accountEntries = body.filter((row) => trophyBackupIDs.has(row?.id) && ["legacy", "server"].includes(row?.source));
      onlineEarned = new Set(body.filter(row => row?.source === "server" && onlineBadgeNames.has(row.id)).map(row => row.id));
      accountRead = null;
      if (accountTheme && !canEquipAccountTheme(accountTheme)) selectAccountTheme(null);
      refresh();
    } catch {
      if (accountRead === controller) {
        accountRead = null;
        onlineEarned = null;
        onlineError = true;
        accountTheme = null;
        accountSummary.textContent = "Couldn’t load account trophies. Check your sign-in and reopen the Trophy Room.";
        refresh();
      }
    }
  }
  accountSave.addEventListener("click", async () => {
    if (!accountHandle || accountRequest) return;
    const payload = trophyAccountImport(visible(read()), Date.now());
    if (!Object.keys(payload.earned).length) {
      accountStatus.textContent = "There are no unexpired browser trophies to save.";
      return;
    }
    const controller = new AbortController();
    accountRequest = controller;
    accountSave.disabled = true;
    const handle = accountHandle;
    try {
      const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]);
      const response = await fetch("/api/identity/trophies/import", {
        method: "POST", headers: {"Content-Type": "application/json"},
        body: JSON.stringify({...payload, handle, publish: true}), signal,
      });
      if (!response.ok) throw new Error("Account import failed");
      if (accountRequest === controller) {
        accountStatus.textContent = `Browser badges saved to ${globalThis.h2hDisplayName?.(handle) ?? handle}’s public profile.`;
        void loadAccountTrophies();
      }
    } catch {
      if (accountRequest === controller) accountStatus.textContent = "Couldn’t save trophies. Check your account and try again.";
    } finally {
      if (accountRequest === controller) {
        accountRequest = null;
        accountSave.disabled = false;
      }
    }
  });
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
    setAccount(handle) {
      const next = typeof handle === "string" && /^[a-z0-9-]{1,64}$/.test(handle) ? handle : null;
      const savedTheme = next ? savedAccountTheme(next) : null;
      if (next === accountHandle) {
        // An older page restored from history may have a different selection.
        if (next && savedTheme !== undefined && savedTheme !== accountTheme) {
          accountTheme = savedTheme;
          if (accountTheme && !canEquipAccountTheme(accountTheme)) void loadAccountTrophies();
          refresh();
        }
        return;
      }
      accountRequest?.abort();
      accountRequest = null;
      accountHandle = next;
      const title = next ? "My profile" : "Trophy Room";
      open.textContent = by("trophy-title").textContent = title;
      by("trophy-kicker").textContent = next ? "Player card" : "The locker room";
      by("trophy-close").setAttribute("aria-label", `Close ${title}`);
      profile.hidden = !next;
      by("profile-handle").textContent = next ? (globalThis.h2hDisplayName?.(next) ?? next) : "";
      void loadProfile();

      onlineEarned = null;
      onlineError = false;
      accountTheme = savedTheme ?? null;
      by("trophy-account").hidden = !next || tab === "themes";
      void loadAccountTrophies();
      refresh();
      accountSave.disabled = false;
      accountStatus.textContent = next ? `Save your unexpired browser badges so others can see them on ${globalThis.h2hDisplayName?.(next) ?? next}’s profile.` : "";
    },
    collect(awards, hideUntilResultsClose = false) {
      if (!awards?.length) return;
      for (const award of awards) if (!catalog.has(award.id)) catalog.set(award.id, award);
      const state = read();
      const fresh = recordTrophies(state, awards, Date.now(), origin);
      pending.push(...fresh);
      if (hideUntilResultsClose) {
        unlockDeferred = true;
        accountShelfDeferred = true;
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
    deferUnlock() {
      unlockDeferred = true;
      accountShelfDeferred = true;
      if (room.open) renderAccountTrophies(read());
    },
    showUnlock({keepAccountHidden = false} = {}) {
      unlockDeferred = false;
      if (!keepAccountHidden) accountShelfDeferred = false;
      if (concealed.size) {
        releaseConcealment();
        refresh();
      } else if (room.open) {
        renderAccountTrophies(read());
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
