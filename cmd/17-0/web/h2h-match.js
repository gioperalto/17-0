"use strict";

const initH2HMatch = (() => {
  const clientHelpers = typeof module !== "undefined" && module.exports ? require("./h2h-client.js") : null;
  const pollDelay = 2000;
  const settledPollDelay = 5000;
  const scoreBands = [[95, "dark-green"], [80, "light-green"], [70, "yellow"], [60, "orange"], [0, "red"]];
  const scoreFormat = new Intl.NumberFormat("en-US", {maximumFractionDigits: 1});
  const validScore = score => Number.isFinite(score) && score >= 0 && score <= 100;
  const riskLabels = [["low", "Green · Low"], ["moderate", "Yellow · Moderate"], ["high", "Red · High"]];

  function errorMessage(error, operation) {
    if (operation === "reroll") {
      switch (error.code) {
        case "no_reroll_alternative": return "There’s no eligible alternative. Your reroll was not spent.";
        case "reroll_used": return "You’ve already used that reroll.";
        case "franchise_locked": return "Your franchise locked when you filled your first slot.";
        case "draft_complete": return "Your roster is already locked.";
      }
      if ([409, 422].includes(error.status)) return "The draft changed before your reroll could be applied. Check the current draw and try again.";
    }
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

  return function initH2HMatch(root, request, {mode = () => "standard", onState = () => {}, onFollowQueue = () => {}} = {}) {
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
    const title = el("div", null, "section-heading");
    const matchMode = el("span", null, "tag mode-tag");
    title.append(heading, matchMode);
    const status = el("p");
    status.setAttribute("role", "status");
    const feedback = el("p", null, "notice error");
    feedback.setAttribute("role", "status");
    const banner = el("div", null, "h2h-match-banner");
    const opponentLine = el("p", null, "h2h-match-opponent");
    const readyLine = el("p", null, "h2h-match-readiness");
    readyLine.setAttribute("role", "status");
    const clock = el("p", null, "h2h-match-clock");
    clock.setAttribute("role", "timer");
    const clockNote = el("p", null, "slot-note");
    banner.append(opponentLine, clock, readyLine, clockNote);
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
    let announcement = "";
    let readMessage = "";

    const quickPlayURL = "/api/quickplay/match";
    const isQuickPlay = () => state?.mode === "quickplay";
    const modeName = selected => selected === "quickplay" ? "Quick Play" : selected === "pro" ? "Pro Arena" : "Standard";

    function startQuickPlay() {
      return mutate(() => request(quickPlayURL, "GET"));
    }

    function exitQuickPlay() {
      return mutate(async () => {
        try {
          await request(`${quickPlayURL}/abandon`, "POST", {token: state.token});
        } catch (error) {
          // Another tab resumed or advanced it. Never abandon a newer token.
          if (error.code !== "draft_revision_conflict") throw error;
        }
        return {status: "idle"};
      }, "exit");
    }

    function draftCommand(verb, current, data, live) {
      if (current.mode !== "quickplay") return live();
      return request(`${quickPlayURL}/${verb}`, "POST", {token: current.token, revision: current.draft.revision, ...data});
    }

    function joinRanked() {
      return mutate(() => {
        followQueue = true;
        onFollowQueue();
        return api.join();
      });
    }

    function action(label, key, handler, {primary = false, slot, disclosure, draftAction = Boolean(slot), unavailable = false, fallback = slot ? `slot:${slot}` : null} = {}) {
      const button = el("button", label, primary ? "button primary is-primary" : "button secondary");
      button.type = "button";
      if (slot) button.setAttribute("aria-label", `${label} for ${slot}`);
      button.addEventListener("click", handler);
      controls.set(key, {button, draftAction, unavailable});
      focusTargets.set(key, {node: button, fallback, disclosure});
      return button;
    }

    function updateControls() {
      onState(state, busy || (!state && !readMessage) || ["waiting", "drafting"].includes(state?.status));
      for (const [key, {button, draftAction, unavailable}] of controls) {
        button.disabled = unavailable || busy || (blocked && key !== "refresh") || (draftAction && refreshRequired);
      }
      feedback.textContent = readMessage || actionMessage;
      if (state?.status === "drafting" && status.textContent !== announcement) status.textContent = announcement;
    }

    function updateClock() {
      const seconds = state?.status === "drafting" && !isQuickPlay() ? secondsLeft(state.deadline) : null;
      clock.hidden = seconds === null;
      const time = seconds === null ? "" : `${seconds}s left`;
      const note = seconds === null ? "" : seconds === 0 ? "Server is closing the draft" : "Open slots auto-fill";
      if (clock.textContent !== time) clock.textContent = time;
      if (clockNote.textContent !== note) clockNote.textContent = note;
    }

    function updateBanner() {
      const drafting = state?.status === "drafting";
      banner.hidden = !drafting;
      const opponent = drafting ? `vs. ${displayName(state.opponent)}` : "";
      const ready = !drafting ? "" : isQuickPlay() ? "Opponent roster is set" : state.opponent_ready ? "Opponent is ready" : "Opponent is drafting";
      if (opponentLine.textContent !== opponent) opponentLine.textContent = opponent;
      if (readyLine.textContent !== ready) readyLine.textContent = ready;
      readyLine.className = `h2h-match-readiness ${drafting && state.opponent_ready ? "is-ready" : "is-drafting"}`;
      updateClock();
    }

    function scoreChip(score) {
      const band = value => scoreBands.find(([cutoff]) => value >= cutoff);
      const actual = band(score);
      const rounded = scoreFormat.format(score);
      const label = band(Number(rounded)) === actual ? rounded : scoreFormat.format(Math.floor(score * 10) / 10);
      return el("span", `${label} / 100`, `score-chip tone-${actual[1]}`);
    }

    function playerDetails(container, player, prefix, standard, draw) {
      container.append(el("strong", `${prefix}${player.name}`));
      if (draw) container.append(el("p", team(draw), "slot-note"));
      const score = el("p", null, "stats");
      if (validScore(player.rating)) score.append(scoreChip(player.rating));
      else score.textContent = "Not scored";
      if (standard && ["low", "moderate", "high"].includes(player.injury_risk)) {
        const icon = el("span", null, `injury-bandage injury-${player.injury_risk}`);
        icon.setAttribute("role", "img");
        icon.setAttribute("aria-label", `Injury risk: ${player.injury_risk}`);
        icon.title = `Injury risk: ${player.injury_risk}`;
        score.append(icon);
      }
      container.append(score);
    }

    function injuryKey() {
      const key = el("details", null, "h2h-injury-key");
      const list = el("ul");
      for (const [risk, label] of riskLabels) {
        const item = el("li");
        const icon = el("span", null, `injury-bandage injury-${risk}`);
        icon.setAttribute("aria-hidden", "true");
        item.append(icon, el("span", label));
        list.append(item);
      }
      const summary = el("summary", "Injury risk key");
      focusTargets.set("injury-key", {node: summary});
      key.append(summary, list, el("p", "Game ratings only. When historical reports are sparse, risk uses the position baseline.", "slot-note"));
      return key;
    }

    function rerollControls(card, draft, group, label, complete) {
      if (!draft.rerolls_used || typeof draft.franchise_locked !== "boolean") return;
      const franchise = group === "franchise";
      const locked = franchise && draft.franchise_locked;
      const rule = el("p", locked ? "Franchise locked after your first pick."
        : complete ? "Your roster is locked."
        : franchise ? "Your franchise locks after your first pick. Each reroll can be used once."
        : "Changes the players available for this pick. Each reroll can be used once.", "slot-note");
      rule.id = `h2h-${group}-reroll-rule`;
      const buttons = el("div", null, "controls h2h-reroll-controls");
      const fallback = `reroll-next:${group}`;
      const draftState = state;
      let next = card;
      card.tabIndex = -1;
      for (const axis of ["team", "year"]) {
        const control = `${group}_${axis}`;
        const used = draft.rerolls_used[control] === true;
        const unavailable = used || locked || complete;
        const caption = `Reroll ${axis}${used ? " · Used" : unavailable ? " · Locked" : ""}`;
        const button = action(caption, `reroll:${control}`, () => mutate(() => draftCommand("reroll", draftState, {control}, () => api.reroll(draftState, control)), "reroll", updated => {
          const pair = franchise ? updated.draft?.franchise : updated.draft?.draw;
          return updated.status === "drafting" && pair ? `${label} ${axis} rerolled: ${team(pair)}.` : "";
        }), {draftAction: true, unavailable, fallback});
        button.id = `h2h-reroll-${control}`;
        button.setAttribute("aria-label", `${caption} (${label})`);
        button.setAttribute("aria-describedby", rule.id);
        if (!unavailable && next === card) next = button;
        buttons.append(button);
      }
      focusTargets.set(fallback, {node: next});
      card.append(rule, buttons);
    }

    function drawCard(title, value, className = "box draw-panel") {
      const card = el("section", null, className);
      card.append(el("h3", title, "eyebrow"), el("p", value, "pair"));
      return card;
    }

    function draftPanels(draft, disclose, complete) {
      const card = el("section", null, "box draw-panel draft-franchise-card");
      const franchise = el("div", null, "draft-franchise-details");
      franchise.append(el("h3", "Your Franchise", "eyebrow"), el("p", team(draft.franchise), "pair"),
        el("p", "Each player gets their own franchise draw.", "slot-note"));
      card.append(franchise);
      const player = drawCard("Player Draw", draft.draw ? team(draft.draw) : "No further draws", "box draw-panel draft-player-card");
      rerollControls(franchise, draft, "franchise", "Franchise", complete);
      rerollControls(player, draft, "player", "Player Draw", complete || !draft.draw);
      if (draft.division?.name) {
        const division = draft.division.name;
        const tiers = {easy: ["Easy", "light-green"], balanced: ["Balanced", "yellow"], hard: ["Hard", "red"]};
        const tier = disclose && Object.hasOwn(tiers, draft.division.difficulty) && tiers[draft.division.difficulty];
        // A named division is useful context; difficulty describes the solo slate, not this opponent.
        const chip = el("span", tier ? `${division} · ${tier[0]}` : division, tier ? `score-chip tone-${tier[1]}` : "slot-note");
        if (tier) chip.title = "Difficulty of the historical division rivals in a solo season.";
        const line = el("p");
        line.append(chip);
        franchise.append(line);
      }
      if (!disclose) return {card, player};
      const ratings = draft.franchise_ratings;
      const fields = [["overall", "Overall"], ["ownership", "Ownership"], ["talent", "Talent"], ["coaching", "Coaching"]];
      if (ratings && fields.every(([key]) => validScore(ratings[key]))) {
        const list = el("ul", null, "h2h-franchise-ratings");
        list.setAttribute("aria-label", "Franchise game ratings");
        for (const [key, label] of fields) {
          const row = el("li", `${label}: `);
          row.append(scoreChip(ratings[key]));
          list.append(row);
        }
        const limited = [[ratings.ownership_estimated, "Ownership"], [ratings.coaching_estimated, "Coaching"]]
          .filter(([estimated]) => estimated === true).map(([, label]) => label);
        franchise.append(list, el("p", `Game ratings, not historical grades.${limited.length ? ` Limited prior-game evidence for ${limited.join(" and ")}.` : ""}`, "slot-note"));
      }
      if (draft.leadership) {
        const leadership = el("section", null, "draft-leadership h2h-franchise-leadership");
        leadership.append(el("h4", "Leadership", "eyebrow"));
        for (const [key, label] of [["owners", "Controlling ownership"], ["personnel", "GM / Football personnel"], ["coaches", "Head coach"]]) {
          const list = el("ul");
          for (const stint of draft.leadership[key] ?? []) {
            const note = key === "personnel" && !stint.name && draft.leadership.personnel_notes?.find(entry =>
              entry.first_week === stint.first_week && entry.last_week === stint.last_week && entry.games === stint.games);
            const item = el("li");
            item.append(el("strong", stint.name || note?.label || "No lead confirmed"));
            if (note) item.append(el("p", note.detail, "stats"));
            const title = stint.interim ? "Interim head coach" : stint.title;
            if (title) item.append(el("p", title, "stats"));
            list.append(item);
          }
          leadership.append(el("h5", label), list);
        }
        card.append(leadership);
      }
      return {card, player};
    }

    function rosterView(label, roster, {draftState, standard = false, primaryRoster = false} = {}) {
      const section = el("section", null, "block");
      const title = el("h3", label, "title is-5");
      const header = el("div", null, "section-heading roster-heading");
      header.append(title, el("span", `${roster.filter(({pick}) => pick).length} / ${roster.length} locked`, "eyebrow"));
      section.append(header);
      const list = el("ol", null, "draft-board");
      list.setAttribute("aria-label", label);
      for (const {slot, pick} of roster) {
        const row = el("li", null, "slot");
        const head = el("div", null, "slot-head");
        const details = el("div", null, "slot-content");
        head.append(el("h4", slot, "slot-code"));
        row.append(head, details);
        if (primaryRoster) {
          row.tabIndex = -1;
          focusTargets.set(`slot:${slot}`, {node: row});
        }
        if (pick) {
          head.append(el("span", "Locked", "tag locked-tag"));
          playerDetails(details, pick.player, "", standard, pick.draw);
        } else if (draftState) {
          const submit = playerID => () => mutate(() => draftCommand("pick", draftState,
            {slot, ...(playerID ? {player_id: playerID} : {})}, () => api.pick(draftState, slot, playerID)), "pick");
          // Never render the candidates for Pro, even if accidentally present.
          const [top, ...others] = standard ? draftState.draft.choices?.[slot] ?? [] : [];
          if (standard ? top : draftState.draft.eligible_slots?.includes(slot)) {
            const button = action(`Pick ${slot}`, `pick:${slot}:default`, submit(), {primary: true, slot});
            button.setAttribute("aria-label", top ? `Pick ${slot}: ${top.name}` : `Pick ${slot}`);
            head.append(button);
          } else {
            details.append(el("p", "No eligible player in this draw.", "slot-note"));
          }
          if (top) playerDetails(details, top, "Top choice: ", true);
          if (others.length) {
            const disclosure = el("details", null, "alternatives");
            const summary = el("summary", `See ${others.length} more ${others.length === 1 ? "player" : "players"}`);
            focusTargets.set(`alternatives:${slot}`, {node: summary, fallback: `slot:${slot}`});
            const options = el("ul");
            for (const player of others) {
              const option = el("li");
              playerDetails(option, player, "", true);
              const pick = action(`Pick ${player.name}`, `pick:${slot}:${player.id}`, submit(player.id), {slot, disclosure});
              pick.className += " pick-alternative";
              option.append(pick);
              options.append(option);
            }
            disclosure.append(summary, options);
            details.append(disclosure);
          }
        } else {
          details.append(el("p", "Open", "slot-note"));
        }
        list.append(row);
      }
      section.append(list);
      return section;
    }

    let selectedRoster = 0;

    function resultRosters(draft, result, opponent, standard) {
      const section = el("section", null, "h2h-result-rosters");
      const tablist = el("div", null, "h2h-roster-tabs");
      tablist.setAttribute("role", "tablist");
      tablist.setAttribute("aria-label", "Match rosters");
      const panels = [
        ["Your roster", draft.roster, drawCard("Your Franchise", team(draft.franchise), "h2h-result-franchise")],
        [`${displayName(opponent)}'s roster`, result.opponent_roster, result.opponent_franchise?.franchise
          ? drawCard("Opponent Franchise", team(result.opponent_franchise), "h2h-result-franchise") : null],
      ].map(([label, roster, franchise]) => {
        const panel = el("div");
        if (franchise) panel.append(franchise);
        panel.append(rosterView(label, roster, {standard}));
        return panel;
      });
      const tabs = ["Your roster", "Opponent roster"].map((label, index) => {
        const tab = el("button", label, "button secondary");
        tab.type = "button";
        tab.id = `h2h-roster-tab-${index}`;
        tab.setAttribute("role", "tab");
        tab.setAttribute("aria-controls", panels[index].id = `h2h-roster-panel-${index}`);
        panels[index].setAttribute("role", "tabpanel");
        panels[index].setAttribute("aria-labelledby", tab.id);
        panels[index].tabIndex = 0;
        focusTargets.set(`result-roster:${index}`, {node: tab});
        focusTargets.set(`result-roster-panel:${index}`, {node: panels[index], fallback: `result-roster:${index}`});
        tab.addEventListener("click", () => select(index));
        tab.addEventListener("keydown", event => {
          const next = {ArrowLeft: 1 - index, ArrowRight: 1 - index, Home: 0, End: 1};
          if (!Object.hasOwn(next, event.key)) return;
          event.preventDefault();
          select(next[event.key]);
          tabs[next[event.key]].focus();
        });
        return tab;
      });
      function select(index) {
        selectedRoster = index;
        tabs.forEach((tab, i) => {
          tab.setAttribute("aria-selected", String(index === i));
          tab.tabIndex = index === i ? 0 : -1;
          panels[i].hidden = index !== i;
        });
      }
      select(selectedRoster);
      tablist.append(...tabs);
      section.append(tablist, ...panels);
      return section;
    }

    function scorecard(result, opponent, ranked) {
      const card = el("section", null, "h2h-scorecard");
      const outcome = el("h3", result.winner === opponent ? "Opponent won" : "You won", "title is-4");
      const metrics = el("div", null, "h2h-result-metrics");
      const odds = el("div", null, "h2h-result-metric");
      const percentage = new Intl.NumberFormat(undefined, {style: "percent", maximumFractionDigits: 1});
      odds.append(el("p", "Your win probability", "eyebrow"), el("p", percentage.format(result.win_probability), "h2h-result-number"));
      metrics.append(odds);
      if (Number.isInteger(result.score_before) && Number.isInteger(result.score_after)) {
        const {score_before: before, score_after: after} = result;
        const delta = after - before;
        const rating = el("div", null, "h2h-result-metric");
        const label = el("div", null, "h2h-rating-label");
        const chip = el("span", `${delta > 0 ? "+" : ""}${delta}`, "h2h-rating-delta");
        chip.setAttribute("aria-label", `${delta > 0 ? "Gain" : delta < 0 ? "Loss" : "No change"}: ${Math.abs(delta)} points`);
        label.append(el("p", "Ranked score", "eyebrow"), chip);
        const transition = el("div", null, "h2h-rating-transition");
        const stage = (label, score, league) => {
          const block = el("div");
          block.append(el("p", label, "slot-note"), el("p", score.toLocaleString(), "h2h-result-number"));
          if (league) block.append(el("p", league, "slot-note"));
          return block;
        };
        const arrow = el("span", "→", "h2h-rating-arrow");
        arrow.setAttribute("aria-hidden", "true");
        transition.append(stage("Before", before, result.league_before), arrow, stage("After", after, result.league_after));
        rating.append(label, transition);
        metrics.append(rating);
      } else if (!ranked) {
        const note = isQuickPlay() ? "This result counts toward your Quick Play record, not your Pro Arena score." : "Unranked matches do not change your ranked score.";
        metrics.append(el("p", note, "slot-note"));
      }
      card.append(outcome, metrics);
      return card;
    }

    function restoreFocus(key, fallback) {
      // Don't steal focus from controls outside the panel that the user moved to.
      if (doc.activeElement && doc.activeElement !== doc.body && doc.activeElement !== root && doc.activeElement.isConnected) return;
      const {node, disclosure} = focusTargets.get(key) || {};
      if (node && !node.disabled) {
        if (disclosure) disclosure.open = true;
        node.focus();
      } else {
        const next = focusTargets.get(fallback)?.node;
        (next && !next.disabled ? next : heading).focus();
      }
    }

    function render() {
      updateBanner();
      const {opponent_ready: _ready, ...room} = state ?? {};
      const snapshot = JSON.stringify([room, blocked, refreshRequired, Boolean(readMessage)]);
      if (rendered === snapshot) {
        updateControls();
        return;
      }
      const focused = [...focusTargets].find(([, entry]) => entry.node === doc.activeElement);
      rendered = snapshot;
      controls = new Map();
      focusTargets = new Map();
      const nodes = [], rules = [];
      const quickLobby = mode() === "quickplay";
      const startLabel = quickLobby ? "Start Quick Play" : "Find a ranked match";
      const startMatch = quickLobby ? startQuickPlay : joinRanked;
      if (["idle", "settled"].includes(state?.status) && quickLobby) {
        rules.push(el("p", "No matchmaking wait · Play against a saved roster"));
        rules.push(el("p", "See player choices · No draft timer · Unranked"));
      } else if (["idle", "settled"].includes(state?.status)) {
        rules.push(el("p", mode() === "pro"
          ? "Pro Arena · Blind picks"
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
          const {draft} = state;
          const complete = draft.roster.every(slot => slot.pick);
          const standard = state.mode !== "pro";
          if (isQuickPlay()) buttons.append(action("Exit Quick Play", "exit", exitQuickPlay));
          if (standard) nodes.push(injuryKey());
          const {card, player} = draftPanels(draft, standard || complete, complete);
          const workspace = el("div", null, "draft-pick-workspace");
          const roster = el("div", null, "draft-roster-workspace");
          if (complete) roster.append(el("p", "Your roster is locked. Waiting for the result…", "completion"));
          roster.append(rosterView("Your roster", draft.roster, {draftState: state, standard, primaryRoster: true}));
          workspace.append(player, roster);
          nodes.push(card, workspace);
          break;
        }
        case "settled": {
          const {draft, result, opponent} = state;
          status.textContent = `${state.ranked ? "Ranked" : "Unranked"} ${modeName(state.mode)} match vs. ${displayName(opponent)} complete.`;
          nodes.push(scorecard(result, opponent, state.ranked), resultRosters(draft, result, opponent, state.mode !== "pro"));
          buttons.append(action(startLabel, "join", startMatch, {primary: true}));
          break;
        }
        case "idle":
          status.textContent = "";
          buttons.append(action(startLabel, "join", startMatch, {primary: true}));
          break;
        default:
          status.textContent = readMessage ? "Head-to-head status unknown." : "Loading head-to-head…";
      }
      if (readMessage) buttons.append(action("Retry status", "refresh", () => refresh(true)));
      const brief = el("div", null, "h2h-draft-brief");
      brief.append(...rules);
      const drafting = state?.status === "drafting";
      heading.textContent = drafting ? "Draft Room" : "Head-to-head";
      matchMode.hidden = !drafting;
      matchMode.textContent = drafting ? `${state.ranked ? "Ranked" : "Unranked"} · ${modeName(state.mode)}` : "";
      content.replaceChildren(...(rules.length ? [brief] : []), ...(buttons.children.length ? [buttons] : []), ...nodes);
      updateControls();
      if (focused) restoreFocus(focused[0], focused[1].fallback);
    }

    function schedule() {
      clearTimeout(poll);
      const readyForLive = isQuickPlay() ? state.status === "settled" : followQueue || state?.status !== "settled";
      if (active && !blocked && readyForLive) {
        poll = setTimeout(refresh, state?.status === "settled" ? settledPollDelay : pollDelay);
      }
    }

    function accept(next) {
      if (next.status !== "settled" || next.id !== state?.id) selectedRoster = 0;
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
        if (isQuickPlay() && state.status === "settled") {
          // Pending invitations can assign a live draft after a Quick Play
          // result. Do not replace the scorecard with idle or old live history.
          const live = await api.status(null, false, true);
          if (ticket === generation) {
            if (live.status === "drafting") accept(live);
            else { blocked = false; readMessage = ""; }
          }
          return;
        }
        // Auto-resume an active live draft, but keep old live results out of
        // the default Quick Play lobby. Explicit invitations still open.
        const next = await (!target || (followQueue && state?.status === "settled")
          ? api.status(state, !doc.hidden, mode() === "quickplay" && !target)
          : isQuickPlay() ? request(`${quickPlayURL}/status`, "GET") : api.match(target));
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

    async function mutate(send, operation, announce) {
      if (!active || busy || blocked || (operation && refreshRequired)) return;
      clearTimeout(poll);
      const ticket = ++generation;
      const focused = [...focusTargets].find(([, entry]) => entry.node === doc.activeElement);
      busy = true;
      announcement = actionMessage = readMessage = "";
      updateControls();
      try {
        const next = await send();
        if (ticket === generation) {
          accept(next);
          if (announce) announcement = announce(next);
        }
      } catch (error) {
        if (ticket !== generation) return;
        actionMessage = errorMessage(error, operation);
        if ([401, 403, 404].includes(error.status)) readFailed(error);
        const quick = isQuickPlay();
        if (operation && (quick ? error.code === "draft_revision_conflict" : [409, 422].includes(error.status))) {
          refreshRequired = true;
          try {
            const next = await (quick ? request(`${quickPlayURL}/status`, "GET") : api.match(target));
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
      rendered = announcement = actionMessage = readMessage = "";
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
      if (followQueue) onFollowQueue();
      root.replaceChildren(banner, title, status, feedback, content);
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
