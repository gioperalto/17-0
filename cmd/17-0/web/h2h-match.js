"use strict";

const initH2HMatch = (() => {
  const clientHelpers = typeof module !== "undefined" && module.exports ? require("./h2h-client.js") : null;
  const pollDelay = 2000;
  const settledPollDelay = 5000;

  function errorMessage(error) {
    switch (error.status) {
      case 401: return "Sign in to play head-to-head.";
      case 403: return "This head-to-head request was refused.";
      case 404: return "This match is not available to your account.";
      case 409: return "The draft changed before your pick could be locked. Check the current draw and try again.";
      case 422: return "That player is no longer eligible for this slot. Check the current draw and try again.";
      case 503: return "Head-to-head is temporarily unavailable. Try again shortly.";
      default: return "Could not reach head-to-head. Try again.";
    }
  }

  return function initH2HMatch(root, request, {mode = () => "standard", onState = () => {}} = {}) {
    const api = (clientHelpers?.h2hClient ?? h2hClient)(request);
    const secondsLeft = clientHelpers?.h2hSecondsLeft ?? h2hSecondsLeft;
    const displayName = clientHelpers?.h2hDisplayName ?? h2hDisplayName;
    const doc = root.ownerDocument;
    const el = (tag, text, className) => {
      const node = doc.createElement(tag);
      if (text != null) node.textContent = text;
      if (className) node.className = className;
      return node;
    };
    const team = pair => `${pair.season} ${pair.name}`;
    const heading = el("h2", "Head-to-head", "title is-4");
    heading.tabIndex = -1;
    const status = el("p");
    status.setAttribute("role", "status");
    const feedback = el("p");
    feedback.setAttribute("role", "status");
    const clock = el("p");
    clock.setAttribute("role", "timer");
    const content = el("div");
    let active = false;
    let generation = 0;
    let busy = false;
    let state = null;
    let rendered = "";
    let target = null;
    let followQueue = false;
    let poll;
    let ticker;
    let controls = new Map();
    let focusTargets = new Map();
    let blocked = false;
    let refreshRequired = false;
    let actionMessage = "";
    let readMessage = "";

    function joinRanked() {
      return mutate(() => {
        followQueue = true;
        return api.join();
      });
    }

    function action(label, key, handler, {primary = false, slot} = {}) {
      const button = el("button", label, primary ? "button is-primary" : "button");
      button.type = "button";
      if (slot) button.setAttribute("aria-label", `${label} for ${slot}`);
      button.addEventListener("click", handler);
      controls.set(key, {button, pick: Boolean(slot)});
      focusTargets.set(key, {node: button, fallback: slot ? `slot:${slot}` : null});
      return button;
    }

    function updateControls() {
      onState(state, busy || (!state && !readMessage) || ["waiting", "drafting"].includes(state?.status));
      for (const [key, {button, pick}] of controls) {
        button.disabled = busy || (blocked && key !== "refresh") || (pick && refreshRequired);
      }
      feedback.textContent = readMessage || actionMessage;
    }

    function updateClock() {
      const seconds = state?.status === "drafting" ? secondsLeft(state.deadline) : null;
      clock.hidden = seconds === null;
      clock.textContent = seconds === null ? "" : seconds === 0
        ? "0 seconds on this clock. The server decides when the draft closes and fills open slots."
        : `${seconds}s left · Open slots auto-fill`;
    }

    function rosterView(label, roster, draftState) {
      const section = el("section", null, "block");
      section.append(el("h3", label, "subtitle is-5"));
      const list = el("ul");
      for (const {slot, pick} of roster) {
        const row = el("li", null, "block");
        if (draftState) {
          row.tabIndex = -1;
          focusTargets.set(`slot:${slot}`, {node: row});
        }
        row.append(el("p", pick ? `${slot}: ${pick.player.name} · ${team(pick.draw)}` : `${slot}: Open`));
        const choices = draftState?.draft.choices?.[slot];
        if (!pick && draftState?.mode === "pro") {
          if (draftState.draft.eligible_slots?.includes(slot)) {
            row.append(action(`Pick ${slot}`, `pick:${slot}:default`, () => mutate(() => api.pick(draftState, slot), true), {primary: true, slot}));
          }
        } else if (!pick && choices?.length) {
          const options = el("div", null, "buttons");
          const submit = playerID => () => mutate(() => api.pick(draftState, slot, playerID), true);
          options.append(action(`Pick top choice: ${choices[0].name}`, `pick:${slot}:default`, submit(), {primary: true, slot}));
          for (const player of choices.slice(1)) {
            options.append(action(player.name, `pick:${slot}:${player.id}`, submit(player.id), {slot}));
          }
          row.append(options);
        }
        list.append(row);
      }
      section.append(list);
      return section;
    }

    function restoreFocus(key, fallback) {
      // Don't steal focus from controls outside the panel that the user moved to.
      if (doc.activeElement && doc.activeElement !== doc.body && doc.activeElement !== root && doc.activeElement.isConnected) return;
      const {node} = focusTargets.get(key) || {};
      (node && !node.disabled ? node : focusTargets.get(fallback)?.node ?? heading).focus();
    }

    function render() {
      const snapshot = JSON.stringify([state, blocked, refreshRequired, Boolean(readMessage)]);
      if (rendered === snapshot) {
        updateControls();
        updateClock();
        return;
      }
      const focused = [...focusTargets].find(([, entry]) => entry.node === doc.activeElement);
      rendered = snapshot;
      controls = new Map();
      focusTargets = new Map();
      const nodes = [], rules = [];
      if (["idle", "settled"].includes(state?.status)) {
        rules.push(el("p", mode() === "pro"
          ? "Pro · Blind picks"
          : "Standard · See player choices"));
        rules.push(el("p", "60 seconds · Open slots auto-fill"));
      }
      const buttons = el("div", null, "buttons");
      switch (state?.status) {
        case "waiting":
          status.textContent = "Waiting for a ranked opponent…";
          buttons.append(action("Cancel search", "cancel", () => mutate(api.leave)));
          break;
        case "drafting": {
          const {draft, opponent, opponent_ready: ready} = state;
          const complete = draft.roster.every(slot => slot.pick);
          status.textContent = `Draft vs. ${displayName(opponent)} · ${state.ranked ? "Ranked" : "Unranked"}. ${ready ? "Opponent is ready." : "Opponent is drafting."}`;
          nodes.push(el("p", `Franchise: ${team(draft.franchise)}`));
          if (draft.draw) nodes.push(el("p", `Player Draw: ${team(draft.draw)}`));
          if (complete) nodes.push(el("p", "Your roster is locked. Waiting for the result…"));
          nodes.push(rosterView("Your roster", draft.roster, state));
          break;
        }
        case "settled": {
          const {draft, result, opponent} = state;
          status.textContent = `${state.ranked ? "Ranked" : "Unranked"} match vs. ${displayName(opponent)} complete.`;
          nodes.push(el("h3", result.winner === opponent ? "Opponent won" : "You won", "subtitle is-5"));
          nodes.push(el("p", `Your win probability: ${new Intl.NumberFormat(undefined, {style: "percent", maximumFractionDigits: 1}).format(result.win_probability)}`));
          if (Number.isInteger(result.score_before) && Number.isInteger(result.score_after)) {
            const {score_before: before, score_after: after} = result;
            const delta = after - before;
            const label = (score, league) => league ? `${score} (${league})` : String(score);
            nodes.push(el("p", `Ranked score: ${label(before, result.league_before)} → ${label(after, result.league_after)} · ${delta > 0 ? "+" : ""}${delta}`));
          } else if (!state.ranked) {
            nodes.push(el("p", "Unranked matches do not change your ranked score."));
          }
          nodes.push(rosterView("Your roster", draft.roster), rosterView(`${displayName(opponent)}'s roster`, result.opponent_roster));
          buttons.append(action("Find a ranked match", "join", joinRanked, {primary: true}));
          break;
        }
        case "idle":
          status.textContent = "";
          buttons.append(action("Find a ranked match", "join", joinRanked, {primary: true}));
          break;
        default:
          status.textContent = readMessage ? "Head-to-head status unknown." : "Loading head-to-head…";
      }
      if (readMessage) buttons.append(action("Retry status", "refresh", () => refresh(true)));
      const brief = el("div", null, "h2h-draft-brief");
      brief.append(...rules);
      content.replaceChildren(...(rules.length ? [brief] : []), buttons, ...nodes);
      updateControls();
      updateClock();
      if (focused) restoreFocus(focused[0], focused[1].fallback);
    }

    function schedule() {
      clearTimeout(poll);
      if (active && !blocked && (followQueue || state?.status !== "settled")) {
        poll = setTimeout(refresh, state?.status === "settled" ? settledPollDelay : pollDelay);
      }
    }

    function accept(next) {
      state = next;
      target = next.id ?? null;
      blocked = false;
      refreshRequired = false;
      readMessage = "";
    }

    function readFailed(error) {
      blocked = [401, 403, 404].includes(error.status);
      readMessage = errorMessage(error);
    }

    async function refresh(manual = false) {
      if (!active || busy) return;
      clearTimeout(poll);
      const ticket = ++generation;
      if (manual) {
        busy = true;
        actionMessage = "";
        updateControls();
      }
      try {
        // A new challenge can arrive while the last ranked result is visible.
        // An explicitly opened match, in contrast, stays on its own result.
        const next = await (!target || (followQueue && state?.status === "settled") ? api.status(state, !doc.hidden) : api.match(target));
        if (ticket === generation) accept(next);
      } catch (error) {
        if (ticket === generation) readFailed(error);
      } finally {
        if (ticket === generation) {
          busy = false;
          render();
          schedule();
        }
      }
    }

    async function mutate(send, pick = false) {
      if (!active || busy || blocked || (pick && refreshRequired)) return;
      clearTimeout(poll);
      const ticket = ++generation;
      const focused = [...focusTargets].find(([, entry]) => entry.node === doc.activeElement);
      busy = true;
      actionMessage = readMessage = "";
      updateControls();
      try {
        const next = await send();
        if (ticket === generation) accept(next);
      } catch (error) {
        if (ticket !== generation) return;
        actionMessage = errorMessage(error);
        if ([401, 403, 404].includes(error.status)) readFailed(error);
        if (pick && [409, 422].includes(error.status)) {
          refreshRequired = true;
          try {
            const next = await api.match(target);
            if (ticket === generation) accept(next);
          } catch (readError) {
            if (ticket === generation) readFailed(readError);
          }
        }
      } finally {
        if (ticket === generation) {
          busy = false;
          render();
          if (focused) restoreFocus(focused[0], focused[1].fallback);
          schedule();
        }
      }
    }

    function stop() {
      active = false;
      generation++;
      clearTimeout(poll);
      clearInterval(ticker);
      state = target = null;
      busy = blocked = refreshRequired = followQueue = false;
      rendered = actionMessage = readMessage = "";
      controls.clear();
      focusTargets.clear();
      content.replaceChildren();
      root.replaceChildren();
    }

    function show(id) {
      stop();
      active = true;
      target = id;
      followQueue = !id;
      root.replaceChildren(heading, status, feedback, clock, content);
      render();
      ticker = setInterval(updateClock, 1000);
      return refresh();
    }

    return {
      start: () => active ? undefined : show(null),
      stop,
      openMatch: id => show(id),
    };
  };
})();

if (typeof module !== "undefined" && module.exports) module.exports = {initH2HMatch};
