const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {test} = require('node:test');
const vm = require('node:vm');

test('startup session reply cannot restore a profile after sign-out', async () => {
  const nodes = new Map(), accounts = [];
  const by = id => {
    if (!nodes.has(id)) nodes.set(id, {
      events: {}, open: false, addEventListener(name, cb) { this.events[name] = cb; },
      showModal() { this.open = true; }, close() { this.open = false; },
      setAttribute() {}, focus() {},
    });
    return nodes.get(id);
  };
  let finishStartup, publish;
  const signedIn = {handle: 'velvet-blitz'};
  const startup = new Promise(resolve => { finishStartup = resolve; });
  vm.runInNewContext(readFileSync(`${__dirname}/web/h2h-lobby.js`, 'utf8'), {
    document: {getElementById: by, querySelector: () => null},
    location: {href: 'https://example.test/'}, URL, AbortSignal, clearTimeout,
    addEventListener() {},
    fetch: () => startup,
    trophies: {setAccount: handle => accounts.push(handle ?? null)},
    initH2HMatch: () => ({stop() {}, start() {}}),
    initH2HIdentity(_root, _request, {onSession}) {
      publish = onSession;
      return {stop() {}, async start() { onSession(signedIn); }};
    },
  });
  by('h2h-open').events.click();
  publish(null);
  by('h2h-close').events.click();
  finishStartup({ok: true, json: async () => signedIn});
  await new Promise(setImmediate);
  assert.deepEqual(accounts, [signedIn.handle, null]);
});
