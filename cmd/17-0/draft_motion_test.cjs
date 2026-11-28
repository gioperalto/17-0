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
  return {command, get};
}

const pair = {season: 2002, name: 'Houston Texans'};
const draft = (locked) => ({
  mode: 'pro', token: 'fixture', franchise: pair, draw: pair, rerolls_used: {},
  roster: ['QB', 'RB', 'WR'].map((slot) => ({slot, pick: locked.includes(slot) ? {player: {name: slot}, draw: pair} : null})),
});

const emphasizedPicks = (room) => room.get('roster').children.flatMap((row) =>
  row.className.split(' ').includes('slot-just-picked') ? [row.children[0].children[0].textContent] : []);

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
