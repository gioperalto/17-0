const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const test = require('node:test');
const src = fs.readFileSync(`${__dirname}/web/trophies.js`, 'utf8');
const logic = vm.runInNewContext(src + '\n;({ trophyState, recordTrophies, trophyWeek, trophyURL, restoreTrophyBackup })', { URL });
const now = 1000;
const origin = 'https://17-0.top';

test('account migration sends only unexpired known browser trophies with no share proofs', () => {
  const prepare = vm.runInNewContext(src + '\n;trophyAccountImport', {URL});
  const state = {earned: {
    elite: {until: now + 1, url: 'private-proof', revealOwner: 'private-owner'},
    pro: {until: now}, unknown: {until: now + 100},
    perfect: {until: now + logic.trophyWeek + 1},
  }, theme: 'emerald'};
  assert.equal(JSON.stringify(prepare(state, now)), JSON.stringify({version: 1, earned: {elite: {until: now + 1}}}));
});

test('unlocks once per seven days, loses equipped theme exactly at expiry, then can earn it again', () => {
  const state = logic.trophyState(null, now, origin);
  const award = {id: 'winless', name: 'The Reverse Sweep', theme: 'reverse'};
  assert.equal(logic.recordTrophies(state, [award, award], now, origin).length, 1);
  state.theme = 'reverse';
  assert.equal(logic.recordTrophies(state, [award], now + 1, origin).length, 0);
  const boundary = now + logic.trophyWeek;
  assert.equal(logic.trophyState(state, boundary - 1, origin).theme, 'reverse');
  const expired = logic.trophyState(state, boundary, origin);
  assert.equal(expired.theme, 'light');
  assert.equal(Object.keys(expired.earned).length, 0);
  assert.equal(logic.recordTrophies(expired, [award], boundary, origin).length, 1);
});

test('browser progression keeps no roster data and rejects invalid share destinations', () => {
  const state = logic.trophyState({earned: {constructor: {until: 2000}, elite: {until: Infinity}}, theme: 'emerald'}, now, origin);
  assert.equal(state.theme, 'light');
  assert.equal(Object.keys(state.earned).length, 0);
  for (const url of ['javascript:alert(1)', 'https://bad.test/achievements/perfect', origin + '/share/standard/17', origin + '/achievements/elite#hi']) {
    assert.equal(logic.trophyURL(url, origin, 'elite'), '');
  }
  const url = origin + '/achievements/elite?proof=' + 'A'.repeat(43);
  const award = {id: 'elite', name: 'All-Pro Assembly', token: 'private', url};
  logic.recordTrophies(state, [award], now, origin);
  assert.deepEqual(Object.keys(state.earned.elite).sort(), ['until', 'url']);
  assert.equal(state.earned.elite.url, url);
});

test('achievement sharing accepts only the configured origin, exact path and single proof parameter', () => {
  const localOrigin = 'http://127.0.0.1:8080';
  const query = '?proof=' + 'A'.repeat(43);
  for (const [trusted, alternate] of [[origin, 'https://alternate.test'], [localOrigin, 'http://localhost:8080']]) {
    const path = '/achievements/elite';
    assert.ok(logic.trophyURL(trusted + path + query, trusted, 'elite') === trusted + path + query);
    for (const url of [alternate + path + query, trusted + '/achievements/perfect' + query,
      trusted + '/achievements/%65lite' + query, trusted + '/x/../achievements/elite' + query,
      trusted + path, trusted + path + '?proof=short', trusted + path + query + '&proof=extra',
      trusted + path + query + '#', trusted + path + query + '=', trusted + path + query.replace('A', '%41'),
      trusted.replace('://', '://user@') + path + query]) {
      assert.ok(logic.trophyURL(url, trusted, 'elite') === '', 'rejected noncanonical destination');
    }
  }
});

const rosterAward = {id: 'homecoming', name: 'Homecoming'};
const seasonAward = {id: 'winless', name: 'The Reverse Sweep'};
const result = {wins: 0, losses: 17, recap: 'Recap', achievements: [seasonAward]};
const pair = {season: 2002, name: 'Houston Texans'};
const completed = {complete: true, token: 'fixture', mode: 'pro', franchise: pair, roster: [], rerolls_used: {}, achievements: [rosterAward]};

function draftWithTrophies(outcome = {ok: true, body: {...completed, results: result}}, blockStorage = false, shared = {}, platform = {}) {
  const nodes = new Map();
  const make = () => ({
    textContent: '', children: [], listeners: {}, dataset: {}, open: false, click() {},
    addEventListener(type, callback) { this.listeners[type] = callback; },
    append(...children) { this.children.push(...children); },
    replaceChildren(...children) { this.children = children; },
    setAttribute() {}, removeAttribute() {}, focus() { document.activeElement = this; }, select() { this.selected = true; },
    closest() { return null; }, contains() { return false; }, querySelectorAll() { return []; },
    close() { this.open = false; },
    showModal() {
      assert.ok(!['trophy-room', 'results-dialog', 'unlock-dialog'].some((id) => get(id)?.open), 'must not stack dialogs');
      this.open = true;
    },
  });
  const get = (id) => {
    if (platform.noSolo && ["results-storage-warning", "results-dialog"].includes(id)) return null;
    if (!nodes.has(id)) nodes.set(id, make());
    return nodes.get(id);
  };
  const document = {getElementById: get, querySelector: () => ({content: origin}), createElement: make, documentElement: make(), body: make()};
  document.activeElement = document.body;
  let pick;
  const events = {};
  let backup;
  const delays = [];
  const wireResponse = (body, ok = true) => ({ok, json: async () => body});
  const context = vm.createContext({
    URL: class extends URL { static createObjectURL(blob) { backup = blob; return "blob:test"; } }, Blob,
    AbortSignal, AbortController, document, addEventListener(type, fn) { events[type] = fn; }, ...platform,
    clearTimeout() {}, setTimeout(callback, delay) { if (delay < 5000) delays.push(callback); },
    localStorage: {getItem: () => shared.stored ?? null, setItem: (_, value) => { if (blockStorage) throw new Error("Test storage blocked"); shared.stored = value; }},
    sessionStorage: {getItem: key => shared[key] ?? null, setItem: (key, value) => { shared[key] = value; }, removeItem: key => { delete shared[key]; }},
    fetch: async (url, options) => {
      platform.observeRequest?.(url, options);
      if (url === '/api/achievements') return wireResponse([rosterAward, seasonAward]);
      if (url === '/api/draft/pick') {
        await platform.beforePickReply?.();
        return wireResponse(pick);
      }
      if (url === '/api/draft/results') return wireResponse(outcome.body, outcome.ok);
      if (url.startsWith('/api/identity/trophies?handle=')) return wireResponse(await platform.accountTrophies?.(url) ?? []);
      if (url.startsWith('/api/h2h/profiles/')) return wireResponse(await platform.profile?.(url));
      assert.fail(`Unexpected fetch: ${url}`);
    },
  });
  const run = (code) => vm.runInContext(code, context);
  run(src);
  if (!platform.noSolo) {
    run(fs.readFileSync(`${__dirname}/web/draft.js`, 'utf8'));
    run('view = {token: "fixture"}');
  }
  const click = (id) => get(id).listeners.click();
  return {get, click, run, events, backup: async () => JSON.parse(await backup.text()),
    finish(body = {...completed, season_queue: {state: 'running'}}) {
      pick = body;
      return run('command("pick", {slot: "QB"}, byID("source"), "Pending", () => "Success", () => byID("next"))');
    },
    async tick() { assert.ok(delays.length, 'expected a pending poll'); delays.shift()(); await new Promise(setImmediate); },
    earned: () => Object.keys(JSON.parse(shared.stored ?? '{}').earned ?? {}),
    unlockNames: () => get('unlock-list').children.map((row) => row.children[1].children[0].textContent),
  };
}

test('Trophy Room and unlocks work without the solo results UI', () => {
  const app = draftWithTrophies(undefined, false, {}, {noSolo: true});
  app.click('trophy-open');
  assert.equal(app.get('trophy-room').open, true);
  app.click('trophy-close');
  app.run(`trophies.collect([{id: 'winless', name: 'The Reverse Sweep'}]); trophies.showUnlock()`);
  assert.equal(app.get('unlock-dialog').open, true);
});

test('retrying an account save sends the signed draft with the session and preserves the open result', async () => {
  const requests = [];
  const app = draftWithTrophies({ok: true, body: {...completed, results: result, account_trophy_save: 'saved'}}, false, {}, {
    observeRequest: (url, options) => requests.push({url, options}),
  });
  await app.finish({...completed, results: result, account_trophy_save: 'retry'});
  assert.match(app.get('account-trophy-save-status').textContent, /couldn’t be saved/);
  await app.click('retry-account-trophies');
  for (const entry of requests.filter(({url}) => url.startsWith('/api/draft/'))) {
    assert.equal(entry.options.credentials, 'same-origin');
  }
  assert.equal(requests.at(-1).url, '/api/draft/results');
  assert.deepEqual(JSON.parse(requests.at(-1).options.body), {token: 'fixture'});
  assert.equal(app.get('results-dialog').open, true);
  assert.equal(app.get('unlock-dialog').open, false);
  assert.match(app.get('account-trophy-save-status').textContent, /Trophies saved/);
  assert.equal(app.get('retry-account-trophies').hidden, true);
});

test('a completed roster without season results exposes a retry and confirms a saved trophy', async () => {
  const outcome = {ok: true, body: {...completed, account_trophy_save: 'retry'}};
  const requests = [];
  const app = draftWithTrophies(outcome, false, {}, {observeRequest: (url, options) => requests.push({url, options})});
  await app.finish({...completed, account_trophy_save: 'retry'});
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('roster-trophy-save-status').hidden, false);
  assert.match(app.get('roster-trophy-save-status').textContent, /couldn’t be saved/);
  assert.equal(app.get('retry-roster-trophies').hidden, false);
  const first = app.click('retry-roster-trophies');
  assert.equal(app.get('retry-roster-trophies').disabled, true);
  await app.click('retry-roster-trophies');
  await first;
  assert.equal(requests.filter(({url}) => url === '/api/draft/results').length, 1);
  assert.equal(app.get('retry-roster-trophies').disabled, false);
  assert.match(app.get('roster-trophy-save-status').textContent, /not saved/);
  outcome.body.account_trophy_save = 'saved';
  await app.click('retry-roster-trophies');
  assert.equal(requests.at(-1).options.credentials, 'same-origin');
  assert.deepEqual(JSON.parse(requests.at(-1).options.body), {token: 'fixture'});
  assert.equal(app.get('results-dialog').open, false);
  assert.match(app.get('roster-trophy-save-status').textContent, /Trophies saved/);
  assert.equal(app.get('retry-roster-trophies').hidden, true);
  app.run('view = null; render()');
  assert.equal(app.get('roster-trophy-save-status').hidden, true);
});

test('account profile shows standings and copies only the canonical public link', async () => {
  let copied;
  const app = draftWithTrophies(undefined, false, {}, {
    navigator: {clipboard: {async writeText(url) { copied = url; }}},
    profile: async url => {
      assert.equal(url, '/api/h2h/profiles/velvet-blitz');
      return {handle: 'velvet-blitz', tier: 3, league: 'Pro League', score: 1012, wins: 2, losses: 1, rank: 27,
        pro: {league: 'Elite League', score: 1450, wins: 25, losses: 5, rank: 3}};
    },
  });
  app.run('trophies.setAccount("velvet-blitz")');
  assert.equal(app.get('trophy-open').textContent, 'My profile');
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('profile-handle').textContent, 'velvet-blitz');
  assert.equal(app.get('profile-league').textContent, 'Pro League');
  assert.equal(app.get('profile-score').textContent, '1012');
  assert.equal(app.get('profile-record').textContent, '2–1');
  assert.equal(app.get('profile-rank').textContent, '#27');
  assert.equal(app.get('profile-pro-standing').hidden, false);
  assert.equal(app.get('profile-pro-score').textContent, '1450');
  assert.equal(app.get('profile-pro-record').textContent, '25–5');
  assert.equal(app.get('profile-pro-rank').textContent, '#3');
  await app.click('profile-share');
  assert.equal(copied, `${origin}/?player=velvet-blitz`);
  assert.match(app.get('profile-share-status').textContent, /copied/);
  app.run('trophies.setAccount(null)');
  assert.equal(app.get('trophy-open').textContent, 'Trophy Room');
  assert.equal(app.get('player-profile').hidden, true);
  assert.equal(app.get('profile-share-status').textContent, '');
});

test('profile sharing offers a selectable link when clipboard access is denied', async () => {
  const app = draftWithTrophies(undefined, false, {}, {
    navigator: {clipboard: {async writeText() { throw new Error('denied'); }}},
  });
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  await app.click('profile-share');
  assert.equal(app.get('profile-share-fallback').hidden, false);
  assert.equal(app.get('profile-share-url').value, `${origin}/?player=velvet-blitz`);
  assert.equal(app.get('profile-share-url').selected, true);
  app.click('trophy-close');
  assert.equal(app.get('profile-share-url').value, '');
});

test('a fresh browser shows permanent private trophies and never caches them locally', async () => {
  const app = draftWithTrophies(undefined, false, {}, {accountTrophies: async (url) => {
    assert.equal(url, '/api/identity/trophies?handle=velvet-blitz');
    return [{id: 'homecoming', source: 'legacy'}, {id: 'winless', source: 'server'}];
  }});
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  await new Promise(setImmediate);
  const rows = app.get('trophy-account-list').children;
  assert.deepEqual(rows.map(row => row.children[0].children[0].textContent), ['Homecoming', 'The Reverse Sweep']);
  assert.match(rows[0].children[0].children[1].textContent, /Legacy/);
  assert.deepEqual(app.earned(), []);
  app.run('trophies.setAccount(null)');
  assert.equal(app.get('trophy-account').hidden, true);
  assert.equal(app.get('trophy-account-list').children.length, 0);
});

const onlineIDs = ['pro', 'elite', 'ten', 'five', 'upset', 'giant', 'first', 'top-ten'].map(id => `h2h-${id}`).concat('quickplay-first');
const onlineNames = ['Called Up', 'Gold Jacket', 'Ten Straight', 'Rebuild Year', 'Any Given Sunday', 'Giant Slayer', 'King of the Hill', 'Playoff Picture', 'Quick Play Royalty'];
const flush = () => new Promise(setImmediate);

test('an equipped banner survives Solo to Quick Play only for its verified owner', async () => {
  const shared = {stored: JSON.stringify({theme: 'reverse', earned: {winless: {until: Date.now() + 60_000}}})};
  const award = {id: 'quickplay-first', source: 'server'};
  const solo = draftWithTrophies(undefined, false, shared, {accountTrophies: async () => [award]});
  solo.run('trophies.setAccount("velvet-blitz")');
  solo.click('trophy-open');
  solo.click('theme-tab');
  await flush();
  solo.get('theme-list').children.find(tile => tile.id === 'equip-mascot-mayhem').listeners.click();
  let resolve;
  const pending = new Promise(r => { resolve = r; });
  const online = draftWithTrophies(undefined, false, shared, {noSolo: true, accountTrophies: () => pending});
  const theme = () => online.run('document.documentElement.dataset.theme');
  online.run('trophies.setAccount("velvet-blitz")');
  assert.equal(theme(), 'reverse');
  resolve([award]);
  await flush();
  assert.equal(theme(), 'mascot-mayhem');
  assert.equal(online.get('trophy-room').open, false);
  online.run('trophies.setAccount("other-player")');
  await flush();
  assert.equal(theme(), 'reverse');
  assert.equal(JSON.parse(shared.stored).theme, 'reverse');
});

test('Quick Play Royalty unlocks only Mascot Mayhem and keeps the solo selection out of the account overlay', async () => {
  const shared = {stored: JSON.stringify({theme: 'reverse', earned: {winless: {until: Date.now() + 60_000}}})};
  const app = draftWithTrophies(undefined, false, shared, {accountTrophies: async url => [
    {id: 'quickplay-first', source: url.endsWith('velvet-blitz') ? 'server' : 'legacy'},
  ]});
  const tile = id => app.get('theme-list').children.find(node => node.id === `equip-${id}`);
  app.click('trophy-open');
  app.click('theme-tab');
  assert.ok(tile('mascot-mayhem'), 'Mascot Mayhem appears in the theme picker');
  assert.equal(tile('mascot-mayhem').disabled, true);
  app.run('trophies.setAccount("velvet-blitz")');
  await flush();
  assert.equal(tile('mascot-mayhem').disabled, false);
  assert.equal(tile('legendary').disabled, true);
  tile('mascot-mayhem').listeners.click();
  assert.equal(app.run('document.documentElement.dataset.theme'), 'mascot-mayhem');
  assert.equal(tile('mascot-mayhem').children[1].children[2].textContent, 'Equipped');
  app.click('trophy-export');
  const backup = await app.backup();
  assert.equal(backup.theme, 'reverse');
  assert.deepEqual(Object.keys(backup.earned), ['winless']);
  app.run('trophies.setAccount("other-player")');
  await flush();
  assert.equal(tile('mascot-mayhem').disabled, true);
  assert.equal(app.run('document.documentElement.dataset.theme'), 'reverse');
});

test('the signed-in online shelf shows nine criteria and counts only known server trophies', async () => {
  const app = draftWithTrophies(undefined, false, {}, {accountTrophies: async () => [
    {id: 'h2h-pro', source: 'server'}, {id: 'h2h-pro', source: 'server'},
    {id: 'h2h-first', source: 'legacy'}, {id: 'h2h-unknown', source: 'server'},
    {id: 'homecoming', source: 'legacy'},
  ]});
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  await flush();
  const rows = app.get('ranked-badge-list').children;
  assert.deepEqual(Array.from(rows, row => row.children[1].children[0].textContent), onlineNames);
  assert.deepEqual(Array.from(rows, row => row.dataset.badge), onlineIDs);
  for (const [i, pattern] of [/Pro League in Pro Arena/, /Elite League in Pro Arena/, /10 Pro Arena matches in a row/, /5 Pro Arena matches in a row/, /at least one league/, /at least two leagues/, /#1.*Pro Arena.*at least one Pro Arena match/, /top 10.*Pro Arena/, /#1 on the Quick Play leaderboard after completing a match/].entries()) {
    assert.match(rows[i].children[1].children[1].textContent, pattern);
  }
  assert.equal(app.get('ranked-badge-progress').textContent, '1 of 9 online trophies earned');
  assert.match(app.get('ranked-badge-rules').textContent, /Quick Play and Pro Arena.*separate leaderboards.*stay with your account/i);
  assert.match(rows[0].className, /is-earned/);
  assert.match(rows[6].className, /is-locked/);
  assert.equal(app.get('trophy-account-list').children.length, 1);
  assert.equal(app.get('trophy-progress').textContent, '0 of 2 earned');
  assert.deepEqual(app.earned(), []);
});

test('Legendary requires King of the Hill from the signed-in account and preserves the solo theme on logout', async () => {
  const shared = {stored: JSON.stringify({theme: 'reverse', earned: {winless: {until: Date.now() + 60_000}}})};
  const app = draftWithTrophies(undefined, false, shared, {accountTrophies: async () => [
    {id: 'h2h-first', source: 'server'},
  ]});
  const theme = () => app.get('theme-list').children.find(tile => tile.id === 'equip-legendary');
  app.click('trophy-open');
  app.click('theme-tab');
  assert.equal(theme().disabled, true);
  assert.match(theme().children[1].children[2].textContent, /King of the Hill/);
  assert.match(theme().children[1].children[1].textContent, /King of the Hill in Pro Arena/);
  app.run('trophies.setAccount("velvet-blitz")');
  await flush();
  assert.equal(theme().disabled, false);
  theme().listeners.click();
  assert.equal(app.run('document.documentElement.dataset.theme'), 'legendary');
  app.click('trophy-export');
  const backup = await app.backup();
  assert.equal(backup.theme, 'reverse');
  assert.deepEqual(Object.keys(backup.earned), ['winless']);
  assert.equal(JSON.parse(shared.stored).theme, 'reverse');
  app.click('trophy-close');
  assert.equal(app.run('document.documentElement.dataset.theme'), 'legendary');
  app.run('trophies.setAccount(null)');
  assert.equal(app.run('document.documentElement.dataset.theme'), 'reverse');
  assert.equal(app.get('ranked-badge-shelf').hidden, true);
  assert.equal(app.get('ranked-badge-list').children.length, 0);
  app.click('trophy-open');
  app.click('theme-tab');
  assert.equal(theme().disabled, true);
});

test('a stale ranked reply cannot unlock the theme after logout or account switch', async () => {
  let deliver;
  const oldReply = new Promise(resolve => { deliver = resolve; });
  let oldSignal;
  const app = draftWithTrophies(undefined, false, {}, {
    accountTrophies: url => url.endsWith('velvet-blitz') ? oldReply : [{id: 'h2h-first', source: 'legacy'}],
    observeRequest(url, options) {
      if (url.endsWith('velvet-blitz')) {
        assert.equal(options.credentials, 'same-origin');
        assert.equal(options.cache, 'no-store');
        oldSignal = options.signal;
      }
    },
  });
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  assert.match(app.get('ranked-badge-progress').textContent, /Loading/);
  app.run('trophies.setAccount(null)');
  assert.equal(oldSignal.aborted, true);
  app.run('trophies.setAccount("other-player")');
  await flush();
  deliver([{id: 'h2h-first', source: 'server'}]);
  await flush();
  assert.equal(app.get('ranked-badge-progress').textContent, '0 of 9 online trophies earned');
  app.click('theme-tab');
  assert.equal(app.get('theme-list').children.find(tile => tile.id === 'equip-legendary').disabled, true);
});

test('a pending entitlement refresh cannot equip Legendary before the room closes', async () => {
  let rejectRefresh;
  let reads = 0;
  const app = draftWithTrophies(undefined, false, {}, {
    accountTrophies: async () => ++reads === 1 ? [{id: 'h2h-first', source: 'server'}] :
      new Promise((_, reject) => { rejectRefresh = reject; }),
  });
  const tile = () => app.get('theme-list').children.find(node => node.id === 'equip-legendary');
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  await flush();
  app.click('theme-tab');
  assert.equal(tile().disabled, false);
  const staleClick = tile().listeners.click;
  app.click('trophy-close');
  app.click('trophy-open');
  app.click('theme-tab');
  assert.equal(tile().disabled, true);
  staleClick();
  app.click('trophy-close');
  rejectRefresh(new Error('unavailable'));
  await flush();
  assert.equal(app.run('document.documentElement.dataset.theme'), 'light');
});

test('a failed entitlement refresh falls back to the previously selected solo theme', async () => {
  let unavailable = false;
  const shared = {stored: JSON.stringify({theme: 'reverse', earned: {winless: {until: Date.now() + 60_000}}})};
  const app = draftWithTrophies(undefined, false, shared, {accountTrophies: async () => {
    if (unavailable) throw new Error('Read failed');
    return [{id: 'h2h-first', source: 'server'}];
  }});
  app.run('trophies.setAccount("velvet-blitz")');
  app.click('trophy-open');
  await flush();
  app.click('theme-tab');
  app.get('theme-list').children.find(tile => tile.id === 'equip-legendary').listeners.click();
  app.click('trophy-close');
  unavailable = true;
  app.click('trophy-open');
  await flush();
  assert.match(app.get('ranked-badge-progress').textContent, /Couldn’t load/);
  assert.equal(app.run('document.documentElement.dataset.theme'), 'reverse');
  assert.equal(JSON.parse(shared.stored).theme, 'reverse');
});

test('browser storage and backups cannot grant Legendary or ranked badges', () => {
  const forged = {version: 1, earned: {'h2h-first': {until: now + 100}, winless: {until: now + 100}}, theme: 'legendary'};
  const fresh = logic.trophyState(null, now, origin);
  for (const state of [logic.trophyState(forged, now, origin), logic.restoreTrophyBackup(JSON.stringify(forged), fresh, now, origin)]) {
    assert.equal(state.theme, 'light');
    assert.deepEqual(Object.keys(state.earned), ['winless']);
  }
});

test('a successful poll saves the award immediately without revealing it in the open Trophy Room', async () => {
  const app = draftWithTrophies();
  await app.finish();
  app.click('trophy-open');
  await app.tick();
  assert.equal(app.get('results-dialog').open, false);
  assert.deepEqual(app.earned(), ['homecoming', 'winless']);
  assert.match(app.get('trophy-list').children[1].className, /is-locked/);
  app.click('theme-tab');
  assert.equal(app.get('theme-list').children.find((tile) => tile.id === 'equip-reverse').disabled, true);
  app.click('trophy-close');
  assert.equal(app.get('results-dialog').open, true);
  assert.deepEqual(app.earned(), ['homecoming', 'winless']);
  assert.equal(app.get('unlock-dialog').open, false);
  app.click('close-results');
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('unlock-dialog').open, true);
  assert.deepEqual(app.unlockNames(), ['Homecoming', 'The Reverse Sweep']);
});

test('the private shelf does not reveal a saved award before its season response arrives', async () => {
  const app = draftWithTrophies(undefined, false, {}, {accountTrophies: async () => [{id: 'winless', source: 'server'}]});
  app.run('trophies.setAccount("velvet-blitz")');
  await app.finish();
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('trophy-account-list').children.length, 0);
  await app.tick();
  assert.equal(app.get('trophy-account-list').children.length, 0);
  app.click('trophy-close');
  app.click('close-results');
  app.click('unlock-continue');
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('trophy-account-list').children[0].children[0].children[0].textContent, 'The Reverse Sweep');
});

test('the private shelf stays concealed while the final pick response is held', async () => {
  let deliver;
  const held = new Promise(resolve => { deliver = resolve; });
  const app = draftWithTrophies(undefined, false, {}, {
    accountTrophies: async () => [{id: 'winless', source: 'server'}],
    beforePickReply: () => held,
  });
  app.run('view.roster = [{slot: "QB", pick: null}]; trophies.setAccount("velvet-blitz")');
  const finish = app.finish({...completed, results: result});
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('trophy-account-list').children.length, 0);
  deliver();
  await finish;
  assert.equal(app.get('trophy-account-list').children.length, 0);
  app.click('trophy-close');
  assert.equal(app.get('results-dialog').open, true);
});

test('a lost final pick reply keeps the account shelf concealed until abandoning the draft', async () => {
  let lost = true;
  const app = draftWithTrophies(undefined, false, {}, {
    accountTrophies: async () => [{id: 'winless', source: 'server'}],
    beforePickReply: async () => { if (lost) throw new Error('Reply lost after save'); },
  });
  app.run('view.roster = [{slot: "QB", pick: null}]; trophies.setAccount("velvet-blitz")');
  await app.finish({...completed, results: result});
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('trophy-account-list').children.length, 0);
  lost = false;
  await app.finish(completed); // A later reply without results does not disprove the earlier save.
  assert.equal(app.get('trophy-account-list').children.length, 0);
  app.click('trophy-close');
  app.click('unlock-continue');
  app.run('resetDraft()');
  app.click('trophy-open');
  await new Promise(setImmediate);
  assert.equal(app.get('trophy-account-list').children.length, 1);
});

test('exhausted result polling reveals roster awards but keeps the account shelf concealed', async () => {
  const app = draftWithTrophies({ok: false, body: {}}, false, {}, {
    accountTrophies: async () => [{id: 'winless', source: 'server'}],
  });
  app.run('trophies.setAccount("velvet-blitz")');
  await app.finish();
  app.click('trophy-open');
  await new Promise(setImmediate);
  for (let i = 0; i < 3; i++) await app.tick();
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('trophy-account-list').children.length, 0);
  app.click('trophy-close');
  assert.deepEqual(app.unlockNames(), ['Homecoming']);
});

test('closing Trophy Room mid-poll keeps roster and season unlocks together after results', async () => {
  const app = draftWithTrophies();
  await app.finish();
  app.click('trophy-open');
  app.click('trophy-close');
  assert.equal(app.get('unlock-dialog').open, false);
  await app.tick();
  assert.equal(app.get('results-dialog').open, true);
  app.click('restart-results');
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('unlock-dialog').open, true);
  assert.deepEqual(app.unlockNames(), ['Homecoming', 'The Reverse Sweep']);
});

test('a synchronous result saves the trophy before dismissal and warns if storage is blocked', async () => {
  const app = draftWithTrophies();
  await app.finish({...completed, results: result});
  assert.deepEqual(app.earned(), ['homecoming', 'winless']);
  assert.equal(app.get('unlock-dialog').open, false);
  const blocked = draftWithTrophies(undefined, true);
  await blocked.finish({...completed, results: result});
  assert.match(blocked.get('results-storage-warning').textContent, /not saved/);
  blocked.click('close-results');
  assert.match(blocked.get('unlock-storage-warning').textContent, /not saved/);
  assert.deepEqual(blocked.unlockNames(), ['Homecoming', 'The Reverse Sweep']);
});

test('a backup restores original expiry and theme, without shortening a newer unlock', () => {
  const backup = JSON.stringify({version: 1, earned: {
    winless: {until: 2000}, elite: {until: 2400, url: 'https://other.test/achievements/elite'},
    clean: {until: 999}, unknown: {until: 3500}, pro: {until: now + logic.trophyWeek + 1},
  }, theme: 'reverse'});
  const current = logic.trophyState({earned:{elite:{until:3000}}}, now, origin);
  const result = logic.restoreTrophyBackup(backup, current, now, origin);
  assert.deepEqual(Object.keys(result.earned), ['elite', 'winless']);
  assert.equal(result.earned.winless.until, 2000);
  assert.equal(result.earned.elite.until, 3000);
  assert.equal(result.earned.elite.url, '');
  assert.equal(result.theme, 'reverse');
  assert.equal(logic.trophyState(result, 2000, origin).theme, 'light');
  for (const invalid of ['{', '{}', '{"version":1,"earned":[]}']) {
    assert.equal(logic.restoreTrophyBackup(invalid, current, now, origin), null);
  }
});

test('a second tab does not reveal pending awards until results close or the first page leaves', async () => {
  const shared = {};
  const first = draftWithTrophies(undefined, false, shared);
  await first.finish({...completed, results: result});
  const second = draftWithTrophies(undefined, false, shared);
  second.click('trophy-open');
  await new Promise(setImmediate);
  assert.match(second.get('trophy-list').children[1].className, /is-locked/);
  first.events.pagehide();
  second.events.storage({key: '17-0:trophy-room:v1'});
  assert.match(second.get('trophy-list').children[1].className, /is-earned/);
});

test('a browser lock prevents a spoiler past the fallback deadline and releases after a crash', async () => {
  const shared = {}, queues = new Map();
  let clock = Date.now(), crashOwner, id = 0;
  const locks = {request(name, callback) {
    const previous = queues.get(name);
    let finish;
    const done = new Promise((resolve) => { finish = resolve; });
    queues.set(name, done);
    if (name.endsWith("0001") && !previous) crashOwner = finish;
    return (async () => {
      await previous;
      await Promise.race([Promise.resolve(callback()), done]);
      finish();
    })();
  }};
  const platform = {Date: {now: () => clock}, navigator: {locks}, crypto: {randomUUID: () => `00000000-0000-4000-8000-00000000000${++id}`}};
  const first = draftWithTrophies(undefined, false, shared, platform);
  await first.finish({...completed, results: result});
  clock += 2 * 60 * 60 * 1000;
  const second = draftWithTrophies(undefined, false, shared, platform);
  second.click('trophy-open');
  await new Promise(setImmediate);
  assert.match(second.get('trophy-list').children[1].className, /is-locked/);
  // Simulate the lock manager granting the queued request after owner loss.
  crashOwner();
  await new Promise(setImmediate);
  assert.match(second.get('trophy-list').children[1].className, /is-earned/);
});

test('emergency export contains concealed awards when the write failed', async () => {
  const app = draftWithTrophies(undefined, true);
  await app.finish();
  app.click('trophy-open');
  await app.tick();
  assert.match(app.get('trophy-list').children[1].className, /is-locked/);
  app.click('trophy-export');
  assert.deepEqual(Object.keys((await app.backup()).earned), ['homecoming', 'winless']);
});

test('terminal poll errors release roster awards when there are no results', async () => {
  const app = draftWithTrophies({ok: false, body: {error: 'invalid_token'}});
  await app.finish();
  await app.tick();
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('unlock-dialog').open, true);
  assert.deepEqual(app.unlockNames(), ['Homecoming']);
});

test('starting over during polling releases roster awards without reviving stale results', async () => {
  const app = draftWithTrophies();
  await app.finish();
  app.click('new-draft');
  await app.tick();
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('unlock-dialog').open, true);
  assert.deepEqual(app.unlockNames(), ['Homecoming']);
  assert.deepEqual(app.earned(), ['homecoming']);
});

test('mode badge text meets WCAG AA against every theme signal color', () => {
  const draftCSS = fs.readFileSync(`${__dirname}/web/draft.css`, 'utf8');
  const trophyCSS = fs.readFileSync(`${__dirname}/web/trophies.css`, 'utf8');
  const declarations = (css, selector) => Object.fromEntries(css.split(`${selector} {`)[1].split('}')[0]
    .matchAll(/([\w-]+):\s*(#[\da-f]{3,6}|var\(--[\w-]+\));/gi).map(([, key, value]) => [key, value]));
  const badge = declarations(draftCSS, '.mode-tag');
  const base = declarations(draftCSS, ':root');
  const luminance = (color) => {
    if (color.length === 4) color = color.replace(/[^#]/g, '$&$&');
    return color.slice(1).match(/../g).map((hex) => parseInt(hex, 16) / 255)
      .map((s) => s <= .04045 ? s / 12.92 : ((s + .055) / 1.055) ** 2.4)
      .reduce((sum, v, i) => sum + v * [.2126, .7152, .0722][i], 0);
  };
  for (const theme of ['light', 'dynasty', 'reverse', 'emerald', 'triage', 'legendary', 'mascot-mayhem']) {
    const palette = {...base, ...(theme === 'light' ? {} : declarations(trophyCSS, `html[data-theme="${theme}"]`))};
    const resolve = (value) => value.startsWith('var(') ? resolve(palette[value.slice(4, -1)]) : value;
    const [low, high] = [badge.color, badge.background].map(resolve).map(luminance).sort((a, b) => a - b);
    const ratio = (high + .05) / (low + .05);
    assert.ok(ratio >= 4.5, `${theme}: ${ratio.toFixed(2)}:1`);
  }
});
