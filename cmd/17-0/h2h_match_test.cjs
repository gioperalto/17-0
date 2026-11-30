const {test} = require('node:test');
const assert = require('node:assert/strict');
const {initH2HMatch} = require('./web/h2h-match.js');
const {h2hDisplayName} = require('./web/h2h-client.js');

class Element {
  constructor(ownerDocument, tagName) {
    Object.assign(this, {ownerDocument, tagName, children: [], textContent: '', listeners: {}, attributes: {}});
  }
  append(...children) { this.children.push(...children); }
  replaceChildren(...children) { this.children = children; }
  setAttribute(name, value) { this.attributes[name] = value; }
  addEventListener(type, listener) { this.listeners[type] = listener; }
  click() { if (!this.disabled) return this.listeners.click?.(); }
  focus() { this.ownerDocument.activeElement = this; }
  find(predicate) {
    return predicate(this) ? this : this.children.map(child => child.find(predicate)).find(Boolean);
  }
  get text() { return [this.textContent, ...this.children.map(child => child.text)].join(' '); }
}

const matchPath = '/api/h2h/matches/0123456789abcdef0123456789abcdef';
const franchise = {franchise: 'BUF', name: 'Buffalo Bills', season: 1990};
const draw = {franchise: 'SF', name: 'San Francisco 49ers', season: 1994};
const candidates = [{id: 'top-wr', name: 'Top Receiver', rating: 92, injury_risk: 'low'}, {id: 'other-wr', name: 'Other Receiver', rating: 0}];
const roster = ['QB', 'RB', 'WR1', 'WR2', 'TE', 'D/ST', 'K'].map(slot => ({slot, pick: null}));
function match(changes = {}) {
  return {
    id: matchPath.split('/').at(-1), status: 'drafting', ranked: true, opponent: 'Visitor-42',
    deadline: new Date(Date.now() + 60_000).toISOString(), opponent_ready: false,
    draft: {franchise, draw, roster, choices: {WR2: candidates}, revision: 0}, ...changes,
  };
}
function mount(t, request, options) {
  const document = {createElement: tag => new Element(document, tag)};
  const root = document.createElement('section');
  const ui = initH2HMatch(root, request, options);
  t.after(() => ui.stop());
  const button = (label, slot) => root.find(node => node.tagName === 'button' && node.textContent === label &&
    (!slot || node.attributes['aria-label'] === `${label} for ${slot}` ||
      (label === `Pick ${slot}` && node.attributes['aria-label']?.startsWith(label))));
  return {root, ui, button};
}


test('Quick Play starts without a live join or timer and submits its opaque token', async t => {
  const calls = [];
  const draft = match({mode: 'quickplay', ranked: false, opponent: 'House roster', opponent_ready: true,
    deadline: null, token: 'opaque-token', wait_seconds: 0});
  const {root, ui, button} = mount(t, async (path, method, body) => {
    calls.push([path, method, body]);
    if (path === '/api/h2h/queue') return {status: 'settled', match_id: draft.id};
    if (path === '/api/quickplay/match') return draft;
    if (path === '/api/quickplay/match/pick') return {...draft, token: 'new-token'};
    throw new Error('unexpected call');
  }, {mode: () => 'quickplay'});
  await ui.start();
  assert.match(root.text, /No matchmaking wait/);
  await button('Start Quick Play').click();
  assert.match(root.text, /House roster/i);
  assert.match(root.text, /Quick Play/);
  assert.equal(root.find(node => node.attributes.role === 'timer').hidden, true);
  await button('Pick WR2', 'WR2').click();
  assert.deepEqual(calls, [
    ['/api/h2h/queue', 'GET', undefined],
    ['/api/quickplay/match', 'GET', undefined],
    ['/api/quickplay/match/pick', 'POST', {token: 'opaque-token', revision: 0, slot: 'WR2'}],
  ]);
});

test('Quick Play refreshes stale picks without replaying them and can exit the current draft', async t => {
  const calls = [];
  const base = match({mode: 'quickplay', ranked: false, opponent: 'House roster', token: 'initial'});
  let starts = 0;
  const {ui, button} = mount(t, async (path, method, body) => {
    calls.push([path, method, body]);
    if (path === '/api/h2h/queue') return {status: 'idle'};
    if (path === '/api/quickplay/match') { starts++; return base; }
    if (path === '/api/quickplay/match/status') return {...base, token: 'fresh', draft: {...base.draft, revision: 1}};
    if (path.endsWith('/pick')) throw Object.assign(new Error('stale'), {status: 409, code: 'draft_revision_conflict'});
    if (path.endsWith('/abandon')) return null;
    throw new Error('unexpected request');
  }, {mode: () => 'quickplay'});
  await ui.start();
  await button('Start Quick Play').click();
  await button('Pick WR2', 'WR2').click();
  assert.equal(starts, 1);
  assert.deepEqual(calls.at(-1), ['/api/quickplay/match/status', 'GET', undefined]);
  assert.equal(calls.filter(([p]) => p.endsWith('/pick')).length, 1);
  await button('Exit Quick Play').click();
  assert.deepEqual(calls.at(-1), ['/api/quickplay/match/abandon', 'POST', {token: 'fresh'}]);
  assert.ok(button('Start Quick Play'));
});

test('a settled Quick Play result stays visible until a live match is assigned', async t => {
  t.mock.timers.enable({apis: ['setTimeout', 'setInterval']});
  const quick = match({id: 'quick', mode: 'quickplay', opponent: 'House roster', token: 'initial', ranked: false});
  const settled = {...quick, status: 'settled', result: {winner: 'You', win_probability: 0.5, opponent_roster: roster}};
  let activeLive = false, reads = 0;
  const {ui, root, button} = mount(t, async path => {
    if (path === '/api/h2h/queue') {
      reads++;
      return activeLive ? {status: 'matched', match_id: match().id} : {status: 'idle'};
    }
    if (path === '/api/quickplay/match') return quick;
    if (path === '/api/quickplay/match/pick') return settled;
    if (path === matchPath) return match({mode: 'pro'});
    throw new Error('unexpected request');
  }, {mode: () => 'quickplay'});
  await ui.start();
  await button('Start Quick Play').click();
  await button('Pick WR2', 'WR2').click();
  t.mock.timers.tick(5000);
  await new Promise(setImmediate);
  assert.equal(reads, 2);
  assert.match(root.text, /Quick Play match.*complete/);
  assert.match(root.text, /counts toward your Quick Play record/);
  activeLive = true;
  t.mock.timers.tick(5000);
  await new Promise(setImmediate);
  assert.match(root.text, /Ranked · Pro Arena/);
});

test('starting the queue after stopping an invitation clears the explicit resume target', async t => {
  let followsQueue = 0;
  const {ui} = mount(t, async path => path === matchPath ? match() : {status: 'idle'}, {
    onFollowQueue() { followsQueue++; },
  });
  await ui.openMatch(match().id);
  assert.equal(followsQueue, 0);
  ui.stop();
  await ui.start();
  assert.equal(followsQueue, 1);
});

test('resume a match and lock a non-default receiver by its current revision and stable ID', async t => {
  const draft = match();
  const calls = [];
  const {root, ui, button} = mount(t, async (path, method, body) => {
    calls.push([path, method, body]);
    if (path === '/api/h2h/queue') return {status: 'matched', match_id: draft.id};
    if (path === matchPath) return draft;
    const committed = roster.map(slot => slot.slot === 'WR2' ? {...slot, pick: {draw, player: candidates[1]}} : slot);
    return match({draft: {...draft.draft, revision: 1, roster: committed, choices: {}}});
  });
  await ui.start();
  assert.match(root.text, /Buffalo Bills/);
  assert.match(root.text, /San Francisco 49ers/);
  assert.match(root.text, /Visitor 42/);
  const board = root.find(node => node.className === 'draft-board');
  const receiver = board.children[3];
  const franchiseCard = root.find(node => node.className?.includes('draft-franchise-card'));
  const workspace = root.find(node => node.className === 'draft-pick-workspace');
  assert.match(franchiseCard.text, /Your Franchise.*Buffalo Bills.*Each player gets their own franchise draw/);
  assert.match(workspace.children[0].text, /Player Draw.*San Francisco 49ers/);
  assert.match(workspace.children[1].text, /Your roster/);
  assert.match(root.text, /0 \/ 7 locked/);
  assert.match(receiver.text, /Top choice: Top Receiver.*92 \/ 100/);
  assert.equal(receiver.find(node => node.attributes['aria-label'] === 'Injury risk: low').tagName, 'span');
  const alternatives = receiver.find(node => node.tagName === 'details');
  assert.match(alternatives.text, /See 1 more player.*Other Receiver.*0 \/ 100/);
  await button('Pick Other Receiver', 'WR2').click();
  assert.deepEqual(calls, [
    ['/api/h2h/queue', 'GET', undefined], [matchPath, 'GET', undefined],
    [`${matchPath}/pick`, 'POST', {revision: 0, slot: 'WR2', player_id: 'other-wr'}],
  ]);
  assert.match(root.text, /WR2.*Locked.*Other Receiver/);
  assert.match(root.text, /1 \/ 7 locked/);
  assert.equal(button('Pick Other Receiver'), undefined);
});

test('Pro picks submit only the slot and do not show player choices', async t => {
  const draft = match({mode: 'pro'});
  draft.draft.eligible_slots = ['WR2'];
  const {root, ui, button} = mount(t, async (_path, method, body) => {
    if (method === 'POST') assert.deepEqual(body, {revision: 0, slot: 'WR2'});
    return draft;
  });
  await ui.openMatch(draft.id);
  assert.doesNotMatch(root.text, /Top Receiver|Other Receiver/);
  assert.equal(button('Pick QB'), undefined);
  await button('Pick WR2').click();
});

test('opponent readiness and countdown update without remounting the draft', async t => {
  t.mock.timers.enable({apis: ['Date', 'setTimeout', 'setInterval'], now: 1000});
  const draft = match();
  let reads = 0;
  const {root, ui, button} = mount(t, async () => ++reads === 1 ? draft : {...draft, opponent_ready: true});
  await ui.openMatch(draft.id);
  const banner = root.find(node => node.className === 'h2h-match-banner');
  const clock = banner.find(node => node.attributes.role === 'timer');
  const choice = button('Pick Other Receiver', 'WR2');
  const disclosure = root.find(node => node.className === 'alternatives');
  disclosure.open = true;
  choice.focus();
  assert.match(banner.text, /vs\. Visitor 42.*60s left.*Opponent is drafting/);
  t.mock.timers.tick(2000);
  await Promise.resolve();
  assert.equal(reads, 2);
  assert.match(banner.text, /58s left.*Opponent is ready/);
  assert.match(banner.find(node => node.attributes.role === 'status').className, /is-ready/);
  assert.equal(banner.find(node => node.attributes.role === 'timer'), clock);
  assert.equal(button('Pick Other Receiver', 'WR2'), choice);
  assert.equal(disclosure.open, true);
  assert.equal(root.ownerDocument.activeElement, choice);
});

test('franchise detail stays hidden in Pro until your roster locks', async t => {
  const pending = match({mode: 'pro'});
  Object.assign(pending.draft, {
    eligible_slots: ['WR2'], division: {name: 'AFC East', difficulty: 'easy'},
    franchise_ratings: {overall: 80, ownership: 50, talent: 90, coaching: 86, ownership_estimated: true},
    leadership: {coaches: [{name: 'Example Coach'}]},
  });
  const filled = roster.map(row => ({...row, pick: {draw, player: candidates[0]}}));
  const {root, ui, button} = mount(t, async (_path, method) => method === 'POST' ? {
    ...pending, draft: {...pending.draft, roster: filled, draw: null}, opponent_ready: true,
  } : pending);
  await ui.openMatch(pending.id);
  assert.match(root.text, /AFC East/);
  assert.doesNotMatch(root.text, /Example Coach|Ownership|Easy|Injury risk/);
  await button('Pick WR2').click();
  assert.match(root.text, /Overall: .*80 \/ 100.*Limited prior-game evidence for Ownership.*Example Coach/);
  assert.match(root.text, /7 \/ 7 locked/);
  assert.match(root.text, /Waiting for the result/);
  assert.doesNotMatch(root.text, /You won|Opponent won|Visitor 42's roster/);
  assert.equal(root.find(node => node.attributes['aria-label'] === 'Injury risk: low'), undefined);
});

const httpError = (status, code) => Object.assign(new Error(`HTTP ${status}`), {status, code});

function rerollDraft(changes = {}) {
  const pending = match(changes);
  pending.draft = {rerolls_used: {}, franchise_locked: false, ...pending.draft};
  return pending;
}

test('rerolls use the current revision, disable draft actions while pending, and render the new draw', async t => {
  const draft = rerollDraft();
  const updatedDraw = {franchise: 'SF', name: 'San Francisco 49ers', season: 1989};
  const calls = [];
  let finish;
  const {root, ui, button} = mount(t, async (path, method, body) => {
    calls.push([path, method, body]);
    if (method === 'GET') return draft;
    return new Promise(resolve => { finish = resolve; });
  });
  await ui.openMatch(draft.id);
  const reroll = (group, axis) => root.find(node => node.id === `h2h-reroll-${group}_${axis}`);
  assert.match(root.text, /franchise locks.*first.*pick/i);
  assert.match(reroll('franchise', 'team').attributes['aria-label'], /Franchise/);
  const year = reroll('player', 'year');
  year.focus();
  const pending = year.click();
  for (const control of [year, reroll('franchise', 'team'), reroll('franchise', 'year'), reroll('player', 'team'), button('Pick WR2')]) {
    assert.equal(control.disabled, true);
  }
  await year.click();
  finish({...draft, draft: {...draft.draft, revision: 1, draw: updatedDraw, rerolls_used: {player_year: true}, choices: {WR2: [{id: 'new-wr', name: 'New Receiver'}]}}});
  await pending;
  assert.deepEqual(calls, [[matchPath, 'GET', undefined], [`${matchPath}/reroll`, 'POST', {revision: 0, control: 'player_year'}]]);
  assert.match(root.text, /Player Draw year rerolled: 1989 San Francisco 49ers/);
  assert.match(root.text, /Top choice: New Receiver/);
  assert.doesNotMatch(root.text, /Top Receiver|Other Receiver/);
  assert.match(reroll('player', 'year').text, /Used/);
  assert.equal(reroll('player', 'year').disabled, true);
  assert.equal(reroll('player', 'team').disabled, false);
  assert.equal(root.ownerDocument.activeElement, reroll('player', 'team'));
});

test('a stale reroll requires fresh state before another draft action', async t => {
  const initial = rerollDraft({mode: 'pro'});
  initial.draft.eligible_slots = ['WR2'];
  const committed = roster.map(row => row.slot === 'QB' ? {...row, pick: {player: {name: 'Locked QB'}, draw}} : row);
  const locked = {...initial, draft: {...initial.draft, revision: 1, franchise_locked: true, roster: committed}};
  let reads = 0;
  const posts = [];
  const {root, ui, button} = mount(t, async (path, method, body) => {
    if (method === 'GET') {
      if (++reads === 1) return initial;
      if (reads === 2) throw httpError(503);
      return locked;
    }
    posts.push([path, body]);
    if (posts.length === 1) throw httpError(409, 'draft_revision_conflict');
    return {...locked, draft: {...locked.draft, revision: 2, rerolls_used: {player_year: true}}};
  });
  const reroll = control => root.find(node => node.id === `h2h-reroll-${control}`);
  await ui.openMatch(initial.id);
  await reroll('franchise_team').click();
  assert.equal(reroll('player_year').disabled, true);
  assert.equal(button('Pick WR2').disabled, true);
  await button('Retry status').click();
  assert.equal(reroll('franchise_team').disabled, true);
  assert.match(reroll('franchise_year').text, /Locked/);
  assert.match(root.text, /Franchise locked after your first pick/);
  assert.equal(reroll('player_year').disabled, false);
  await reroll('player_year').click();
  assert.doesNotMatch(root.text, /Top Receiver|Other Receiver/);
  assert.deepEqual(posts, [
    [`${matchPath}/reroll`, {revision: 0, control: 'franchise_team'}],
    [`${matchPath}/reroll`, {revision: 1, control: 'player_year'}],
  ]);
});

test('no eligible reroll alternative does not spend the control or change the draw', async t => {
  const draft = rerollDraft();
  const {root, ui, button} = mount(t, async (_path, method) => {
    if (method === 'POST') throw httpError(409, 'no_reroll_alternative');
    return draft;
  });
  await ui.openMatch(draft.id);
  const control = button('Reroll team');
  control.focus();
  await control.click();
  assert.match(root.text, /no eligible alternative.*not spent/i);
  assert.match(root.text, /1990 Buffalo Bills.*1994 San Francisco 49ers.*Top Receiver/);
  assert.equal(button('Reroll team').disabled, false);
  assert.equal(root.ownerDocument.activeElement, button('Reroll team'));
});

test('a stale revision refreshes the draft without replaying the rejected pick', async t => {
  const draft = match();
  let reads = 0;
  let posts = 0;
  let failPick;
  const {root, ui, button} = mount(t, async (path, method, body) => {
    assert.equal(path, method === 'GET' ? matchPath : `${matchPath}/pick`);
    if (method === 'GET') {
      if (++reads === 1) return draft;
      return match({draft: {...draft.draft, revision: 1, choices: {WR2: [{id: 'new', name: 'New Receiver'}]}}});
    }
    posts++;
    assert.deepEqual(body, {revision: 0, slot: 'WR2', player_id: 'other-wr'});
    return new Promise((_, reject) => { failPick = () => reject(httpError(409)); });
  });
  await ui.openMatch(draft.id);
  const pending = button('Pick Other Receiver').click();
  assert.equal(button('Pick Other Receiver').disabled, true);
  assert.equal(button('Pick WR2', 'WR2').disabled, true);
  await button('Pick Other Receiver').click();
  failPick();
  await pending;
  assert.equal(posts, 1);
  assert.equal(reads, 2);
  assert.match(root.text, /draft changed/);
  assert.equal(button('Pick WR2', 'WR2').disabled, false);
  assert.match(root.text, /Top choice: New Receiver/);
});

test('a zero local clock does not block picks or manufacture a result', async t => {
  const draft = match({deadline: new Date(0).toISOString()});
  const {root, ui, button} = mount(t, async (_path, method, body) => {
    if (method === 'GET') return draft;
    assert.deepEqual(body, {slot: 'WR2', revision: 0});
    return match({status: 'settled', draft: {...draft.draft, draw: null, choices: {}}, result: {
      winner: 'Visitor-42', win_probability: 0,
      opponent_franchise: {franchise: 'MIA', name: 'Miami Dolphins', season: 1984},
      opponent_roster: roster.map((r,i) => i ? r : {...r, pick: {draw, player: candidates[0]}}),
      score_before: 1000, score_after: 984, league_before: 'Rookie League', league_after: 'Garbage Time',
    }});
  });
  await ui.openMatch(draft.id);
  assert.match(root.text, /0s left.*Server is closing the draft/);
  assert.doesNotMatch(root.text, /You won|Opponent won|Visitor 42's roster/);
  await button('Pick WR2', 'WR2').click();
  assert.match(root.text, /Opponent won/);
  const scorecard = root.find(node => node.className === 'h2h-scorecard');
  assert.match(scorecard.text, /Your win probability/);
  assert.ok(scorecard.text.includes(new Intl.NumberFormat(undefined, {style: 'percent', maximumFractionDigits: 1}).format(0)));
  assert.match(scorecard.text, /Ranked score.*-16/);
  assert.ok(scorecard.text.includes(`${(1000).toLocaleString()} Rookie League`));
  assert.ok(scorecard.text.includes(`${(984).toLocaleString()} Garbage Time`));
  const tabs = root.find(node => node.attributes.role === 'tablist').children;
  const panels = tabs.map(tab => root.find(node => node.id === tab.attributes['aria-controls']));
  assert.deepEqual(panels.map(panel => panel.hidden), [false, true]);
  assert.match(panels[0].text, /1990 Buffalo Bills/);
  assert.doesNotMatch(panels[0].text, /Miami Dolphins|Top Receiver/);
  assert.match(panels[1].text, /1984 Miami Dolphins.*Top Receiver/);
  assert.doesNotMatch(panels[1].text, /Buffalo Bills/);
  assert.doesNotMatch(root.text, /No further draws/);
  tabs[0].listeners.keydown({key: 'ArrowRight', preventDefault() {}});
  assert.equal(tabs[1].ownerDocument.activeElement, tabs[1]);
  assert.equal(tabs[1].attributes['aria-selected'], 'true');
  assert.deepEqual(panels.map(panel => panel.hidden), [true, false]);
  tabs[0].click();
  assert.deepEqual(panels.map(panel => panel.hidden), [false, true]);
  assert.match(root.text, /Standard · See player choices/);
  assert.match(root.text, /Visitor 42's roster/);
  assert.equal(root.find(node => node.className === 'h2h-match-banner').hidden, true);
});

test('focus stays in the selected roster panel when polling fails', async t => {
  t.mock.timers.enable({apis: ['setTimeout', 'setInterval']});
  const settled = match({status: 'settled', result: {winner: 'Visitor-42', win_probability: 0.146, opponent_roster: roster}});
  let polls = 0;
  const {root, ui, button} = mount(t, async path => {
    if (path === matchPath) return settled;
    if (++polls > 1) throw httpError(503);
    return {status: 'matched', match_id: settled.id};
  });
  await ui.start();
  button('Opponent roster').click();
  const panel = () => root.find(node => node.id === 'h2h-roster-panel-1');
  const original = panel();
  original.focus();
  t.mock.timers.tick(5000);
  await new Promise(setImmediate);
  assert.equal(polls, 2);
  assert.match(root.text, /temporarily unavailable/);
  assert.notEqual(panel(), original);
  assert.equal(panel().hidden, false);
  assert.equal(root.ownerDocument.activeElement, panel());
});

test('settled roster tabs show franchise year and name without draft detail', async t => {
  const draft = rerollDraft({status: 'settled', result: {winner: 'Visitor-42', win_probability: 0.146, opponent_roster: roster,
    opponent_franchise: {franchise: 'MIA', name: 'Miami Dolphins', season: 1984}}});
  Object.assign(draft.draft, {
    division: {name: 'AFC East', difficulty: 'easy'},
    franchise_ratings: {overall: 80, ownership: 50, talent: 90, coaching: 86},
    leadership: {coaches: [{name: 'Example Coach'}]},
  });
  const {root, ui, button} = mount(t, async () => draft);
  await ui.openMatch(draft.id);
  const panel = index => root.find(node => node.id === `h2h-roster-panel-${index}`);
  assert.match(panel(0).text, /Your Franchise.*1990 Buffalo Bills.*Your roster/);
  assert.doesNotMatch(panel(0).text, /AFC East|Overall|Ownership|Leadership|Example Coach|Player Draw|Reroll/);
  button('Opponent roster').click();
  assert.equal(panel(1).hidden, false);
  assert.match(panel(1).text, /Opponent Franchise.*1984 Miami Dolphins.*Visitor 42's roster/);
  assert.doesNotMatch(panel(1).text, /Buffalo Bills|Player Draw|Reroll/);
});

test('players with the same display name see the result from their own perspective', async t => {
  const winner = 'velvet-blitz-deadbeef', loser = 'velvet-blitz-12345678';
  for (const [opponent, label] of [[loser, 'You won'], [winner, 'Opponent won']]) {
    const state = match({status: 'settled', opponent, result: {winner, win_probability: 0.5, opponent_roster: roster}});
    const {root, ui} = mount(t, async () => state);
    await ui.openMatch(state.id);
    assert.ok(root.text.includes(label));
  }
});

test('stopping ignores a late response from a previously opened match', async t => {
  let returnMatch;
  const {root, ui} = mount(t, async path => {
    if (path === matchPath) return new Promise(resolve => { returnMatch = resolve; });
    return {status: 'idle'};
  });
  const pending = ui.openMatch(match().id);
  ui.stop();
  assert.deepEqual(root.children, []);
  await ui.start();
  returnMatch(match());
  await pending;
  assert.match(root.text, /Find a ranked match/);
  assert.doesNotMatch(root.text, /Visitor 42/);
});

// Point at an isolated loopback instance with at least two WR choices per draw.
const origin = process.env.H2H_TEST_ORIGIN;
// The historical rollback harness targets a pre-Quick Play activation binary.
const legacyRerolls = process.env.H2H_TEST_LEGACY_REROLLS === "1";
test('two clients draft and settle through the real HTTP handlers', {skip: !origin, timeout: 15000}, async t => {
  async function account() {
    const created = await fetch(`${origin}/api/identity/create`, {
      method: 'POST', headers: {'Content-Type': 'application/json', Origin: origin}, body: '{}',
    });
    assert.equal(created.status, 201);
    const cookie = created.headers.getSetCookie()[0].split(';')[0];
    const {handle} = await created.json();
    return {handle, async request(path, method = 'GET', body) {
      const headers = {Cookie: cookie, Origin: origin};
      if (body !== undefined) headers['Content-Type'] = 'application/json';
      const response = await fetch(origin + path, {method, headers, body: JSON.stringify(body)});
      if (!response.ok) throw httpError(response.status);
      assert.equal(response.headers.get('Cache-Control'), 'no-store');
      return response.json();
    }};
  }
  assert.ok(['127.0.0.1', 'localhost', '[::1]'].includes(new URL(origin).hostname), 'use a disposable loopback server');
  const [alice, bob] = await Promise.all([account(), account()]);
  let matchReads = 0;
  const liveQueue = legacyRerolls ? '/api/h2h/queue' : '/api/h2h/queue?mode=pro';
  const aliceUI = mount(t, async (path, method, body) => {
    const response = await alice.request(path === '/api/h2h/queue' ? liveQueue : path, method, body);
    if (method === 'GET' && path.startsWith('/api/h2h/matches/')) matchReads++;
    return response;
  }, {mode: () => legacyRerolls ? 'standard' : 'pro'});
  await aliceUI.ui.start();
  await aliceUI.button('Find a ranked match').click();
  const assigned = await bob.request(liveQueue, 'POST');
  assert.equal(assigned.status, 'matched');
  const path = `/api/h2h/matches/${assigned.match_id}`;
  await aliceUI.button('Cancel search').click();
  assert.ok(aliceUI.root.text.includes(h2hDisplayName(bob.handle)));
  let current = await alice.request(path);
  let slot, label, chosenId;
  if (legacyRerolls) {
    const before = current;
    await aliceUI.root.find(node => node.id === 'h2h-reroll-franchise_team').click();
    current = await alice.request(path);
    assert.equal(current.draft.revision, before.draft.revision + 1);
    assert.equal(current.draft.rerolls_used.franchise_team, true);
    assert.equal(current.draft.franchise.season, before.draft.franchise.season);
    assert.notEqual(current.draft.franchise.franchise, before.draft.franchise.franchise);
    assert.deepEqual(current.draft.draw, before.draft.draw);
    slot = Object.keys(current.draft.choices).find(key => current.draft.choices[key].length >= 2);
    assert.ok(slot);
    const player = current.draft.choices[slot][1];
    label = `Pick ${player.name}`;
    chosenId = player.id;
  } else {
    assert.equal(current.mode, 'pro');
    assert.deepEqual(current.draft.choices, {});
    slot = current.draft.eligible_slots[0];
    assert.ok(slot);
    label = `Pick ${slot}`;
  }
  const choice = aliceUI.button(label, slot);
  async function waitFor(predicate) {
    const waitUntil = Date.now() + 5000;
    while (!predicate() && Date.now() < waitUntil) await new Promise(resolve => setTimeout(resolve, 25));
  }
  await waitFor(() => matchReads >= 2);
  assert.ok(matchReads >= 2, 'active view must poll the match');
  assert.ok(choice);
  assert.equal(aliceUI.button(label, slot), choice, 'unchanged poll must keep the picker mounted');
  await choice.click();
  const updated = await alice.request(path);
  assert.equal(updated.draft.revision, current.draft.revision + 1);
  const committed = updated.draft.roster.find(row => row.slot === slot).pick.player.id;
  assert.ok(committed);
  if (legacyRerolls) {
    assert.equal(committed, chosenId);
    assert.equal(aliceUI.root.find(node => node.id === 'h2h-reroll-franchise_year').disabled, true);
    assert.equal(aliceUI.root.find(node => node.id === 'h2h-reroll-player_year').disabled, false);
  }
  assert.doesNotMatch(aliceUI.root.text, /You won|Opponent won/);

  async function finish(request, view) {
    for (let i = 0; i < 7; i++) {
      const eligible = legacyRerolls ? Object.keys(view.draft.choices) : view.draft.eligible_slots;
      if (!eligible.length) break;
      view = await request(`${path}/pick`, 'POST', {slot: eligible[0], revision: view.draft.revision});
    }
    assert.ok(view.draft.roster.every(row => row.pick));
    return view;
  }
  await finish(bob.request, await bob.request(path));
  const settled = await finish(alice.request, updated);
  assert.equal(settled.status, 'settled');
  const bobResult = await bob.request(path);
  assert.deepEqual(settled.result.opponent_franchise, bobResult.draft.franchise);
  assert.deepEqual(bobResult.result.opponent_franchise, settled.draft.franchise);
  const winner = settled.result.winner === alice.handle ? 'You won' : 'Opponent won';
  await waitFor(() => aliceUI.root.text.includes(winner));
  assert.ok(aliceUI.root.text.includes(winner), 'active view must poll for settlement');
  aliceUI.ui.stop();
  await aliceUI.ui.start();
  assert.ok(aliceUI.root.text.includes(winner), 'settled result must resume after reopening');
  assert.match(aliceUI.root.text, /Ranked score/);
  assert.equal(settled.result.score_before, 1000);
  assert.ok(settled.result.league_before);
  assert.ok(aliceUI.root.text.includes(`${settled.result.score_before.toLocaleString()} ${settled.result.league_before}`));
  assert.ok(aliceUI.root.text.includes(`${h2hDisplayName(bob.handle)}'s roster`));
  assert.equal(aliceUI.root.find(node => node.id?.startsWith('h2h-reroll-')), undefined);
});
