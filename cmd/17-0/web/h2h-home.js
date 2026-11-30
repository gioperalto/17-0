"use strict";

(() => {
  let generation = 0;
  async function refreshAccount() {
    const token = ++generation;
    try {
      const response = await fetch("/api/identity/me", {cache: "no-store", signal: AbortSignal.timeout(15000)});
      const player = response.ok ? await response.json() : null;
      if (token === generation && (response.ok || response.status === 401)) {
        globalThis.trophies?.setAccount(player?.handle);
      }
    } catch { /* Solo play and browser trophies remain available offline. */ }
  }
  addEventListener("pagehide", () => {
    ++generation;
    globalThis.trophies?.setAccount(undefined);
  });
  addEventListener("pageshow", ({persisted}) => { if (persisted) void refreshAccount(); });
  void refreshAccount();
})();
