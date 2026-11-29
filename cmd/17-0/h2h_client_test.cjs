const {test} = require('node:test');
const assert = require('node:assert/strict');
const {h2hClient, h2hSecondsLeft} = require('./web/h2h-client.js');

test('only an active wait sends a queue heartbeat', async () => {
  const methods = [];
  const client = h2hClient(async (_, method) => {
    methods.push(method);
    return {status: 'idle'};
  });
  await client.status();
  await client.status({status: 'waiting'}, false);
  await client.status({status: 'waiting'});
  assert.deepEqual(methods, ['GET', 'GET', 'PUT']);
});

test('a queued client follows the assigned match and submits the exact pick at its revision', async () => {
  const draft = {id: 'm1', status: 'drafting', draft: {revision: 3}};
  const seen = [];
  const client = h2hClient(async (...args) => {
    seen.push(args);
    return seen.length === 1 ? {status: 'matched', match_id: 'm1'} : draft;
  });
  assert.equal(await client.join(), draft);
  await client.pick(draft, 'WR2', 'other-wr');
  assert.deepEqual(seen, [
    ['/api/h2h/queue', 'POST'], ['/api/h2h/matches/m1', 'GET'],
    ['/api/h2h/matches/m1/pick', 'POST', {revision: 3, slot: 'WR2', player_id: 'other-wr'}],
  ]);
});

test('reroll sends only the control and current revision for the encoded match ID', async () => {
  const calls = [];
  const client = h2hClient(async (...args) => calls.push(args));
  await client.reroll({id: 'match/id', draft: {revision: 4}}, 'franchise_team');
  assert.deepEqual(calls, [['/api/h2h/matches/match%2Fid/reroll', 'POST', {revision: 4, control: 'franchise_team'}]]);
});

test('cancellation racing a match assignment follows the match instead of discarding it', async () => {
  const draft = {id: 'm2', status: 'drafting'};
  const client = h2hClient(async (path, method) => {
    if (method === 'DELETE') return {status: 'matched', match_id: 'm2'};
    assert.equal(path, '/api/h2h/matches/m2');
    return draft;
  });
  assert.equal(await client.leave(), draft);
});

test('refresh resumes a settled result and the default pick omits player_id', async () => {
  const match = {id: 'm3', status: 'settled'};
  const seen = [];
  const client = h2hClient(async (...args) => {
    seen.push(args);
    return seen.length === 1 ? {status: 'settled', match_id: 'm3'} : match;
  });
  assert.equal(await client.status(), match);
  await client.pick({id: 'm4', draft: {revision: 0}}, 'D/ST');
  assert.deepEqual(seen, [
    ['/api/h2h/queue', 'GET'], ['/api/h2h/matches/m3', 'GET'],
    ['/api/h2h/matches/m4/pick', 'POST', {revision: 0, slot: 'D/ST'}],
  ]);
});

test('the deadline clock rounds up during the last second and stops at zero', () => {
  const deadline = '2026-11-29T12:00:00Z';
  const end = Date.parse(deadline);
  assert.equal(h2hSecondsLeft(deadline, end - 60000), 60);
  assert.equal(h2hSecondsLeft(deadline, end - 1), 1);
  assert.equal(h2hSecondsLeft(deadline, end), 0);
  assert.equal(h2hSecondsLeft(deadline, end + 1), 0);
  assert.equal(h2hSecondsLeft(null, end), null);
});

test('watching an immutable result still discovers a newly assigned challenge match', async () => {
  const settled = {id: 'm1', status: 'settled'};
  const active = {id: 'm2', status: 'drafting', ranked: false};
  const seen = [];
  const client = h2hClient(async (path, method) => {
    seen.push([path, method]);
    if (seen.length === 1) return {status: 'settled', match_id: 'm1'};
    if (seen.length === 2) return {status: 'matched', match_id: 'm2'};
    return active;
  });
  assert.equal(await client.status(settled), settled);
  assert.equal(await client.status(settled), active);
  assert.deepEqual(seen, [
    ['/api/h2h/queue', 'GET'], ['/api/h2h/queue', 'GET'], ['/api/h2h/matches/m2', 'GET'],
  ]);
});
