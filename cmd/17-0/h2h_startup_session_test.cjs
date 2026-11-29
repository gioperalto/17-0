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
      return new Promise(resolve => { requests.push(resolve); });
    },
    trophies: {setAccount: handle => accounts.push(handle ?? null)},
  });
  const player = {ok: true, json: async () => ({handle: 'velvet-blitz'})};
  requests[0](player);
  await tick();
  assert.deepEqual(accounts, ['velvet-blitz']);
  lifecycle.pageshow({persisted: false});
  assert.equal(requests.length, 1);
  lifecycle.pageshow({persisted: true});
  lifecycle.pageshow({persisted: true});
  requests[2]({status: 401});
  await tick();
  requests[1](player);
  await tick();
  assert.deepEqual(accounts, ['velvet-blitz', null]);
});
