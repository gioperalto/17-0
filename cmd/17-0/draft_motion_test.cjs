const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

function draftRoom() {
  const elements = new Map();
  const element = () => ({
    textContent: '', children: [], listeners: {},
    addEventListener(type, callback) { this.listeners[type] = callback; },
    append(...nodes) { this.children.push(...nodes); },
    replaceChildren(...nodes) { this.children = nodes; },
    setAttribute() {}, removeAttribute() {}, focus() {},
    closest() { return null; }, contains() { return false; },
    querySelectorAll() { return []; },
  });
  const get = (id) => {
    if (!elements.has(id)) elements.set(id, element());
    return elements.get(id);
  };
  const context = vm.createContext({AbortSignal, document: {
    getElementById: get, createElement: element, activeElement: element(),
  }});
  const run = (code) => vm.runInContext(code, context);
  run(fs.readFileSync(`${__dirname}/web/draft.js`, 'utf8'));
  const command = (action, payload, body, ok = true) => {
    context.fetch = async () => ({ok, json: async () => body});
    context.input = {action, payload};
    return run('command(input.action, input.payload, byID("source"), "Pending", () => "Success", () => byID("next"))');
  };
  return {command, get, setFetch: (fn) => { context.fetch = fn; }};
}

const pair = {season: 2002, name: 'Houston Texans'};
const draft = (locked) => ({
  mode: 'pro', token: 'fixture', franchise: pair, draw: pair, rerolls_used: {},
  roster: ['QB', 'RB', 'WR'].map((slot) => ({slot, pick: locked.includes(slot) ? {player: {name: slot}, draw: pair} : null})),
});

const emphasizedPicks = (room) => room.get('roster').children.flatMap((row) =>
  row.className.split(' ').includes('slot-just-picked') ? [row.children[0].children[0].textContent] : []);

test('Standard sends the chosen alternative player ID for the open slot', async () => {
  const room = draftRoom();
  const standard = {...draft([]), mode: 'standard', previews: {QB: [{id: 'top', name: 'Starter'}, {id: 'second', name: 'Backup'}]}};
  await room.command('start', {}, standard);
  const walk = (node) => [node, ...node.children.flatMap(walk)];
  const choice = walk(room.get('roster')).find((e) => e.type === 'button' && e.textContent === 'Pick Backup');
  assert.ok(choice, 'the alternative has its own pick button');
  let sent;
  room.setFetch(async (url, options) => {
    sent = [url, JSON.parse(options.body)];
    const next = {...standard, roster: standard.roster.map((entry) => entry.slot === 'QB' ? {...entry, pick: {player: {name: 'Backup'}, draw: pair}} : entry)};
    return {ok: true, json: async () => next};
  });
  await choice.listeners.click({detail: 1});
  assert.deepEqual(sent, ['/api/draft/pick', {slot: 'QB', player_id: 'second', token: 'fixture'}]);
  assert.match(room.get('status').textContent, /QB locked: Backup/);
});

test('only the newly selected slot receives the pick animation', async () => {
  const room = draftRoom();
  await room.command('start', {}, draft([]));
  assert.deepEqual(emphasizedPicks(room), []);
  await room.command('pick', {slot: 'QB'}, draft(['QB']));
  assert.deepEqual(emphasizedPicks(room), ['QB']);
  await room.command('pick', {slot: 'WR'}, draft(['QB', 'WR']));
  assert.deepEqual(emphasizedPicks(room), ['WR']);
  await room.command('reroll', {control: 'player_team'}, draft(['QB', 'WR']));
  assert.deepEqual(emphasizedPicks(room), []);
});

test('a rejected pick does not introduce an animation or replace the roster', async () => {
  const room = draftRoom();
  await room.command('start', {}, draft([]));
  const before = room.get('roster').children;
  await room.command('pick', {slot: 'QB'}, {error: 'pick_unavailable'}, false);
  assert.equal(room.get('roster').children, before);
  assert.deepEqual(emphasizedPicks(room), []);
  assert.match(room.get('error').textContent, /No eligible player/);
});
