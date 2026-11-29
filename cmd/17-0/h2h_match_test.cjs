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
  assert.match(root.find(node => node.className === 'draws').text, /Your Franchise.*Buffalo Bills.*Each player gets their own franchise draw.*Player Draw.*San Francisco 49ers/);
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

const httpError = status => Object.assign(new Error(`HTTP ${status}`), {status});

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
  const aliceUI = mount(t, async (path, method, body) => {
    const response = await alice.request(path, method, body);
    if (method === 'GET' && path.startsWith('/api/h2h/matches/')) matchReads++;
    return response;
  });
  await aliceUI.ui.start();
  await aliceUI.button('Find a ranked match').click();
  const assigned = await bob.request('/api/h2h/queue', 'POST');
  assert.equal(assigned.status, 'matched');
  const path = `/api/h2h/matches/${assigned.match_id}`;
  await aliceUI.button('Cancel search').click();
  assert.ok(aliceUI.root.text.includes(h2hDisplayName(bob.handle)));
  const initial = await alice.request(path);
  assert.ok(initial.draft.choices.WR2.length >= 2);
  const alternative = initial.draft.choices.WR2[1];
  const choice = aliceUI.button(`Pick ${alternative.name}`, 'WR2');
  async function waitFor(predicate) {
    const waitUntil = Date.now() + 5000;
    while (!predicate() && Date.now() < waitUntil) await new Promise(resolve => setTimeout(resolve, 25));
  }
  await waitFor(() => matchReads >= 2);
  assert.ok(matchReads >= 2, 'active view must poll the match');
  assert.equal(aliceUI.button(`Pick ${alternative.name}`, 'WR2'), choice, 'unchanged poll must keep the picker mounted');
  await aliceUI.button(`Pick ${alternative.name}`, 'WR2').click();
  const updated = await alice.request(path);
  assert.equal(updated.draft.revision, 1);
  assert.equal(updated.draft.roster.find(slot => slot.slot === 'WR2').pick.player.id, alternative.id);
  assert.doesNotMatch(aliceUI.root.text, /You won|Opponent won/);

  async function finish(request, view) {
    for (const {slot} of view.draft.roster.filter(row => !row.pick)) {
      view = await request(`${path}/pick`, 'POST', {slot, revision: view.draft.revision});
    }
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
  assert.ok(aliceUI.root.text.includes(`${(1000).toLocaleString()} Rookie League`));
  assert.ok(aliceUI.root.text.includes(`${h2hDisplayName(bob.handle)}'s roster`));
});
