const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const source = path.join(__dirname, 'web/h5-ads.js');
const enabled = { h5AdsEnabled: true, adsenseClientId: 'ca-pub-1234567890123456', h5AdsTestMode: true };
const tick = () => new Promise(resolve => setImmediate(resolve));
const normalized = value => JSON.parse(JSON.stringify(value));

function setup(config = enabled, load = () => {}) {
  const scripts = [], queue = [], timers = new Map();
  let nextTimer = 0;
  const window = { adsbygoogle: { push: value => queue.push(value) }, confirm: () => true };
  const document = {
    createElement: () => ({ dataset: {}, remove() {} }),
    head: { append: script => { scripts.push(script); load(script); } },
  };
  vm.runInNewContext(fs.readFileSync(source, 'utf8'), {
    window, document, AbortController,
    fetch: async (url) => {
      assert.equal(url, '/api/config');
      if (config instanceof Error) throw config;
      return { ok: true, json: async () => config };
    },
    setTimeout: fn => { timers.set(++nextTimer, fn); return nextTimer; },
    clearTimeout: id => timers.delete(id),
  });
  const ready = async () => { await tick(); queue[0].onReady(); };
  return { api: window.H5Ads, queue, scripts, timers, ready };
}

function buttonFixture() {
  const listeners = new Set();
  return {
    hidden: false, addEventListener: (_, fn) => listeners.add(fn),
    removeEventListener: (_, fn) => listeners.delete(fn),
    click() { for (const fn of [...listeners]) fn(); },
    listeners,
  };
}

function flushTimer(timers) {
  assert.equal(timers.size, 1);
  const [fn] = timers.values();
  fn();
}

test('disabled ads return the exact fallback and never show a reward button or load Google', async () => {
  const { api, scripts } = setup({ h5AdsEnabled: false, adsenseClientId: enabled.adsenseClientId });
  const button = buttonFixture();
  api.bindRewardButton(button, { onReward: () => assert.fail('unexpected reward') });
  assert.equal(button.hidden, true);
  assert.deepEqual(normalized(await api.requestReward()), { rewarded: false, reason: 'disabled' });
  assert.equal(button.listeners.size, 0);
  assert.equal(scripts.length, 0);
});

test('public API forwards placement names, confirms a direct offer, and supports positional binding', async () => {
  const { api, queue, ready } = setup();
  await ready();
  const promise = api.showRewardedAd('post-season');
  await tick();
  assert.equal(queue[1].name, 'post-season');
  let plays = 0;
  queue[1].beforeReward(() => { plays++; });
  assert.equal(plays, 1);
  queue[1].adViewed();
  queue[1].adBreakDone({breakStatus: 'viewed'});
  assert.deepEqual(normalized(await promise), {rewarded: true});
  const button = buttonFixture();
  let rewards = 0;
  api.bindRewardButton(button, 'button-reward', () => { rewards++; });
  await tick();
  assert.equal(queue[2].name, 'button-reward');
  queue[2].beforeReward(() => { plays++; });
  assert.equal(plays, 1);
  button.click();
  assert.equal(plays, 2);
  queue[2].adViewed();
  queue[2].adBreakDone({breakStatus: 'viewed'});
  await tick();
  assert.equal(rewards, 1);
});

test('config failures and invalid publisher IDs fail closed', async () => {
  for (const config of [new Error('offline'), { ...enabled, adsenseClientId: 'other.example' }]) {
    const { api, scripts } = setup(config);
    assert.equal((await api.requestReward()).reason, 'disabled');
    assert.equal(scripts.length, 0);
  }
});

test('adViewed does not override a terminal SDK failure or missing status', async () => {
  const {api, queue, ready} = setup();
  await ready();
  for (const status of ['error', 'timeout', 'noAdPreloaded', undefined]) {
    const pending = api.showRewardedAd('contradictory');
    await tick();
    const placement = queue.at(-1);
    placement.beforeReward(() => {});
    placement.adViewed();
    placement.adBreakDone({breakStatus: status});
    assert.equal((await pending).rewarded, false, String(status));
  }
});

test('missing SDK and missing onReady settle without an offer or reward', async () => {
  const blocked = setup(enabled, script => script.onerror());
  assert.equal((await blocked.api.requestReward()).reason, 'sdk-unavailable');
  const unresponsive = setup();
  const pending = unresponsive.api.requestReward();
  await tick();
  assert.equal(unresponsive.queue.length, 1);
  flushTimer(unresponsive.timers);
  assert.equal((await pending).reason, 'sdk-unavailable');
  unresponsive.queue[0].onReady();
  assert.equal((await unresponsive.api.requestReward()).reason, 'sdk-unavailable');
});

test('the available offer requires a click, pauses once, and grants once only after adViewed', async () => {
  const { api, queue, scripts, ready, timers } = setup();
  const button = buttonFixture(), events = [];
  api.bindRewardButton(button, {
    pause: () => events.push('pause'), resume: () => events.push('resume'),
    onReward: () => events.push('reward'),
  });
  assert.equal(button.hidden, true);
  await ready();
  await tick();
  assert.equal(scripts.length, 1);
  assert.equal(scripts[0].src, `https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=${enabled.adsenseClientId}`);
  assert.equal(scripts[0].dataset.adbreakTest, 'on');
  assert.equal(queue[0].preloadAdBreaks, 'on');
  assert.equal(queue[0].sound, 'on');
  const placement = queue[1];
  assert.equal(placement.type, 'reward');
  placement.beforeReward(() => { events.push('show'); placement.beforeAd(); placement.beforeAd(); });
  assert.equal(button.hidden, false);
  assert.deepEqual(events, []);
  assert.equal((await api.requestReward()).reason, 'busy');
  button.click(); button.click();
  assert.equal(button.hidden, true);
  assert.deepEqual(events, ['show', 'pause']);
  placement.adViewed(); placement.adViewed(); placement.afterAd(); placement.afterAd();
  placement.adBreakDone({ breakStatus: 'viewed' });
  await tick();
  assert.deepEqual(events, ['show', 'pause', 'resume', 'reward']);
  assert.equal(button.listeners.size, 0);
  assert.equal(timers.size, 0);
});

test('no fill, dismissal, and a reported viewed status without adViewed grant nothing', async () => {
  const { api, queue, ready, scripts } = setup({ ...enabled, h5AdsTestMode: false });
  await ready();
  assert.equal(scripts[0].dataset.adbreakTest, undefined);
  for (const status of ['noAdPreloaded', 'dismissed', 'viewed']) {
    let paused = 0, resumed = 0;
    const result = api.requestReward({ offer: show => show(), pause: () => paused++, resume: () => resumed++ });
    await tick();
    const p = queue.at(-1);
    if (status !== 'noAdPreloaded') p.beforeReward(() => p.beforeAd());
    if (status === 'dismissed') { p.adDismissed(); p.adViewed(); }
    p.adBreakDone({ breakStatus: status });
    assert.equal((await result).rewarded, false);
    assert.equal(paused, status === 'noAdPreloaded' ? 0 : 1);
    assert.equal(resumed, paused);
  }
});

test('timeouts release the placement and ignore late SDK callbacks', async () => {
  const { api, queue, ready, timers } = setup();
  await ready();
  let paused = 0, resumed = 0;
  const result = api.requestReward({ offer: show => show(), pause: () => paused++, resume: () => resumed++ });
  await tick();
  const p = queue.at(-1);
  p.beforeReward(() => p.beforeAd());
  flushTimer(timers);
  p.adViewed(); p.afterAd(); p.adBreakDone({ breakStatus: 'viewed' });
  assert.deepEqual(normalized(await result), { rewarded: false, reason: 'timeout' });
  assert.deepEqual([paused, resumed], [1, 1]);
  const next = api.requestReward({ offer: () => {} });
  await tick();
  queue.at(-1).adBreakDone({ breakStatus: 'frequencyCapped' });
  assert.equal((await next).reason, 'no-fill');
});

test('disposing the button hides the offer and rejects stale clicks', async () => {
  const { api, queue, ready, timers } = setup();
  let shown = 0;
  const button = buttonFixture();
  const dispose = api.bindRewardButton(button, { onReward: () => assert.fail('unexpected reward') });
  await ready();
  await tick();
  queue[1].beforeReward(() => shown++);
  dispose();
  button.click();
  await tick();
  assert.equal(shown, 0);
  assert.equal(button.hidden, true);
  assert.equal(button.listeners.size, 0);
  assert.equal(timers.size, 0);
});

test('late completion of a disposed binding cannot hide a new offer on the same button', async () => {
  const { api, queue, ready } = setup();
  const button = buttonFixture();
  const dispose = api.bindRewardButton(button, { onReward() {} });
  await ready();
  await tick();
  queue[1].beforeReward(() => {});
  dispose();
  const disposeNew = api.bindRewardButton(button, { onReward() {} });
  await Promise.resolve();
  queue[2].beforeReward(() => {});
  await tick();
  assert.equal(button.hidden, false);
  assert.equal(button.listeners.size, 1);
  disposeNew();
});
