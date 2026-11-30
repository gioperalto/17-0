const assert = require('node:assert/strict');
const fs = require('node:fs');
const {test} = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync(`${__dirname}/web/h2h-lobby.js`, 'utf8');
const html = fs.readFileSync(`${__dirname}/web/head-to-head.html`, 'utf8');
const tick = () => new Promise(resolve => setImmediate(resolve));

function fixture(href, ...responses) {
  const requests = [];
  let active;
  const profiles = [];
  function node(tag) {
    return {
      tag, attributes: {}, children: [], hidden: false, disabled: false, open: false, events: {},
      setAttribute(key, value) { this.attributes[key] = value; },
      replaceChildren(...children) { this.children = children; },
      append(...children) { this.children.push(...children); },
      addEventListener(name, cb) { this.events[name] = cb; },
      click() { if (!this.disabled) { this.focus(); this.events.click(); } },
      focus() { active = this; },
      showModal() { this.open = true; },
      close() { this.open = false; },
    };
  }
  const ids = new Map(Array.from(html.matchAll(/id="(h2h-[^"]+)"/g), ([, id]) => [id, node(id)]));
  const document = {
    getElementById: id => ids.get(id), querySelector: () => null, createElement: node,
    get activeElement() { return active; },
  };
  vm.runInNewContext(source, {
    h2hDisplayName: require("./web/h2h-client.js").h2hDisplayName,
    document, URL, AbortSignal, clearTimeout, addEventListener() {}, location: {href},
    initH2HMatch: () => ({stop() {}}),
    initH2HIdentity: () => ({async start() {}, stop() {}, showProfile(handle) { profiles.push(handle); }}),
    async fetch(path) {
      if (path === '/api/identity/me') return {status: 401, async json() { return {}; }};
      requests.push(path);
      assert.ok(responses.length, 'unexpected fetch');
      const data = await responses.shift();
      if (data instanceof Error) throw data;
      return {ok: true, status: 200, async json() { return data; }};
    },
  });
  return {by: id => ids.get(`h2h-${id}`), requests, document, profiles};
}

const pageURL = 'https://example.test/head-to-head';
const row = (rank, handle) => ({rank, handle, score: 2400, wins: 25, losses: 3});

test('anonymous leaderboard paginates, links profiles, and leaves lobby navigation available', async () => {
  let resolvePage;
  const pending = new Promise(resolve => { resolvePage = resolve; });
  const pageOne = {page: 1, entries: [row(1, 'player-a')], has_next: true};
  const f = fixture(pageURL, pageOne, pending, pageOne);
  f.by('leaderboard-tab').click();
  await tick();
  const body = f.by('leaderboard-rows');
  assert.equal(f.by('account-view').hidden, true);
  assert.equal(f.by('leaderboard-tab').attributes['aria-pressed'], 'true');
  assert.equal(body.children[0].children[0].textContent, 1);
  assert.equal(body.children[0].children[1].children[0].href, '/?player=player-a');
  assert.equal(f.by('leaderboard-prev').disabled, true);
  f.by('leaderboard-next').click();
  f.by('leaderboard-next').click();
  assert.equal(f.by('leaderboard-next').disabled, true);
  resolvePage({page: 2, entries: [row(21, 'player-b')], has_next: false});
  await tick();
  assert.equal(body.children[0].children[0].textContent, 21);
  assert.equal(f.by('leaderboard-next').disabled, true);
  f.by('leaderboard-prev').click();
  await tick();
  assert.equal(body.children[0].children[0].textContent, 1);
  assert.deepEqual(f.requests, ['/api/h2h/leaderboard?mode=pro&page=1', '/api/h2h/leaderboard?mode=pro&page=2', '/api/h2h/leaderboard?mode=pro&page=1']);
  f.by('account-tab').click();
  assert.equal(f.by('leaderboard-view').hidden, true);
  assert.equal(f.by('account-view').hidden, false);
});

test('leaderboard offers retry after failure and displays an empty standings message', async () => {
  const f = fixture(pageURL, Error('offline'), {page: 1, entries: [], has_next: false});
  f.by('leaderboard-tab').click();
  await tick();
  assert.match(f.by('leaderboard-status').textContent, /could not load/i);
  assert.equal(f.by('leaderboard-retry').hidden, false);
  f.by('leaderboard-retry').click();
  await tick();
  assert.equal(f.by('leaderboard-retry').hidden, true);
  assert.match(f.by('leaderboard-status').textContent, /no players/i);
  assert.equal(f.by('leaderboard-table').hidden, true);
});

test('switching modes starts at page one and ignores late results from the other ladder', async () => {
  let stale;
  const f = fixture(pageURL, new Promise(resolve => { stale = resolve; }), {page: 1, entries: [row(1, 'velvet-blitz-deadbeef')], has_next: false});
  f.by('leaderboard-tab').click();
  f.by('leaderboard-quickplay').click();
  await tick();
  stale({page: 1, entries: [row(1, 'pro-player')], has_next: true});
  await tick();
  assert.equal(f.by('leaderboard-pro').attributes['aria-pressed'], 'false');
  assert.equal(f.by('leaderboard-quickplay').attributes['aria-pressed'], 'true');
  const player = f.by('leaderboard-rows').children[0].children[1].children[0];
  assert.equal(player.textContent, 'Velvet Blitz');
  assert.equal(player.href, '/?player=velvet-blitz-deadbeef');
  assert.equal(f.by('leaderboard-score').hidden, true);
  assert.equal(f.by('leaderboard-rows').children[0].children.length, 3);
  assert.match(f.by('leaderboard-rules').textContent, /Most wins/);
  assert.deepEqual(f.requests, ['/api/h2h/leaderboard?mode=pro&page=1', '/api/h2h/leaderboard?mode=quickplay&page=1']);
});

test('a direct profile URL opens the public profile for an anonymous visitor', async () => {
  const f = fixture(`${pageURL}?player=velvet-blitz`);
  await tick();
  assert.deepEqual(f.profiles, ['velvet-blitz']);
  assert.equal(f.by('account-view').hidden, false);
  assert.equal(f.by('match-view').hidden, true);
});
