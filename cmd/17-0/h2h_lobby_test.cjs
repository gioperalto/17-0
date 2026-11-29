const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

test('reopening the lobby as the same player restores presence without queueing', async () => {
  const nodes = new Map(), sockets = [];
  const by = id => {
    if (!nodes.has(id)) nodes.set(id, {
      events: {}, open: false, addEventListener(name, cb) { this.events[name] = cb; },
      showModal() { this.open = true; }, close() { this.open = false; },
      setAttribute() {}, focus() {},
    });
    return nodes.get(id);
  };
  const click = id => by(id).events.click();
  let reported = false, sessionAvailable = true, status = "waiting";
  vm.runInNewContext(readFileSync(`${__dirname}/web/h2h-lobby.js`, 'utf8'), {
    document: {getElementById: by, querySelector: () => null},
    location: {href: 'https://example.test/'}, URL, AbortSignal, setTimeout, clearTimeout,
    fetch: async () => ({ok: true, json: async () => null}),
    addEventListener() {},
    initH2HMatch(_root, _request, {onState}) {
      return {stop() {}, start() { onState({status}, status === "waiting"); }};
    },
    initH2HIdentity(_root, _request, {onSession}) {
      return {stop() {}, canOpenPlay: () => sessionAvailable, async start() { if (!reported) { reported = true; onSession({handle: 'velvet-blitz'}); } }};
    },
    WebSocket: class {
      constructor(url) { this.url = url; this.events = {}; sockets.push(this); }
      addEventListener(event, cb) { this.events[event] = cb; }
      close() { this.closed = true; }
    },
  });
  click('h2h-open');
  await new Promise(setImmediate);
  assert.equal(by('h2h-account-view').hidden, true);
  assert.equal(by('h2h-match-view').hidden, false);
  click('h2h-account-tab');
  assert.equal(by('h2h-mode-toggle').hidden, true);
  click('h2h-match-tab');
  assert.equal(sockets.length, 1);
  sockets[0].events.message({data: '{"online":1}'});
  assert.equal(by('h2h-presence').hidden, false);
  assert.equal(by('h2h-mode-pro').disabled, true);
  click('h2h-close');
  status = 'idle';
  assert.equal(sockets[0].closed, true);
  assert.equal(by('h2h-presence').hidden, true);
  click('h2h-open');
  await new Promise(setImmediate);
  assert.equal(by('h2h-mode-pro').disabled, false);
  click('h2h-match-tab');
  assert.equal(sockets.length, 2);
  sockets[1].events.message({data: '{"online":1}'});
  assert.equal(by('h2h-presence').hidden, false);
  assert.equal(by('h2h-presence-count').textContent, '1 player online');
  assert.equal(sockets[1].url.searchParams.get('mode'), 'standard');
  click('h2h-mode-pro');
  assert.equal(sockets[1].closed, true);
  assert.equal(sockets.length, 3);
  assert.equal(sockets[2].url.searchParams.get('mode'), 'pro');
  assert.equal(by('h2h-presence').hidden, true);
  sockets[1].events.message({data: '{"online":99}'});
  assert.equal(by('h2h-presence').hidden, true);
  sockets[2].events.message({data: '{"online":2}'});
  assert.equal(by('h2h-presence-count').textContent, '2 players online');
  click('h2h-close');
  sessionAvailable = false;
  click('h2h-open');
  await new Promise(setImmediate);
  assert.equal(by('h2h-account-view').hidden, false);
  assert.equal(by('h2h-match-view').hidden, true);
});
