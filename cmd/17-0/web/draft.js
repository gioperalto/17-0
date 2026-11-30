"use strict";

const byID = (id) => document.getElementById(id);
const setup = byID("setup");
const board = byID("draft");
const status = byID("status");
const error = byID("error");
const roster = byID("roster");
const newDraft = byID("new-draft");
const viewResults = byID("view-results");
const resultsDialog = byID("results-dialog");
const resultsRecap = byID("results-recap");
const seeResults = byID("see-results");
const starts = [byID("start-standard"), byID("start-pro")];
const warning = byID("franchise-rule").textContent;
const drawRule = byID("draw-rule").textContent;
const errors = {
  invalid_token: "This draft has expired or the server restarted. Choose New draft to start again.",
  draft_unavailable: "The historical catalog is unavailable. Try again later.",
  pick_unavailable: "No eligible player can fill that slot from this draw. Try another slot or a Player Draw reroll.",
  player_choice_unavailable: "Pro picks automatically select the top eligible player.",
  no_reroll_alternative: "There’s no eligible alternative for that reroll. Your reroll was not spent.",
  reroll_used: "You’ve already used that reroll.",
  franchise_locked: "Your franchise locked when you filled your first slot.",
  draft_complete: "Your roster is already complete.",
  season_busy: "Season processing is busy. Try again shortly.",
};
let view = null;
let busy = false;
let resultPoll = null;
let finalPickReplyUncertain = false;
let celebratedPerfect = false;

function el(tag, text = "", className = "") {
  const node = document.createElement(tag);
  node.textContent = text;
  node.className = className;
  return node;
}

function button(text, className) {
  const node = el("button", text, `button ${className}`);
  node.type = "button";
  return node;
}

const pairText = (pair) => `${pair.season} ${pair.name}`;
const number = new Intl.NumberFormat("en-US", {maximumFractionDigits: 1});

const scoreBands = [[95, "dark-green"], [80, "light-green"], [70, "yellow"], [60, "orange"], [0, "red"]];


function validScore(score) {
  return Number.isFinite(score) && score >= 0 && score <= 100;
}

function scoreChip(score) {
  const band = (value) => scoreBands.find((entry) => value >= entry[0]);
  const actual = band(score);
  const rounded = number.format(score);
  // A rounded label must not claim the next color band (e.g. 95.99 → 96).
  const label = band(Number(rounded)) === actual ? rounded : number.format(Math.floor(score * 10) / 10);
  return el("span", `${label} / 100`, `score-chip tone-${actual[1]}`);
}

function renderFranchiseHistory() {
  const disclosed = view && (view.mode === "standard" || view.complete);
  const leadership = disclosed ? view.leadership : null;
  const panel = byID("franchise-leadership");
  const roles = byID("franchise-leadership-roles");
  panel.hidden = !leadership;
  roles.replaceChildren();
  if (leadership) {
    for (const [key, heading] of [["owners", "Controlling ownership"], ["personnel", "GM / Football personnel"], ["coaches", "Head coach"]]) {
      const list = el("ul");
      for (const stint of leadership[key]) {
        const item = el("li");
        const note = key === "personnel" && !stint.name && leadership.personnel_notes?.find((entry) =>
          entry.first_week === stint.first_week && entry.last_week === stint.last_week && entry.games === stint.games);
        item.append(el("strong", stint.name || (note ? note.label : "No lead confirmed")));
        if (note) item.append(el("p", note.detail, "stats"));
        const title = stint.interim ? "Interim head coach" : stint.title;
        if (title) item.append(el("p", title, "stats"));
        list.append(item);
      }
      roles.append(el("h4", heading), list);
    }
  }

  const ratings = disclosed ? view.franchise_ratings : null;
  const scores = byID("franchise-ratings");
  const note = byID("franchise-ratings-note");
  const fields = [["overall", "Overall"], ["ownership", "Ownership"], ["talent", "Talent"], ["coaching", "Coaching"]];
  scores.replaceChildren();
  scores.hidden = !ratings || !fields.every(([key]) => validScore(ratings[key]));
  note.hidden = scores.hidden;
  note.textContent = "";
  if (scores.hidden) return;
  const limited = [];
  if (ratings.ownership_estimated === true) limited.push("Ownership");
  if (ratings.coaching_estimated === true) limited.push("Coaching");
  note.textContent = "Game ratings, not historical grades.";
  if (limited.length) note.textContent += ` Limited prior-game evidence for ${limited.join(" and ")}.`;
  for (const [key, label] of fields) {
    const row = el("li", `${label}: `);
    row.append(scoreChip(ratings[key]));
    scores.append(row);
  }
}

function playerDetails(container, player, heading, draw) {
  container.append(el("strong", `${heading}${player.name}`));
  if (draw) container.append(el("p", pairText(draw), "slot-note"));
  const score = el("p", "", "stats");
  if (validScore(player.rating)) score.append(scoreChip(player.rating));
  else score.textContent = "Not scored";
  const risk = player.injury_risk;
  if (view?.mode === "standard" && ["low", "moderate", "high"].includes(risk)) {
    const label = `Injury risk: ${risk}`;
    const icon = el("span", "", `injury-bandage injury-${risk}`);
    icon.setAttribute("role", "img");
    icon.setAttribute("aria-label", label);
    icon.title = label;
    score.append(icon);
  }
  container.append(score);
}

function renderControls(group) {
  const container = byID(`${group}-controls`);
  container.replaceChildren();
  const franchise = group === "franchise";
  const rule = franchise ? "franchise-rule" : "draw-rule";
  for (const axis of ["team", "year"]) {
    const control = `${group}_${axis}`;
    const used = view.rerolls_used[control];
    const locked = franchise && view.franchise_locked;
    const reroll = button(`Reroll ${axis}${used ? " · Used" : locked ? " · Locked" : ""}`, "secondary");
    reroll.id = `reroll-${control}`;
    reroll.disabled = used || locked || view.complete;
    reroll.setAttribute("aria-label", `${reroll.textContent} (${franchise ? "Franchise" : "Player Draw"})`);
    reroll.setAttribute("aria-describedby", rule);
    reroll.addEventListener("click", () => command("reroll", {control}, reroll, `Updating ${franchise ? "franchise" : "player draw"}…`, () => {
      const pair = franchise ? view.franchise : view.draw;
      return `${franchise ? "Franchise" : "Player Draw"} ${axis} rerolled: ${pairText(pair)}.`;
    }, () => container.querySelector("button:enabled") || firstPick()));
    container.append(reroll);
  }
}

function bindPick(control, slot, playerID) {
  const payload = playerID === undefined ? {slot} : {slot, player_id: playerID};
  control.addEventListener("click", (event) => command("pick", payload, control, `Picking ${slot}…`, () => {
    const selected = view.roster.find((entry) => entry.slot === slot).pick.player.name;
    const progress = view.complete ? " Draft complete." : view.roster.filter((entry) => entry.pick).length === 1 ? " Franchise locked." : "";
    return `${slot} locked: ${selected}.${progress}`;
  }, () => view.complete ? byID("roster-title") : firstPick(), event.detail > 0));
}

function renderSlot({slot, pick}, pickedSlot) {
  const row = el("li", "", pick && slot === pickedSlot ? "slot slot-just-picked" : "slot");
  const head = el("div", "", "slot-head");
  const content = el("div", "", "slot-content");
  head.append(el("h4", slot, "slot-code"));
  row.append(head, content);
  if (pick) {
    head.append(el("span", "Locked", "tag locked-tag"));
    playerDetails(content, pick.player, "", pick.draw);
  } else {
    const select = button(`Pick ${slot}`, "primary pick");
    select.id = `pick-${slot}`;
    head.append(select);
    bindPick(select, slot);
    if (view.mode === "standard") {
      const [top, ...others] = view.previews?.[slot] ?? [];
      if (!top) {
        content.append(el("p", "No eligible player in this draw.", "slot-note"));
        select.disabled = true;
      } else {
        playerDetails(content, top, "Top choice: ");
        select.setAttribute("aria-label", `Pick ${slot}: ${top.name}`);
        if (others.length) {
          const details = el("details", "", "alternatives");
          const list = el("ul");
          for (const option of others) {
            const item = el("li");
            playerDetails(item, option, "");
            const choice = button(`Pick ${option.name}`, "secondary pick-alternative");
            choice.id = `pick-alternative-${slot}-${option.id}`;
            choice.setAttribute("aria-label", `Pick ${option.name} for ${slot}`);
            bindPick(choice, slot, option.id);
            item.append(choice);
            list.append(item);
          }
          const summary = el("summary", `See ${others.length} more ${others.length === 1 ? "player" : "players"}`);
          summary.id = `alternatives-${slot}`;
          details.append(summary, list);
          content.append(details);
        }
      }
    }
  }
  return row;
}

function firstPick() {
  return roster.querySelector(".pick:enabled") || byID("player-controls").querySelector("button:enabled") || newDraft;
}

function replacementFocus(id, region, pickID) {
  const replacement = byID(id);
  if (replacement && !replacement.disabled) {
    const alternatives = replacement.closest("details.alternatives");
    if (alternatives) alternatives.open = true;
    return replacement;
  }
  if (view.complete) return byID("roster-title");
  if (region !== roster) return region.querySelector("button:enabled") || firstPick();
  const pick = pickID && byID(pickID);
  return pick && !pick.disabled ? pick : firstPick();
}

function completedResults(draft) {
  const results = draft?.complete && draft.results;
  if (!results) return null;
  const {wins, losses, recap} = results;
  return Number.isInteger(wins) && Number.isInteger(losses) && wins >= 0 && losses >= 0 &&
    wins + losses === 17 && typeof recap === "string" && recap.trim() ? results : null;
}

function clearResultsRecap() {
  resultsRecap.hidden = true;
  for (const id of ["results-recap-text", "results-roster", "results-timeline"]) byID(id).replaceChildren();
  seeResults.hidden = false;
}

function celebratePerfectSeason() {
  if (celebratedPerfect) return;
  celebratedPerfect = true;
  if (typeof matchMedia !== "function" || !matchMedia("(prefers-reduced-motion: no-preference)").matches) return;
  const confetti = byID("results-confetti");
  const colors = ["#208500", "#ffcd58", "#fff5bd", "#85ce68", "#ff9862"];
  const pieces = Array.from({length: 32}, (_, i) => {
    const piece = el("span", "", "confetti-piece");
    piece.style.setProperty("--x", `${3 + ((i * 29) % 94)}%`);
    piece.style.setProperty("--drift", `${((i * 31) % 101) - 50}px`);
    piece.style.setProperty("--delay", `${(i % 8) * 48}ms`);
    piece.style.setProperty("--spin", `${i % 2 ? 2 : -2}turn`);
    piece.style.setProperty("--confetti-color", colors[i % colors.length]);
    return piece;
  });
  confetti.replaceChildren(...pieces);
}

const confetti = byID("results-confetti");
function clearConfetti() { confetti.replaceChildren(); }
confetti.addEventListener("animationend", (event) => {
  if (event.animationName === "confetti-fall" && event.target === confetti.lastElementChild) clearConfetti();
});

const accountTrophyControls = [
  [byID("roster-trophy-save-status"), byID("retry-roster-trophies")],
  [byID("account-trophy-save-status"), byID("retry-account-trophies")],
];

function showAccountTrophySave(state, message = "") {
  const text = message || (state === "retry" ? "Trophies couldn’t be saved to your account. Retry while signed in to the account that started this draft." : "");
  for (const [notice, button] of accountTrophyControls) {
    if (notice.textContent !== text) notice.textContent = text;
    notice.hidden = !text;
    button.hidden = state !== "retry";
  }
}

let accountTrophyRetryPending = false;
async function retryAccountTrophies() {
  const draft = view;
  if (!draft?.complete || draft.account_trophy_save !== "retry" || accountTrophyRetryPending) return;
  accountTrophyRetryPending = true;
  for (const [, button] of accountTrophyControls) button.disabled = true;
  showAccountTrophySave("retry", "Saving trophies to your account…");
  try {
    const response = await fetch("/api/draft/results", {
      method: "POST", mode: "same-origin", credentials: "same-origin",
      headers: {"Content-Type": "application/json"}, body: JSON.stringify({token: draft.token}),
      signal: AbortSignal.timeout(10000),
    });
    const body = await response.json();
    if (view !== draft) return;
    if (response.ok && body.account_trophy_save === "saved" && !body.season_queue) {
      draft.account_trophy_save = "saved";
      showAccountTrophySave("saved", "Trophies saved to your account.");
    } else if (body.error === "invalid_token") {
      draft.account_trophy_save = "expired";
      showAccountTrophySave("expired", "This draft has expired. You can still save unexpired browser trophies from the Trophy Room.");
    } else {
      showAccountTrophySave("retry", body.season_queue ? "Results are being checked again. Retry in a moment." : "Trophies are not saved to your account yet. Check your sign-in and retry.");
    }
  } catch {
    if (view === draft) showAccountTrophySave("retry");
  } finally {
    accountTrophyRetryPending = false;
    for (const [, button] of accountTrophyControls) button.disabled = false;
  }
}
for (const [, button] of accountTrophyControls) button.addEventListener("click", retryAccountTrophies);

function openResults() {
  const results = completedResults(view);
  if (!results || resultsDialog.open) return;
  if (globalThis.trophies?.whenRoomCloses(openResults)) return;
  clearResultsRecap();
  const perfect = results.wins === 17 && results.losses === 0;
  byID("perfect-season").hidden = !perfect;
  resultsDialog.setAttribute("aria-describedby",
    `results-record results-grade-label results-grade results-difficulty${perfect ? " perfect-season" : ""}`);
  byID("results-record").textContent = `${results.wins}–${results.losses}`;
  const chip = byID("results-grade");
  chip.textContent = results.grade;
  chip.className = `record-grade tone-${results.grade_tone}`;
  resultsDialog.className = view.mode === "pro" ? "modal-card results-pro" : "modal-card";
  byID("results-difficulty").textContent = view.mode === "pro" ? "Pro · Hard" : "Standard";
  clearShare();
  if (results.share) {
    byID("share-x").setAttribute("href", results.share.intent_url);
    byID("results-share").hidden = false;
  }
  resultsDialog.showModal();
  resultsDialog.scrollTop = 0;
  if (perfect) celebratePerfectSeason();
}

function clearShare() {
  byID("results-share").hidden = true;
  byID("share-x").removeAttribute("href");
  byID("share-status").textContent = "";
  byID("manual-share").hidden = true;
  byID("manual-share-url").value = "";
}

byID("copy-result").addEventListener("click", async () => {
  const share = completedResults(view)?.share;
  if (!share || !resultsDialog.open) return;
  const stillOpen = () => resultsDialog.open && completedResults(view)?.share === share;
  try {
    await navigator.clipboard.writeText(share.url);
    if (stillOpen()) byID("share-status").textContent = "Link copied.";
  } catch {
    if (!stillOpen()) return;
    const input = byID("manual-share-url");
    byID("manual-share").hidden = false;
    input.value = share.url;
    input.focus();
    input.select();
    byID("share-status").textContent = "Copy the selected result link.";
  }
});

function renderDivision(division) {
  const row = byID("franchise-division");
  row.replaceChildren();
  row.hidden = !division?.name;
  if (row.hidden) return;
  const band = {easy: ["Easy", "light-green"], balanced: ["Balanced", "yellow"], hard: ["Hard", "red"]};
  const tier = Object.hasOwn(band, division.difficulty) ? band[division.difficulty] : null;
  const chip = el("span", tier ? `${division.name} · ${tier[0]}` : division.name,
    `score-chip${tier ? ` tone-${tier[1]}` : ""}`);
  if (tier) chip.title = "Based on this franchise’s three historical division rivals. You face each twice.";
  row.append(chip);
}

function render(pickedSlot, started = false) {
  board.className = started ? "draft-just-started" : "";
  setup.hidden = view !== null;
  byID("welcome").hidden = setup.hidden;
  board.hidden = view === null;
  viewResults.hidden = !completedResults(view);
  showAccountTrophySave(view?.account_trophy_save);
  renderFranchiseHistory();
  renderDivision(view?.division);
  byID("injury-key").hidden = view?.mode !== "standard";
  if (!view) {
    roster.replaceChildren();
    return;
  }
  byID("mode").textContent = view.mode === "standard" ? "Standard" : "Pro";
  byID("franchise-pair").textContent = pairText(view.franchise);
  byID("franchise-rule").textContent = view.franchise_locked ? "Locked after your first pick." : warning;
  byID("draw-pair").textContent = view.draw ? pairText(view.draw) : "No further draws";
  byID("draw-rule").textContent = view.complete ? "Rerolls are closed." : drawRule;
  renderControls("franchise");
  renderControls("player");
  byID("progress").textContent = `${view.roster.filter(({pick}) => pick).length} / ${view.roster.length} locked`;
  byID("complete").hidden = !view.complete;
  roster.replaceChildren(...view.roster.map((entry) => renderSlot(entry, pickedSlot)));
}

function seasonProgress(message = "", position = "", retry = false) {
  byID("season-progress").hidden = !message;
  const text = byID("season-message"), line = byID("season-position");
  if (text.textContent !== message) text.textContent = message;
  if (line.textContent !== position) line.textContent = position;
  byID("retry-season").hidden = !retry;
}

function showSeasonQueue(queue) {
  const {state, rank, total} = queue;
  const inLine = state === "waiting" && Number.isInteger(rank) && Number.isInteger(total) && rank > 0 && rank <= total;
  seasonProgress("your season is being tabulated.", inLine ? `You are ${rank} of ${total} in line.` : "");
}

async function pollSeason(queue) {
  resultPoll?.abort();
  globalThis.trophies?.deferUnlock();
  const poll = new AbortController();
  resultPoll = poll;
  const token = view.token;
  if (queue) showSeasonQueue(queue);
  else seasonProgress("Checking your season results…");
  let failures = 0;
  const deadline = Date.now() + 30000;
  while (!poll.signal.aborted && Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, failures ? failures * 650 : 400));
    if (poll.signal.aborted) return;
    try {
      const response = await fetch("/api/draft/results", {
        method: "POST", mode: "same-origin", credentials: "same-origin",
        headers: {"Content-Type": "application/json"}, body: JSON.stringify({token}),
        signal: AbortSignal.any([poll.signal, AbortSignal.timeout(5000)]),
      });
      const body = await response.json();
      if (poll.signal.aborted) return;
      if (!response.ok) {
        if (body.error === "invalid_token") {
          seasonProgress("This draft is no longer available. Choose New draft to start again.");
          globalThis.trophies?.showUnlock({keepAccountHidden: true});
          return;
        }
        throw new Error("Result status unavailable");
      }
      failures = 0;
      if (body.season_queue) {
        showSeasonQueue(body.season_queue);
      } else {
        view = body;
        showAccountTrophySave(view.account_trophy_save);
        if (view.complete) globalThis.trophies?.collect(view.achievements);
        const results = completedResults(view);
        globalThis.trophies?.collect(results?.achievements, true);
        viewResults.hidden = !results;
        if (!viewResults.hidden) {
          const wasRetry = document.activeElement === byID("retry-season");
          seasonProgress();
          if (wasRetry) viewResults.focus();
          openResults();
        } else {
          seasonProgress("Season results are unavailable. You can retry or start a new draft.", "", true);
          globalThis.trophies?.showUnlock({keepAccountHidden: true});
        }
        return;
      }
    } catch {
      if (poll.signal.aborted) return;
      if (++failures >= 3) break;
      seasonProgress("Reconnecting to season results…");
    }
  }
  if (!poll.signal.aborted) {
    seasonProgress("Couldn’t retrieve season results. Retry to check again.", "", true);
    globalThis.trophies?.showUnlock({keepAccountHidden: true});
  }
}
byID("retry-season").addEventListener("click", () => {
  if (!view?.complete) return;
  byID("roster-title").focus();
  void pollSeason();
});

async function command(action, payload, source, pending, success, nextFocus, keepScroll = false) {
  if (busy) return;
  busy = true;
  const finishing = action === "pick" && view?.roster?.filter(({pick}) => !pick).length === 1;
  if (finishing) globalThis.trophies?.deferUnlock();
  const actions = [...(view ? board : setup).querySelectorAll("button:enabled")];
  const focusedBefore = actions.includes(document.activeElement) ? document.activeElement : null;
  for (const control of actions) control.disabled = true;
  status.textContent = pending;
  error.textContent = "";
  try {
    const response = await fetch(`/api/draft/${action}`, {
      method: "POST",
      mode: "same-origin",
      credentials: "same-origin",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify(action === "start" ? payload : {...payload, token: view.token}),
      signal: AbortSignal.timeout(10000),
    });
    const body = await response.json();
    if (!response.ok) {
      status.textContent = "";
      error.textContent = Object.hasOwn(errors, body.error) ? errors[body.error] : "The draft command failed. Try again.";
      return;
    }
    // A disabled button can lose focus to the body. Respect focus moves
    // to any other element during the request.
    const active = document.activeElement;
    const focused = active === document.body && focusedBefore ? focusedBefore : active;
    const rebuilt = focused.closest("#franchise-controls, #player-controls, #roster");
    const hidingSetup = !view && setup.contains(focused);
    const slotPick = focused.closest(".slot")?.querySelector(".pick")?.id;
    view = body;
    render(action === "pick" ? payload.slot : undefined, action === "start");
    status.textContent = success();
    if (focused === source || hidingSetup) {
      nextFocus().focus({preventScroll: keepScroll});
    } else if (rebuilt && !focused.isConnected) {
      replacementFocus(focused.id, rebuilt, slotPick).focus();
    }
    if (action === "pick" && view.complete) {
      globalThis.trophies?.collect(view.achievements);
      const results = completedResults(view);
      globalThis.trophies?.collect(results?.achievements, true);
      if (view.season_queue) void pollSeason(view.season_queue);
      else if (results) openResults();
      else globalThis.trophies?.showUnlock({keepAccountHidden: finalPickReplyUncertain});
    }
  } catch {
    status.textContent = "";
    error.textContent = "Couldn’t complete that request. Check your connection and try again.";
  } finally {
    for (const control of actions) control.disabled = false;
    busy = false;
    if (finishing && !view?.complete) {
      finalPickReplyUncertain = true;
      globalThis.trophies?.showUnlock({keepAccountHidden: true});
    }
    if (focusedBefore?.isConnected && document.activeElement === document.body) focusedBefore.focus();
  }
}

for (const start of starts) {
  start.disabled = false;
  start.addEventListener("click", () => command("start", {mode: start === starts[0] ? "standard" : "pro"}, start, "Starting draft…", () => "Draft started.", () => byID("draft-title")));
}
function resetDraft() {
  finalPickReplyUncertain = false;
  resultPoll?.abort();
  resultPoll = null;
  celebratedPerfect = false;
  clearConfetti();
  byID("perfect-season").hidden = true;
  seasonProgress();
  view = null;
  resultsDialog.close();
  byID("results-record").textContent = "";
  const grade = byID("results-grade");
  grade.textContent = "";
  grade.className = "record-grade";
  resultsDialog.className = "modal-card";
  byID("results-difficulty").textContent = "";
  clearShare();
  clearResultsRecap();
  status.textContent = "";
  error.textContent = "";
  render();
  byID("setup-title").focus();
  globalThis.trophies?.showUnlock();
}

newDraft.addEventListener("click", () => {
  if (busy) return;
  if (!view.complete && !window.confirm("Discard this draft and choose a mode again?")) return;
  resetDraft();
});
viewResults.addEventListener("click", openResults);
function dismissResults() {
  resultsDialog.close();
  clearConfetti();
  clearResultsRecap();
  clearShare();
  viewResults.focus();
  globalThis.trophies?.showUnlock();
}
byID("close-results").addEventListener("click", dismissResults);
resultsDialog.addEventListener("cancel", (event) => {
  event.preventDefault();
  dismissResults();
});
function revealResults() {
  const results = completedResults(view);
  if (!resultsDialog.open || !results) return;
  byID("results-recap-text").replaceChildren(...results.recap.split("\n\n").map((paragraph) => el("p", paragraph)));
  byID("results-roster").replaceChildren(...view.roster.map(({slot, pick}) => {
    const row = el("li");
    row.append(el("strong", `${slot}:`, "results-roster-slot"), el("span", ` ${pick.player.name}`));
    return row;
  }));
  byID("results-timeline").replaceChildren(...results.timeline.map((game) => {
    const venue = {home: "Home", away: "Away", neutral: "Neutral site"}[game.venue];
    const row = el("li", "", "game-card");
    const header = el("div", "", "game-card-header");
    const matchup = el("div");
    matchup.append(el("strong", `Game ${game.number}: ${game.opponent}`), el("p", venue, "game-venue"));
    header.append(matchup,
      el("span", game.won ? "Win" : "Loss", `game-outcome ${game.won ? "game-win" : "game-loss"}`),
      el("span", `${game.wins}–${game.losses} overall`, "game-record"));
    row.append(header);
    if (game.absences?.length) {
      const list = el("ul");
      for (const {player, decisive} of game.absences) {
        const detail = decisive ? " — returning alone would have flipped this loss" :
          game.won ? "" : " — returning alone would not have flipped this loss";
        list.append(el("li", `${player} out${detail}`));
      }
      row.append(list);
    }
    return row;
  }));
  resultsRecap.hidden = false;
  seeResults.hidden = true;
  byID("results-recap-title").focus();
}
seeResults.addEventListener("click", revealResults);
byID("restart-results").addEventListener("click", resetDraft);
