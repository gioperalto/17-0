const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {test} = require('node:test');
const vm = require('node:vm');

const tick = () => new Promise(setImmediate);

test('the online-enabled homepage refreshes Trophy Room identity after browser Back', async () => {
  const accounts = [], requests = [], lifecycle = {};
  vm.runInNewContext(readFileSync(`${__dirname}/web/h2h-home.js`, 'utf8'), {
    AbortSignal,
    addEventListener(event, cb) { lifecycle[event] = cb; },
    fetch(path) {
      assert.equal(path, '/api/identity/me');
      return new Promise((resolve, reject) => { requests.push({resolve, reject}); });
    },
    trophies: {setAccount: handle => accounts.push(handle ?? null)},
  });
  const player = {ok: true, json: async () => ({handle: 'velvet-blitz'})};
  requests[0].resolve(player);
  await tick();
  assert.deepEqual(accounts, ['velvet-blitz']);
  lifecycle.pageshow({persisted: false});
  assert.equal(requests.length, 1);
  lifecycle.pagehide?.();
  assert.deepEqual(accounts, ['velvet-blitz', null]);
  lifecycle.pageshow({persisted: true});
  assert.equal(accounts.at(-1), null, 'old account is hidden while identity is pending');
  requests[1].reject(new Error('offline'));
  await tick();
  assert.equal(accounts.at(-1), null, 'failed identity must not restore the old account');
  lifecycle.pageshow({persisted: true});
  lifecycle.pagehide?.();
  requests[2].resolve(player);
  await tick();
  assert.deepEqual(accounts, ['velvet-blitz', null, null]);
  lifecycle.pageshow({persisted: true});
  requests[3].resolve(player);
  await tick();
  assert.equal(accounts.at(-1), 'velvet-blitz');
});
