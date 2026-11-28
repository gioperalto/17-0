const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

function board() {
  class Element {
    textContent = '';
    children = [];
    hidden = false;
    addEventListener() {}
    append(...nodes) { this.children.push(...nodes); }
    replaceChildren() { this.children = []; }
  }
  const elements = new Map();
  const get = (id) => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const context = vm.createContext({document: {getElementById: get, createElement: () => new Element()}});
  vm.runInContext(fs.readFileSync(`${__dirname}/web/draft.js`, 'utf8'), context);
  return (state) => {
    context.state = state;
    vm.runInContext('view = state; renderFranchiseHistory()', context);
    const scores = get('franchise-ratings');
    return {hidden: scores.hidden, lines: scores.children.map((el) => el.textContent)};
  };
}
const franchise_ratings = {overall: 62.5, ownership: 50, talent: 0, coaching: 90, ownership_estimated: true};

test('renders four ratings out of 100, keeps zero, and labels estimates', () => {
  assert.deepEqual(board()({mode: 'standard', franchise_ratings}), {
    hidden: false,
    lines: ['Overall: 62.5 / 100 (estimate)', 'Ownership: 50 / 100 (estimate)', 'Talent: 0 / 100', 'Coaching: 90 / 100'],
  });
});

test('withholds Pro ratings until complete and clears them after reset', () => {
  const render = board();
  const hidden = {hidden: true, lines: []};
  assert.deepEqual(render({mode: 'pro', complete: false, franchise_ratings}), hidden);
  assert.equal(render({mode: 'pro', complete: true, franchise_ratings}).hidden, false);
  assert.deepEqual(render(null), hidden);
});

test('replaces ratings on each render and clears an absent or invalid payload', () => {
  const render = board();
  render({mode: 'standard', franchise_ratings});
  assert.match(render({mode: 'standard', franchise_ratings: {...franchise_ratings, overall: 70}}).lines[0], /70 \/ 100/);
  assert.deepEqual(render({mode: 'standard', franchise_ratings: {...franchise_ratings, coaching: 101}}), {hidden: true, lines: []});
  assert.deepEqual(render({mode: 'standard'}), {hidden: true, lines: []});
});
