const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

test('H2H starts directly and restores presence after browser navigation', async () => {
  const nodes = new Map(), sockets = [], lifecycle = {};
  let matchStarts = 0, publishState, openInvitation, followQueue, sessionReads = 0;
  let session = {handle: "velvet-blitz"};
  const explicitOpens = [], accounts = [];
  const by = id => {
    if (!nodes.has(id)) nodes.set(id, {
      events: {}, addEventListener(name, cb) { this.events[name] = cb; },
      setAttribute(attr, value) { if (attr === "aria-pressed") this.pressed = value; }, focus() {}, replaceChildren() {}, contains: () => false,
    });
    return nodes.get(id);
  };
  const click = id => by(id).events.click();
  let status = 'idle';
  vm.runInNewContext(readFileSync(`${__dirname}/web/h2h-lobby.js`, 'utf8'), {
    document: {getElementById: by, querySelector: () => null},
    location: {href: 'https://example.test/head-to-head'}, URL, AbortSignal, setTimeout, clearTimeout,
    fetch: async () => ({ok: true, json: async () => null}),
    addEventListener(event, cb) { lifecycle[event] = cb; },
    initH2HMatch(_root, _request, {onState, onFollowQueue}) {
      publishState = onState;
      followQueue = onFollowQueue;
      return {stop() {}, openMatch(id) { explicitOpens.push(id); }, start() { matchStarts++; onFollowQueue?.(); onState({status, mode: "pro"}, status === "waiting" || status === "drafting"); }};
    },
    initH2HIdentity(_root, _request, {onSession, onMatch}) {
      openInvitation = onMatch;
      return {stop() {}, canOpenPlay: () => Boolean(session), async start() { sessionReads++; onSession(await session); }};
    },
    trophies: {setAccount(handle) { accounts.push(handle); }},
    WebSocket: class {
      constructor(url) { this.url = url; this.events = {}; sockets.push(this); }
      addEventListener(event, cb) { this.events[event] = cb; }
      close() { this.closed = true; }
    },
  });
  await new Promise(setImmediate);
  assert.ok(matchStarts > 0);
  assert.equal(by('h2h-account-view').hidden, true);
  assert.equal(by('h2h-match-view').hidden, false);
  assert.equal(by('h2h-mode-quickplay').pressed, 'true');
  assert.equal(sockets.length, 0, 'Quick Play does not participate in live presence');
  click('h2h-account-tab');
  assert.equal(by('h2h-mode-toggle').hidden, true);
  click('h2h-match-tab');
  click('h2h-mode-pro');
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].url.searchParams.get('mode'), 'pro');
  publishState({status: 'waiting'}, true);
  sockets[0].events.message({data: '{"online":1}'});
  assert.equal(by('h2h-presence').hidden, false);
  assert.equal(by('h2h-mode-pro').disabled, true);
  lifecycle.pagehide();
  status = 'idle';
  assert.equal(sockets[0].closed, true);
  assert.equal(by('h2h-presence').hidden, true);
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.equal(by('h2h-mode-pro').disabled, false);
  click('h2h-match-tab');
  assert.equal(sockets.length, 2);
  sockets[1].events.message({data: '{"online":1}'});
  assert.equal(by('h2h-presence').hidden, false);
  assert.equal(by('h2h-presence-count').textContent, '1 player online');
  assert.equal(sockets[1].url.searchParams.get('mode'), 'pro');
  click('h2h-mode-quickplay');
  assert.equal(sockets[1].closed, true);
  assert.equal(sockets.length, 2);
  click('h2h-mode-pro');
  assert.equal(sockets.length, 3);
  assert.equal(sockets[2].url.searchParams.get('mode'), 'pro');
  assert.equal(by('h2h-presence').hidden, true);
  sockets[1].events.message({data: '{"online":99}'});
  assert.equal(by('h2h-presence').hidden, true);
  sockets[2].events.message({data: '{"online":2}'});
  assert.equal(by('h2h-presence-count').textContent, '2 players online');
  publishState({status: 'drafting'}, true);
  assert.equal(by('h2h-view-toggle').hidden, true);
  assert.equal(by('h2h-play-tools').hidden, true);
  assert.equal(by('h2h-beta-notice').hidden, true);
  publishState({status: 'settled'}, false);
  assert.equal(by('h2h-view-toggle').hidden, false);
  assert.equal(by('h2h-play-tools').hidden, false);
  assert.equal(by('h2h-beta-notice').hidden, false);

  openInvitation('old-invitation');
  followQueue?.();
  lifecycle.pagehide();
  const beforeRestore = matchStarts;
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.deepEqual(explicitOpens, ['old-invitation'], 'Back must not bypass the active queue');
  assert.ok(matchStarts > beforeRestore);
  assert.equal(sessionReads, 3);

  openInvitation('current-invitation');
  lifecycle.pagehide();
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.deepEqual(explicitOpens, ['old-invitation', 'current-invitation', 'current-invitation']);

  click('h2h-account-tab');
  lifecycle.pagehide();
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  click('h2h-match-tab');
  lifecycle.pagehide();
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.deepEqual(explicitOpens, ['old-invitation', 'current-invitation', 'current-invitation'],
    'starting queue polling after restoring Account must discard the invitation target');

  click('h2h-leaderboard-tab');
  click('h2h-leaderboard-pro');
  lifecycle.pagehide();
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.equal(by('h2h-leaderboard-view').hidden, false);
  assert.equal(by('h2h-leaderboard-pro').pressed, 'true');

  click('h2h-account-tab');
  lifecycle.pagehide();
  const beforeExpiredRestore = matchStarts;
  let confirm;
  session = new Promise(resolve => { confirm = resolve; });
  lifecycle.pageshow({persisted: true});
  await new Promise(setImmediate);
  assert.equal(by('h2h-match-tab').hidden, true);
  assert.equal(accounts.at(-1), undefined);
  assert.equal(matchStarts, beforeExpiredRestore);
  session = null;
  confirm(null);
  await new Promise(setImmediate);
  assert.equal(sessionReads, 8, 'Back must recheck the account');
  assert.equal(by('h2h-match-tab').hidden, true);
  assert.equal(by('h2h-match-view').hidden, true);
  assert.equal(matchStarts, beforeExpiredRestore);
});
