"use strict";

function h2hDisplayName(handle) {
  return String(handle ?? "").replace(/^([a-z]+-[a-z]+)-[0-9a-f]{8}$/, "$1")
    .split("-").map(word => word.charAt(0).toUpperCase() + word.slice(1)).join(" ");
}

function h2hSecondsLeft(deadline, now = Date.now()) {
  const end = Date.parse(deadline);
  return Number.isFinite(end) ? Math.max(0, Math.ceil((end - now) / 1000)) : null;
}

function h2hClient(request) {
  const queueURL = "/api/h2h/queue";
  const matchURL = (id) => `/api/h2h/matches/${encodeURIComponent(id)}`;
  const match = (id) => request(matchURL(id), "GET");
  async function queue(method, settled, ignoreSettled) {
    const state = await request(queueURL, method);
    if (state.status === "settled" && ignoreSettled) return {status: "idle"};
    if (state.status === "settled" && settled?.status === "settled" && state.match_id === settled.id) return settled;
    return state.match_id && (state.status === "matched" || state.status === "settled") ? match(state.match_id) : state;
  }
  return {
    join: () => queue("POST"),
    status: (state, renew = true, ignoreSettled = false) => queue(state?.status === "waiting" && renew ? "PUT" : "GET", state, ignoreSettled),
    leave: () => queue("DELETE"),
    match,
    reroll: (state, control) => request(`${matchURL(state.id)}/reroll`, "POST", {
      revision: state.draft.revision,
      control,
    }),
    pick: (state, slot, playerID) => request(`${matchURL(state.id)}/pick`, "POST", {
      revision: state.draft.revision,
      slot,
      ...(playerID ? {player_id: playerID} : {}),
    }),
  };
}

if (typeof module !== "undefined") module.exports = {h2hClient, h2hSecondsLeft, h2hDisplayName};
