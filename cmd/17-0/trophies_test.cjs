const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const test = require('node:test');
const src = fs.readFileSync(`${__dirname}/web/trophies.js`, 'utf8');
const logic = vm.runInNewContext(src + '\n;({ trophyState, recordTrophies, trophyWeek, trophyURL })', { URL });
const now = 1000;
const origin = 'https://17-0.top';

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

function draftWithTrophies(outcome = {ok: true, body: {...completed, results: result}}) {
  const nodes = new Map();
  const make = () => ({
    textContent: '', children: [], listeners: {}, dataset: {}, open: false,
    addEventListener(type, callback) { this.listeners[type] = callback; },
    append(...children) { this.children.push(...children); },
    replaceChildren(...children) { this.children = children; },
    setAttribute() {}, removeAttribute() {}, focus() { document.activeElement = this; },
    closest() { return null; }, contains() { return false; }, querySelectorAll() { return []; },
    close() { this.open = false; },
    showModal() {
      assert.ok(!['trophy-room', 'results-dialog', 'unlock-dialog'].some((id) => get(id).open), 'must not stack dialogs');
      this.open = true;
    },
  });
  const get = (id) => {
    if (!nodes.has(id)) nodes.set(id, make());
    return nodes.get(id);
  };
  const document = {getElementById: get, querySelector: () => ({content: origin}), createElement: make, documentElement: make(), body: make()};
  document.activeElement = document.body;
  let stored, pick;
  const delays = [];
  const wireResponse = (body, ok = true) => ({ok, json: async () => body});
  const context = vm.createContext({
    URL, AbortSignal, AbortController, document, addEventListener() {},
    clearTimeout() {}, setTimeout(callback, delay) { if (delay < 5000) delays.push(callback); },
    localStorage: {getItem: () => stored ?? null, setItem: (_, value) => { stored = value; }},
    fetch: async (url) => {
      if (url === '/api/achievements') return wireResponse([rosterAward, seasonAward]);
      if (url === '/api/draft/pick') return wireResponse(pick);
      if (url === '/api/draft/results') return wireResponse(outcome.body, outcome.ok);
      assert.fail(`Unexpected fetch: ${url}`);
    },
  });
  const run = (code) => vm.runInContext(code, context);
  run(src);
  run(fs.readFileSync(`${__dirname}/web/draft.js`, 'utf8'));
  run('view = {token: "fixture"}');
  const click = (id) => get(id).listeners.click();
  return {get, click, run,
    finish(body = {...completed, season_queue: {state: 'running'}}) {
      pick = body;
      return run('command("pick", {slot: "QB"}, byID("source"), "Pending", () => "Success", () => byID("next"))');
    },
    async tick() { assert.ok(delays.length, 'expected a pending poll'); delays.shift()(); await new Promise(setImmediate); },
    earned: () => Object.keys(JSON.parse(stored ?? '{}').earned ?? {}),
    unlockNames: () => get('unlock-list').children.map((row) => row.children[1].children[0].textContent),
  };
}

test('a successful poll does not publish a season award while Trophy Room delays results', async () => {
  const app = draftWithTrophies();
  await app.finish();
  app.click('trophy-open');
  await app.tick();
  assert.equal(app.get('results-dialog').open, false);
  assert.deepEqual(app.earned(), ['homecoming']);
  assert.match(app.get('trophy-list').children[1].className, /is-locked/);
  app.click('theme-tab');
  assert.equal(app.get('theme-list').children.find((tile) => tile.id === 'equip-reverse').disabled, true);
  app.click('trophy-close');
  assert.equal(app.get('results-dialog').open, true);
  assert.deepEqual(app.earned(), ['homecoming']);
  app.click('close-results');
  assert.equal(app.get('results-dialog').open, false);
  assert.equal(app.get('unlock-dialog').open, true);
  assert.deepEqual(app.unlockNames(), ['Homecoming', 'The Reverse Sweep']);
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
  for (const theme of ['light', 'dynasty', 'reverse', 'emerald', 'triage']) {
    const palette = {...base, ...(theme === 'light' ? {} : declarations(trophyCSS, `html[data-theme="${theme}"]`))};
    const resolve = (value) => value.startsWith('var(') ? resolve(palette[value.slice(4, -1)]) : value;
    const [low, high] = [badge.color, badge.background].map(resolve).map(luminance).sort((a, b) => a - b);
    const ratio = (high + .05) / (low + .05);
    assert.ok(ratio >= 4.5, `${theme}: ${ratio.toFixed(2)}:1`);
  }
});
