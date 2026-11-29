"use strict";

(() => {
  const by = (id) => document.getElementById(id);
  const lobby = by("h2h-lobby"), open = by("h2h-open");
  const account = by("h2h-account-view"), match = by("h2h-match-view");
  const accountTab = by("h2h-account-tab"), matchTab = by("h2h-match-tab");
  let handle;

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

  const game = initH2HMatch(match, request);
  const identity = initH2HIdentity(account, request, {
    onSession(player) {
      const next = player?.handle;
      if (next !== handle) game.stop();
      handle = next;
      globalThis.trophies?.setAccount(handle);
      matchTab.hidden = !handle;
      if (!handle && !match.hidden) switchView(false, true);
    },
    onMatch(id) {
      if (!lobby.open || !handle) return;
      switchView(true, true, id);
    },
  });

  function switchView(showMatch, focus, id) {
    account.hidden = showMatch;
    match.hidden = !showMatch;
    matchTab.setAttribute("aria-pressed", String(showMatch));
    accountTab.setAttribute("aria-pressed", String(!showMatch));
    if (showMatch) {
      if (id) void game.openMatch(id);
      else void game.start();
    }
    if (focus) (showMatch ? matchTab : accountTab).focus();
  }

  async function show(profile) {
    if (lobby.open || document.querySelector("dialog[open]")) return;
    switchView(false, false);
    lobby.showModal();
    lobby.scrollTop = 0;
    await identity.start();
    if (profile && lobby.open) await identity.showProfile(profile);
  }

  function close() {
    identity.stop();
    game.stop();
    lobby.close();
    open.focus();
  }

  open.addEventListener("click", () => void show());
  by("h2h-close").addEventListener("click", close);
  lobby.addEventListener("cancel", (event) => { event.preventDefault(); close(); });
  accountTab.addEventListener("click", () => switchView(false, true));
  matchTab.addEventListener("click", () => { if (handle) switchView(true, true); });
  by("h2h-entry").hidden = false;
  const profile = new URL(location.href).searchParams.get("player");
  if (profile && /^[a-z0-9-]{1,64}$/.test(profile)) void show(profile);
  else void request("/api/identity/me").then((player) => {
    if (!lobby.open && handle === undefined && player?.handle) globalThis.trophies?.setAccount(player.handle);
  }).catch(() => {});
})();
