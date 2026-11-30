const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

function board() {
  class Element {
    text = '';
    get textContent() { return this.text + this.children.map((el) => el.textContent).join(''); }
    set textContent(text) { this.text = text; this.children = []; }
    children = [];
    hidden = false;
    open = false;
    attrs = {};
    style = {setProperty() {}};
    listeners = {};
    addEventListener(event, handler) { this.listeners[event] = handler; }
    setAttribute(key, val) { this.attrs[key] = val; }
    removeAttribute(key) { delete this.attrs[key]; }
    select() { this.selected = true; }
    showModal() { this.open = true; }
    close() { this.open = false; }
    focus() { document.activeElement = this; }
    append(...nodes) { this.children.push(...nodes); }
    replaceChildren(...nodes) { this.children = nodes; this.text = ''; }
  }
  const elements = new Map();
  const get = (id) => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  const document = {getElementById: get, createElement: () => new Element()};
  const context = vm.createContext({navigator:{}, document});
  vm.runInContext(fs.readFileSync(`${__dirname}/web/draft.js`, 'utf8'), context);
  const render = (state) => {
    context.state = state;
    vm.runInContext('view = state; renderFranchiseHistory()', context);
    const scores = get('franchise-ratings');
    return {hidden: scores.hidden, lines: scores.children.map((el) => el.textContent)};
  };
  return Object.assign(render, {get, run: (code) => vm.runInContext(code, context)});
}
const franchise_ratings = {overall: 62.5, ownership: 50, talent: 0, coaching: 90, ownership_estimated: true};

test('renders four game ratings and explains thin evidence once', () => {
  const render = board();
  assert.deepEqual(render({mode: 'standard', franchise_ratings}), {
    hidden: false,
    lines: ['Overall: 62.5 / 100', 'Ownership: 50 / 100', 'Talent: 0 / 100', 'Coaching: 90 / 100'],
  });
  const note = render.get('franchise-ratings-note');
  assert.match(note.textContent, /Game ratings.*limited.*Ownership/i);
  render({mode: 'pro', complete: false, franchise_ratings});
  assert.equal(note.hidden, true);
  assert.equal(note.textContent, '');
  render({mode: 'pro', complete: true, franchise_ratings: {...franchise_ratings, coaching_estimated: true}});
  assert.match(note.textContent, /Ownership and Coaching/);
  render({mode: 'standard', franchise_ratings: {...franchise_ratings, ownership_estimated: false}});
  assert.doesNotMatch(note.textContent, /limited/);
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

test('colors all score ranges, keeps missing scores neutral and preserves the 95 cutoff', () => {
  const ui = board();
  for (const [score, tone] of [[0, 'red'], [59.99, 'red'], [60, 'orange'], [69.99, 'orange'], [70, 'yellow'], [79.99, 'yellow'], [80, 'light-green'], [94.99, 'light-green'], [95, 'dark-green'], [100, 'dark-green']]) {
    ui.run(`{const c = byID('test-player'); c.replaceChildren(); playerDetails(c, {name:'Player',rating:${score}}, '');}`);
    const row = ui.get('test-player').children[1];
    assert.equal(row.children[0]?.className, `score-chip tone-${tone}`, String(score));
  }
  ui.run('playerDetails(byID("unrated"), {name:"Player"}, "")');
  assert.equal(ui.get('unrated').children[1].textContent, 'Not scored');
  assert.equal(ui.get('unrated').children[1].children.length, 0);
  ui({mode: 'standard', franchise_ratings: {overall: 94.99, ownership: 49, talent: 65, coaching: 95, ownership_estimated: true}});
  const lines = ui.get('franchise-ratings').children;
  assert.equal(lines[0].textContent, 'Overall: 94.9 / 100');
  assert.deepEqual(lines.map((line) => line.children[0].className), ['score-chip tone-light-green', 'score-chip tone-red', 'score-chip tone-orange', 'score-chip tone-dark-green']);
});

test('grades every valid final record, never an incomplete draft', () => {
  const ui = board();
  ui.run('view = {complete:false, results:{wins:17, losses:0, recap:"Recap"}}; openResults()');
  assert.equal(ui.get('results-dialog').open, false);
  const grades = ['F','F','F','F','F','D','D','C','C','C','B','B','A','A','A','A','S','S+'];
  const gradeTones = {'F':'red','D':'orange','C':'yellow','B':'light-green','A':'emerald','S':'dark-green','S+':'gold'};
  const tones = new Map();
  for (const [wins, grade] of grades.entries()) {
    ui.get('results-dialog').open = false;
    ui.run(`view = {complete:true, results:{wins:${wins}, losses:${17-wins}, recap:"Recap", grade:'${grade}', grade_tone:'${gradeTones[grade]}'}}; openResults()`);
    assert.equal(ui.get('results-record').textContent, `${wins}–${17-wins}`);
    const chip = ui.get('results-grade');
    assert.equal(chip.textContent, grade);
    assert.match(chip.className, /tone-/);
    if (tones.has(grade)) assert.equal(chip.className, tones.get(grade));
    tones.set(grade, chip.className);
  }
  assert.equal(new Set(tones.values()).size, 7);
});

test('shows all played games and absences without counterfactuals, and clears results on reset', () => {
  for (const mode of ['standard', 'pro']) {
    const ui = board();
    ui.run(`view = {mode:'${mode}', complete:true, roster:[{slot:'QB',pick:{player:{name:'Casey'}}}],
      results:{wins:16, losses:1, recap:'Recap\\n\\nInjury details', timeline:Array.from({length:17}, (_, i) => ({
        number:i+1, opponent:'Opponent', venue:i===7?'neutral':'home', won:i!==7, wins:i+1-(i>=7), losses:+(i>=7),
        ...('${mode}' === 'standard'
          ? {injuries:i===7?[{player:'Casey'},{player:'Taylor'}]:[]}
          : {absences:i===7?[{player:'Casey',decisive:true},{player:'Taylor',decisive:false}]:[]})
      }))}}; openResults()`);
    const timeline = ui.get('results-timeline');
    assert.equal(ui.get('results-recap').hidden, true);
    assert.equal(timeline.children.length, 0);
    ui.get('see-results').listeners.click();
    assert.equal(ui.get('results-recap').hidden, false);
    assert.equal(ui.get('see-results').hidden, true);
    assert.equal(ui.run('document.activeElement'), ui.get('results-recap-title'));
    assert.equal(timeline.children.length, 17);
    const gameHeader = timeline.children[7].children[0];
    assert.equal(gameHeader.className, 'game-card-header');
    assert.equal(gameHeader.children[0].textContent, 'Game 8: OpponentNeutral site');
    assert.equal(gameHeader.children[1].className, 'game-outcome game-loss');
    assert.equal(gameHeader.children[1].textContent, 'Loss');
    assert.equal(gameHeader.children[2].textContent, '7–1 overall');
    assert.equal(timeline.children[0].children[0].children[1].className, 'game-outcome game-win');
    assert.deepEqual(Array.from(timeline.children[7].children[1].children, row => row.textContent), ['Casey out', 'Taylor out']);
    assert.equal(ui.get('results-roster').textContent, 'QB: Casey');
    ui.get('close-results').listeners.click();
    assert.equal(ui.get('results-recap').hidden, true);
    assert.equal(timeline.children.length, 0);
    assert.equal(ui.run('document.activeElement'), ui.get('view-results'));
    ui.get('view-results').listeners.click();
    assert.equal(ui.get('see-results').hidden, false);
    ui.get('see-results').listeners.click();
    assert.equal(timeline.children.length, 17);
    ui.run('resetDraft()');
    assert.equal(timeline.children.length, 0);
    assert.equal(ui.get('results-roster').textContent, '');
    assert.equal(ui.get('results-grade').textContent, '');
    assert.equal(ui.get('results-dialog').open, false);
  }
});

test('copies only the card link, offers selectable fallback and resets share UI', async () => {
  const ui = board();
  ui.run(`view = {mode:'pro',complete:true,results:{wins:17,losses:0,recap:'Recap',grade:'S+',grade_tone:'gold',
    share:{url:'https://game.example/share/pro/17',intent_url:'https://x.com/intent/tweet?url=share'}}}; openResults()`);
  assert.equal(ui.get('results-difficulty').textContent, 'Pro · Hard');
  assert.equal(ui.get('results-dialog').className, 'modal-card results-pro');
  assert.equal(ui.get('share-x').attrs.href,'https://x.com/intent/tweet?url=share');
  await ui.get('copy-result').listeners.click();
  assert.equal(ui.get('manual-share').hidden,false);
  assert.equal(ui.get('manual-share-url').value,'https://game.example/share/pro/17');
  assert.ok(ui.get('manual-share-url').selected);
  ui.run('let copied; navigator.clipboard={writeText: async (text) => {copied=text;}}');
  await ui.get('copy-result').listeners.click();
  assert.equal(ui.run('copied'),'https://game.example/share/pro/17');
  assert.equal(ui.get('share-status').textContent,'Link copied.');
  ui.run('resetDraft()');
  assert.equal(ui.get('share-x').attrs.href, undefined);
  assert.equal(ui.get('manual-share-url').value,'');
});

test('announces atomic waiting position and never shows rank after claim or reset', () => {
  const ui = board();
  ui.run('showSeasonQueue({state:"waiting", rank:3, total:7})');
  assert.equal(ui.get('season-message').textContent, 'your season is being tabulated.');
  assert.equal(ui.get('season-position').textContent, 'You are 3 of 7 in line.');
  ui.run('showSeasonQueue({state:"processing", rank:3, total:7})');
  assert.equal(ui.get('season-position').textContent, '');
  ui.run('showSeasonQueue({state:"waiting", rank:4, total:3})');
  assert.equal(ui.get('season-position').textContent, '');
  ui.run('resetDraft()');
  assert.equal(ui.get('season-progress').hidden, true);
});


test('celebrates only a perfect season, once per draft', () => {
  for (const mode of ['standard', 'pro']) {
    const ui = board();
    ui.run(`globalThis.matchMedia = () => ({matches:true}); view = {mode:'${mode}',complete:true,results:{wins:16,losses:1,recap:'Recap'}}; openResults()`);
    assert.equal(ui.get('perfect-season').hidden, true);
    assert.doesNotMatch(ui.get('results-dialog').attrs['aria-describedby'], /perfect-season/);
    assert.equal(ui.get('results-confetti').children.length, 0);
    ui.run('dismissResults(); view.results.wins = 17; view.results.losses = 0; openResults()');
    assert.equal(ui.get('perfect-season').hidden, false);
    assert.match(ui.get('results-dialog').attrs['aria-describedby'], /perfect-season/);
    assert.ok(ui.get('results-confetti').children.length > 0);
    ui.run('dismissResults(); openResults()');
    assert.equal(ui.get('perfect-season').hidden, false);
    assert.equal(ui.get('results-confetti').children.length, 0);
    ui.run(`resetDraft(); view = {mode:'${mode}',complete:true,results:{wins:17,losses:0,recap:'Recap'}}; openResults()`);
    assert.ok(ui.get('results-confetti').children.length > 0);
  }
});

test('reduced motion keeps the perfect season label without confetti', () => {
  const ui = board();
  ui.run(`globalThis.matchMedia = () => ({matches:false}); view = {mode:'pro',complete:true,results:{wins:17,losses:0,recap:'Recap'}}; openResults()`);
  assert.equal(ui.get('perfect-season').hidden, false);
  assert.equal(ui.get('results-confetti').children.length, 0);
});


test('franchise leadership lists people and titles without week or game counts', () => {
  const ui = board();
  ui({mode: 'standard', leadership: {
    owners: [{name: 'Owner', first_week: 1, last_week: 17, games: 16}],
    personnel: [{name: '', first_week: 13, last_week: 17, games: 5}],
    personnel_notes: [{first_week: 13, last_week: 17, games: 5, label: 'Shared duties', detail: 'Staff shared roster decisions.'}],
    coaches: [{name: 'Coach', interim: true, first_week: 17, last_week: 17, games: 1}],
  }});
  const text = ui.get('franchise-leadership-roles').textContent;
  assert.match(text, /Owner.*Shared duties.*Staff shared roster decisions.*Coach.*Interim head coach/);
  assert.doesNotMatch(text, /Weeks? \d|\d+ games?/i);
  const html = fs.readFileSync(`${__dirname}/web/index.html`, 'utf8');
  assert.match(html, /id="franchise-leadership-title"[^>]*>Leadership<\/h3>/);
});
