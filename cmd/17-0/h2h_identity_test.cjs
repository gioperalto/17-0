const assert = require('node:assert/strict');
const {test} = require('node:test');
const {initH2HIdentity} = require('./web/h2h-identity.js');

function fixture(responses) {
  const seen = [], sessions = [], matches = [], copied = [];
  const expected = responses.map(response => response.slice(0, 3));
  const pageEvents = new Map();
  const doc = {
    defaultView: {
      navigator: {clipboard: {async writeText(text) { copied.push(text); }}},
      addEventListener(name, fn) { pageEvents.set(name, fn); },
      removeEventListener(name) { pageEvents.delete(name); },
    },
    createElement(tag) {
      return {
        tag, ownerDocument: doc, children: [], listeners: {}, value: '', style: {},
        setAttribute() {}, append(...items) { this.children.push(...items); },
        replaceChildren(...items) { this.children = items; },
        addEventListener(name, fn) { this.listeners[name] = fn; },
        focus() { doc.activeElement = this; },
      };
    },
  };
  const root = doc.createElement('section');
  const identity = initH2HIdentity(root, async (path, method = 'GET', body) => {
    seen.push([method, path, body]);
    const response = responses.shift();
    assert.ok(response, `unexpected ${method} ${path}`);
    assert.deepEqual([method, path, body], response.slice(0, 3));
    if (response[3] instanceof Error) throw response[3];
    return response[3];
  }, {onSession: p => sessions.push(p), onMatch: id => matches.push(id)});
  function* walk(node) {
    yield node;
    for (const child of node.children) yield* walk(child);
  }
  function find(tag, text, within = () => true) {
    const node = [...walk(root)].find(n => n.tag === tag && (text === undefined || n.textContent === text) && within(n));
    assert.ok(node, `missing ${tag} ${text ?? ''}`);
    return node;
  }
  return {
    identity, seen, sessions, matches, copied, pageEvents, find,
    click: text => find('button', text).listeners.click(),
    submit: () => find('form').listeners.submit({preventDefault() {}}),
    text: () => [...walk(root)].map(n => n.textContent).filter(Boolean).join(' '),
    done: () => assert.deepEqual(seen, expected),
  };
}

const me = '/api/identity/me';
const player = {handle: 'player-0000000001'};
const error = (status, code) => Object.assign(new Error(code), {status});
const get = (path, response) => ['GET', path, undefined, response];
const post = (path, body, response) => ['POST', path, body, response];

test('creation keeps the one-time code in memory, warns on unload, and clears it on acknowledgment', async () => {
  let resolveCreate;
  const created = new Promise(resolve => { resolveCreate = resolve; });
  const f = fixture([
    get(me, error(401, 'identity_required')),
    post('/api/identity/create', {}, created),
    post('/api/identity/logout', {}, {}),
  ]);
  await f.identity.start();
  const submit = f.find('button', 'Create account').listeners.click;
  const pending = submit();
  assert.equal(f.find('button', 'Create account').disabled, true);
  await submit();
  assert.equal(f.seen.length, 2);
  resolveCreate({...player, recovery_code: 'new-secret'});
  await pending;
  assert.deepEqual(f.sessions, [null, player]);
  assert.equal(f.find('code').textContent, 'new-secret');
  assert.match(f.text(), /only.*once/i);
  assert.ok(f.pageEvents.has('beforeunload'));
  let warned = false;
  f.pageEvents.get('beforeunload')({preventDefault() { warned = true; }});
  assert.equal(warned, true);
  await f.click('Copy recovery code');
  assert.deepEqual(f.copied, ['new-secret']);
  f.identity.stop();
  assert.equal(f.text(), '');
  await f.identity.start();
  assert.equal(f.find('code').textContent, 'new-secret');
  await f.click('I saved my recovery code');
  assert.doesNotMatch(f.text(), /new-secret/);
  assert.equal(f.pageEvents.has('beforeunload'), false);
  await f.click('Sign out');
  assert.deepEqual(f.sessions, [null, player, null]);
  f.done();
});

test('completed sign-out updates account consumers after the lobby closes', async () => {
  let finish;
  const logout = new Promise(resolve => { finish = resolve; });
  const f = fixture([get(me, player), post('/api/identity/logout', {}, logout)]);
  await f.identity.start();
  const pending = f.click('Sign out');
  f.identity.stop();
  finish(null);
  await pending;
  assert.deepEqual(f.sessions, [player, null]);
  assert.equal(f.text(), '');
  f.done();
});

test('recovery retains the replacement until confirmation succeeds', async () => {
  const f = fixture([
    get(me, error(401, 'identity_required')),
    post('/api/identity/recover', {recovery_code: 'old-secret'}, error(401, 'old-secret')),
    post('/api/identity/recover', {recovery_code: 'old-secret'}, {...player, recovery_code: 'replacement-secret'}),
    post('/api/identity/recover/confirm', {recovery_code: 'replacement-secret'}, error(503)),
    post('/api/identity/recover/confirm', {recovery_code: 'replacement-secret'}, {}),
  ]);
  await f.identity.start();
  assert.equal(f.find('label').textContent, 'Recovery code');
  const input = f.find('input');
  assert.equal(input.type, 'password');
  input.value = 'old-secret';
  await f.submit();
  assert.equal(input.value, '');
  assert.match(f.text(), /invalid or already used/i);
  assert.doesNotMatch(f.text(), /old-secret/);
  f.find('input').value = 'old-secret';
  await f.submit();
  assert.match(f.text(), /your previous code still works/i);
  assert.equal(f.find('code').textContent, 'replacement-secret');
  assert.deepEqual(f.sessions, [null]);
  await f.click('I saved my recovery code');
  assert.match(f.text(), /temporarily unavailable/i);
  assert.equal(f.find('code').textContent, 'replacement-secret');
  assert.deepEqual(f.sessions, [null]);
  await f.click('I saved my recovery code');
  assert.doesNotMatch(f.text(), /replacement-secret/);
  assert.deepEqual(f.sessions, [null, player]);
  f.done();
});

const contacts = '/api/h2h/contacts';
const challenges = '/api/h2h/challenges';
const other = {handle: 'player-0000000002', score: 0, tier: 1, league: 'Garbage Time', wins: 0, losses: 3, quickplay: {wins: 2, losses: 1}, achievements: ['elite'], badges: [{id: 'elite', name: 'All-Pro Assembly', source: 'server'}, {id: 'perfect', name: 'The Perfect Script', source: 'legacy'}]};
const otherProfile = `/api/h2h/profiles/${other.handle}`;

test('public profile opens without a session and links to the public route only', async () => {
  const f = fixture([get(me, error(401)), get(otherProfile, other)]);
  await f.identity.showProfile(other.handle);
  assert.match(f.text(), /Quick Play Record \(W–L\) 2–1/);
  assert.doesNotMatch(f.text(), /#undefined|\bRank\b/);
  assert.match(f.text(), /Pro Arena Standings unavailable\./);
  assert.match(f.text(), /Player 0000000002/);
  assert.doesNotMatch(f.text(), /player-0000000002/);
  assert.match(f.text(), /All-Pro Assembly/);
  assert.match(f.text(), /The Perfect Script.*Browser import/);
  assert.equal(f.find('a', 'Public profile link').href, `/?player=${other.handle}`);
  assert.doesNotMatch(f.text(), /Add contact|Send unranked challenge/);
  f.done();
});

test('public profile keeps each ladder’s stats under its own heading', async () => {
  const pro = {rank: 9, league: 'Pro League', score: 1000, wins: 0, losses: 0};
  const f = fixture([get(me, error(401)), get(otherProfile, {...other, quickplay: {...other.quickplay, rank: 4}, pro, badges: []})]);
  await f.identity.showProfile(other.handle);
  const pairs = list => list.children.map(group => group.children.map(item => item.textContent));
  f.find('h3', 'Online standings');
  const cards = ['Quick Play', 'Pro Arena'].map(mode => {
    const heading = f.find('h4', mode);
    return f.find('div', undefined, n => n.children.includes(heading));
  });
  assert.deepEqual(cards.map(card => pairs(card.children.find(n => n.tag === 'dl'))), [
    [['Rank', '#4'], ['Record (W–L)', '2–1']],
    [['Rank', '#9'], ['Score', '1000'], ['Record (W–L)', '0–0']],
  ]);
  assert.match(f.text(), /No achievements on this profile yet\./);
  f.done();
});

test('profile lookup accepts the same relative link shown on a profile', async () => {
  const f = fixture([get(me, player), get(otherProfile, other)]);
  await f.identity.start();
  f.find('input').value = `/?player=${other.handle}`;
  await f.submit();
  assert.equal(f.find('a', 'Public profile link').href, `/?player=${other.handle}`);
  f.done();
});

test('same-name contacts and invitation senders remain distinguishable', async () => {
  const a = 'velvet-blitz-deadbeef', b = 'velvet-blitz-12345678';
  const incoming = sender => ({id: sender, sender, recipient: player.handle, status: 'pending'});
  const f = fixture([
    get(me, player), get(contacts, {contacts: [{handle: a}, {handle: b}]}),
    get(challenges, {challenges: [incoming(a), incoming(b)]}),
    ['DELETE', `${contacts}/${b}`, undefined, undefined],
  ]);
  await f.identity.start();
  await f.click('Contacts and invitations');
  assert.match(f.text(), /From Velvet Blitz · deadbeef/);
  assert.match(f.text(), /From Velvet Blitz · 12345678/);
  await f.click('Remove Velvet Blitz · 12345678');
  f.find('button', 'Remove Velvet Blitz · deadbeef');
  assert.doesNotMatch(f.text(), /Remove Velvet Blitz · 12345678/);
  f.done();
});

test('contacts can be added from a profile and removed from the private list', async () => {
  const f = fixture([
    get(me, player), get(otherProfile, other),
    ['PUT', `${contacts}/${other.handle}`, undefined, undefined],
    get(contacts, {contacts: [{handle: other.handle}]}), get(challenges, {challenges: []}),
    ['DELETE', `${contacts}/${other.handle}`, undefined, undefined],
  ]);
  await f.identity.start();
  await f.identity.showProfile(other.handle);
  await f.click('Add contact');
  assert.match(f.text(), /Contact added/);
  await f.click('Contacts and invitations');
  await f.click('Remove Player 0000000002');
  assert.match(f.text(), /No contacts yet/);
  assert.doesNotMatch(f.text(), new RegExp(other.handle));
  f.done();
});

test('outgoing and incoming unranked invitations expose only the applicable actions', async () => {
  const expiry = '2100-01-01T00:00:00Z';
  const outgoing = {id: 'send', sender: player.handle, recipient: other.handle, status: 'pending', expiresAt: expiry, ranked: false};
  const incoming = {id: 'accept', sender: other.handle, recipient: player.handle, status: 'pending', expiresAt: expiry, ranked: false};
  const decline = {...incoming, id: 'decline'};
  const expired = {...incoming, id: 'old', status: 'expired'};
  const f = fixture([
    get(me, player), get(otherProfile, other),
    post(challenges, {handle: other.handle}, outgoing),
    get(contacts, {contacts: []}), get(challenges, {challenges: [outgoing, incoming, decline, expired]}),
    post(`${challenges}/send/cancel`, undefined, {...outgoing, status: 'cancelled'}),
    post(`${challenges}/decline/decline`, undefined, {...decline, status: 'declined'}),
    post(`${challenges}/accept/accept`, undefined, {...incoming, status: 'accepted', matchId: 'match-123'}),
  ]);
  await f.identity.start();
  await f.identity.showProfile(other.handle);
  await f.click('Send unranked challenge');
  assert.match(f.text(), /Invitation sent/);
  await f.click('Contacts and invitations');
  const list = f.find('ol');
  const buttons = row => row.children.filter(n => n.tag === 'button');
  const labels = row => buttons(row).map(n => n.textContent);
  assert.deepEqual(list.children.map(labels), [['Cancel'], ['Accept', 'Decline'], ['Accept', 'Decline'], []]);
  await f.click('Cancel');
  await buttons(f.find('ol').children[2])[1].listeners.click();
  await f.click('Accept');
  assert.deepEqual(f.matches, ['match-123']);
  assert.match(f.text(), /cancelled.*accepted.*declined.*expired/);
  await f.click('Open match');
  assert.deepEqual(f.matches, ['match-123', 'match-123']);
  f.done();
});

test('an unavailable account service allows retry without treating an outage as sign-out', async () => {
  const f = fixture([get(me, error(503)), get(me, player)]);
  await f.identity.start();
  assert.match(f.text(), /temporarily unavailable/);
  assert.deepEqual(f.sessions, []);
  await f.click('Retry account check');
  assert.deepEqual(f.sessions, [player]);
  f.done();
});

test('an expired session clears the private contacts view and reports sign-out', async () => {
  const f = fixture([
    get(me, player),
    get(contacts, {contacts: [{handle: other.handle}]}), get(challenges, {challenges: []}),
    ['DELETE', `${contacts}/${other.handle}`, undefined, error(401, 'session_required')],
  ]);
  await f.identity.start();
  await f.click('Contacts and invitations');
  await f.click('Remove Player 0000000002');
  assert.match(f.text(), /Sign in again/);
  assert.doesNotMatch(f.text(), new RegExp(other.handle));
  assert.deepEqual(f.sessions, [player, null]);
  f.done();
});

test('a pending acceptance does not reopen match UI after the user leaves the panel', async () => {
  let resolveAccept;
  const accepted = new Promise(resolve => { resolveAccept = resolve; });
  const incoming = {id: 'late', sender: other.handle, recipient: player.handle, status: 'pending', ranked: false};
  const f = fixture([
    get(me, player), get(contacts, {contacts: []}), get(challenges, {challenges: [incoming]}),
    post(`${challenges}/late/accept`, undefined, accepted),
  ]);
  await f.identity.start();
  await f.click('Contacts and invitations');
  const pending = f.click('Accept');
  f.identity.stop();
  resolveAccept({...incoming, status: 'accepted', matchId: 'late-match'});
  await pending;
  assert.equal(f.text(), '');
  assert.deepEqual(f.matches, []);
  f.done();
});
