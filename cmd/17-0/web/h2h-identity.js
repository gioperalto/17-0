"use strict";

function initH2HIdentity(root, request, {onSession, onMatch} = {}) {
  const displayName = typeof module !== "undefined" && module.exports ? require("./h2h-client.js").h2hDisplayName : h2hDisplayName;
  const doc = root.ownerDocument;
  const page = doc.defaultView;
  const identity = '/api/identity';
  const social = '/api/h2h';
  let active = false, pending, controls = [], visit = 0;
  let player, recovery = '', message = '', failure = '', reported;
  let confirmingRecovery = false;
  let screen = 'account', profile, contacts = [], challenges = [];

  function node(tag, text, parent = root) {
    const el = doc.createElement(tag);
    if (text !== undefined) el.textContent = text;
    parent.append(el);
    return el;
  }

  function button(text, action, parent = root) {
    const el = node('button', text, parent);
    el.type = 'button';
    el.className = 'button';
    el.addEventListener('click', () => active && !pending && action());
    controls.push(el);
    return el;
  }

  function form(label, submit, action, secret = false) {
    const form = node('form');
    const caption = node('label', label, form);
    const input = node('input', undefined, caption);
    input.type = secret ? 'password' : 'text';
    input.autocomplete = 'off';
    input.spellcheck = false;
    input.required = true;
    input.className = 'input';
    const trigger = node('button', submit, form);
    trigger.type = 'submit';
    trigger.className = 'button';
    controls.push(trigger, input);
    form.addEventListener('submit', event => {
      event.preventDefault();
      if (!active || pending) return;
      const value = input.value.trim();
      if (secret) input.value = '';
      if (value) return action(value);
    });
  }

  function notice(text, isError = false) {
    if (text) node('p', text).setAttribute('role', isError ? 'alert' : 'status');
  }

  function publishSession() {
    if (player === undefined) return;
    const session = confirmingRecovery ? null : player;
    const handle = session?.handle ?? null;
    if (reported === handle) return;
    reported = handle;
    onSession?.(session);
  }

  function clearPrivateView() {
    screen = 'account';
    profile = undefined;
    contacts = [];
    challenges = [];
  }

  function warn(event) {
    event.preventDefault();
    event.returnValue = true;
  }

  function protectCode(protect) {
    if (protect) page?.addEventListener('beforeunload', warn);
    else page?.removeEventListener('beforeunload', warn);
  }

  function errorText(err) {
    // Never render a raw error: recovery request data must stay out of notices.
    switch (err?.status) {
      case 401: return 'Sign in again to continue.';
      case 404: return 'That player or invitation could not be found.';
      case 409: return 'That action is no longer available. Refresh and try again.';
      case 429: return err.code === 'signup_limited'
        ? 'New account creation is temporarily limited. Existing players can still sign in.'
        : 'Too many invitations. Wait a minute and try again.';
      case 503: return 'Online play is temporarily unavailable. Try again later.';
      default: return 'The request failed. Try again.';
    }
  }

  function run(action, {recovering = false, issuing = false} = {}) {
    if (!active || pending) return pending;
    message = failure = '';
    const focusedControl = controls.includes(doc.activeElement) ? doc.activeElement : null;
    controls.forEach(el => { el.disabled = true; });
    if (issuing) protectCode(true);
    pending = Promise.resolve().then(action).catch(err => {
      if (err?.status === 401 && !recovering) {
        player = null;
        clearPrivateView();
      }
      failure = recovering && err?.status === 401 ? 'That recovery code is invalid or already used.' : errorText(err);
    }).finally(() => {
      pending = undefined;
      if (issuing && !recovery) protectCode(false);
      // Disabling the submitting control can move focus to the body.
      if (active) render(focusedControl && doc.activeElement === doc.body && root.contains(focusedControl));
      // Account changes also affect the profile outside the lobby.
      publishSession();
    });
    return pending;
  }

  function authenticate(code) {
    return run(async () => {
      const data = await request(`${identity}/${code ? 'recover' : 'create'}`, 'POST', code ? {recovery_code: code} : {});
      player = {handle: data.handle};
      recovery = data.recovery_code;
      confirmingRecovery = Boolean(code);
      clearPrivateView();
    }, {issuing: true, recovering: Boolean(code)});
  }

  async function refreshSession() {
    let data;
    try {
      data = await request(`${identity}/me`, 'GET');
    } catch (err) {
      if (err?.status !== 401) throw err;
      data = null;
    }
    if (player?.handle !== data?.handle) clearPrivateView();
    player = data ? {handle: data.handle} : null;
  }

  function renderRecovery() {
    node('h2', 'Save your recovery code');
    notice(failure, true);
    node('p', confirmingRecovery
      ? 'Save this new code somewhere private, then confirm. Until you confirm, your previous code still works.'
      : 'This code is shown only once. Keep it somewhere private. It is the only way to recover this account.');
    const code = node('code', recovery);
    code.style.overflowWrap = 'anywhere';
    const copyStatus = node('p');
    copyStatus.setAttribute('role', 'status');
    button('Copy recovery code', async () => {
      try {
        await page.navigator.clipboard.writeText(recovery);
        copyStatus.textContent = 'Copied.';
      } catch {
        copyStatus.textContent = 'Copy unavailable. Select the code above and copy it manually.';
      }
    });
    button('I saved my recovery code', () => {
      if (confirmingRecovery) return run(async () => {
        await request(`${identity}/recover/confirm`, 'POST', {recovery_code: recovery});
        confirmingRecovery = false;
        recovery = '';
        protectCode(false);
      }, {recovering: true});
      recovery = '';
      protectCode(false);
      render();
    });
    if (confirmingRecovery && failure) button('Start recovery again', () => run(async () => {
      await refreshSession();
      confirmingRecovery = false;
      recovery = '';
      protectCode(false);
    }));
  }

  function renderAccount() {
    node('h2', 'Player account');
    if (player === undefined) {
      if (failure) button('Retry account check', () => run(refreshSession));
      else notice('Checking your session…');
    } else if (player) {
      const card = node('section');
      card.className = 'h2h-player-card';
      node('p', displayName(player.handle), card).className = 'h2h-player-name';
      const actions = node('div', undefined, card);
      actions.className = 'h2h-profile-actions';
      button('View my public profile', () => showProfile(player.handle), actions);
      button('Sign out', () => run(async () => {
        await request(`${identity}/logout`, 'POST', {});
        player = null;
        clearPrivateView();
      }), actions);
      node('p', 'Keep your recovery code handy before signing out.', card).className = 'h2h-note';
    } else {
      button('Create account', () => authenticate());
      node('p', 'After you confirm your new recovery code, your old code and other sessions stop working.');
      form('Recovery code', 'Recover account', authenticate, true);
    }
  }

  function navigate(next) {
    screen = next;
    failure = message = '';
    render();
  }

  function renderStanding(title, standing, parent) {
    const card = node('div', undefined, parent);
    card.className = 'h2h-standing-card';
    node('h4', title, card);
    if (!standing) {
      node('p', 'Standings unavailable.', card).className = 'h2h-profile-detail';
      return;
    }
    const {rank, league, score, wins, losses} = standing;
    if (league) node('p', league, card).className = 'h2h-profile-detail';
    const stats = node('dl', undefined, card);
    stats.className = 'h2h-standing-stats';
    const metrics = [['Record (W–L)', `${wins}–${losses}`]];
    if (Number.isSafeInteger(score)) metrics.unshift(['Score', String(score)]);
    if (Number.isSafeInteger(rank) && rank > 0) metrics.unshift(['Rank', `#${rank}`]);
    for (const [label, value] of metrics) {
      const metric = node('div', undefined, stats);
      node('dt', label, metric);
      node('dd', value, metric);
    }
  }

  function renderProfile() {
    const {handle, achievements} = profile;
    const card = node('header');
    card.className = 'h2h-player-card h2h-public-profile-header';
    const name = node('div', undefined, card);
    node('p', 'Public profile', name).className = 'eyebrow';
    node('h2', displayName(handle), name).className = 'h2h-player-name';
    const actions = node('div', undefined, card);
    actions.className = 'h2h-profile-actions';
    const link = node('a', 'Public profile link', actions);
    link.className = 'button secondary';
    link.href = `/?player=${encodeURIComponent(handle)}`;
    if (player && player.handle !== handle) {
      button('Add contact', () => run(async () => {
        await request(`${social}/contacts/${encodeURIComponent(handle)}`, 'PUT');
        message = 'Contact added.';
      }), actions);
      button('Send unranked challenge', () => run(async () => {
        await request(`${social}/challenges`, 'POST', {handle});
        message = 'Invitation sent. It expires in 10 minutes.';
      }), actions);
    }

    const ranked = node('section');
    ranked.className = 'h2h-profile-section';
    node('h3', 'Online standings', ranked);
    const ladders = node('div', undefined, ranked);
    ladders.className = 'h2h-standing-grid';
    renderStanding('Pro Arena', profile.pro, ladders);
    renderStanding('Quick Play', profile.quickplay, ladders);

    const awards = node('section');
    awards.className = 'h2h-profile-section';
    node('h3', 'Achievements', awards);
    const badges = profile.badges ?? achievements?.map(id => ({name: id, source: 'server'}));
    if (badges?.length) {
      const list = node('ul', undefined, awards);
      list.className = 'h2h-profile-badges';
      list.setAttribute('role', 'list');
      for (const {name, source} of badges) {
        const badge = node('li', undefined, list);
        node('span', name, badge);
        if (source === 'legacy') node('span', 'Browser import', badge).className = 'h2h-profile-detail';
      }
    } else node('p', 'No achievements on this profile yet.', awards).className = 'h2h-profile-detail';
  }

  function refreshSocial() {
    return run(async () => {
      const [saved, invitations] = await Promise.all([
        request(`${social}/contacts`, 'GET'),
        request(`${social}/challenges`, 'GET'),
      ]);
      contacts = saved.contacts;
      challenges = invitations.challenges;
    });
  }

  function openSocial() {
    navigate('social');
    return refreshSocial();
  }

  async function transition(id, action) {
    const currentVisit = visit;
    let matchID;
    await run(async () => {
      const updated = await request(`${social}/challenges/${encodeURIComponent(id)}/${action}`, 'POST');
      challenges = challenges.map(challenge => challenge.id === id ? updated : challenge);
      if (action === 'accept' && updated.status === 'accepted') matchID = updated.matchId;
    });
    if (matchID && active && visit === currentVisit) onMatch?.(matchID);
  }

  function renderSocial() {
    const byName = new Map();
    const counterparts = challenges.map(({sender, recipient}) => recipient === player.handle ? sender : recipient);
    for (const handle of new Set([...contacts.map(contact => contact.handle), ...counterparts, player.handle])) {
      const name = displayName(handle);
      byName.set(name, (byName.get(name) ?? 0) + 1);
    }
    function socialName(handle) {
      const name = displayName(handle);
      if (byName.get(name) < 2) return name;
      const suffix = /^[a-z]+-[a-z]+-([0-9a-f]{8})$/.exec(handle)?.[1];
      return `${name} · ${suffix ?? handle}`;
    }
    node('h2', 'Contacts and invitations');
    button('Refresh contacts and invitations', refreshSocial);
    node('h3', 'Private contacts');
    if (contacts.length) {
      const list = node('ul');
      list.className = 'h2h-social-list';
      for (const {handle} of contacts) {
        const item = node('li', undefined, list);
        button(socialName(handle), () => showProfile(handle), item);
        button(`Remove ${socialName(handle)}`, () => run(async () => {
          await request(`${social}/contacts/${encodeURIComponent(handle)}`, 'DELETE');
          contacts = contacts.filter(contact => contact.handle !== handle);
          message = 'Contact removed.';
        }), item);
      }
    } else node('p', 'No contacts yet.');

    node('h3', 'Unranked invitations');
    if (!challenges.length) {
      node('p', 'No invitations yet.');
      return;
    }
    const list = node('ol');
    for (const {id, sender, recipient, status, expiresAt, matchId} of challenges) {
      const incoming = recipient === player.handle;
      const item = node('li', undefined, list);
      node('p', `${incoming ? `From ${socialName(sender)}` : `To ${socialName(recipient)}`} — ${status}`, item);
      if (status === 'pending') {
        if (expiresAt) {
          const label = node('p', 'Expires: ', item);
          const expiry = node('time', new Date(expiresAt).toLocaleString(), label);
          expiry.dateTime = expiresAt;
        }
        if (incoming) {
          button('Accept', () => transition(id, 'accept'), item);
          button('Decline', () => transition(id, 'decline'), item);
        } else if (sender === player.handle) button('Cancel', () => transition(id, 'cancel'), item);
      } else if (status === 'accepted' && matchId) {
        button('Open match', () => onMatch?.(matchId), item);
      }
    }
  }

  function render(restoreFocus = false) {
    const focused = restoreFocus || root.contains?.(doc.activeElement);
    root.replaceChildren();
    controls = [];
    if (recovery) {
      renderRecovery();
    } else {
      notice(failure, true);
      notice(message);
      if (screen === 'profile') renderProfile();
      else if (screen === 'social') renderSocial();
      else renderAccount();
      const nav = node('nav');
      nav.className = 'h2h-profile-actions';
      nav.setAttribute('aria-label', 'Player account navigation');
      if (screen !== 'account') button('Back to account', () => navigate('account'), nav);
      if (player && screen !== 'social') button('Contacts and invitations', openSocial, nav);
      if (screen === 'account') form('Profile link or handle', 'Find profile', value => {
        let handle = value;
        if (value.startsWith('/?')) {
          handle = new URLSearchParams(value.slice(2).split('#', 1)[0]).get('player');
        } else if (!/^[a-z0-9-]{1,64}$/.test(value)) {
          try {
            const link = new URL(value);
            handle = /^https?:$/.test(link.protocol) && link.pathname === '/' ? link.searchParams.get('player') : null;
          } catch { handle = null; }
        }
        if (!handle || !/^[a-z0-9-]{1,64}$/.test(handle)) {
          failure = 'Paste a profile link or its full handle.';
          return render();
        }
        return showProfile(handle);
      });
    }
    if (focused) {
      const heading = root.querySelector?.('h2');
      if (heading) {
        heading.tabIndex = -1;
        heading.focus({preventScroll: true});
      }
    }
  }

  async function start({forgetSession = false} = {}) {
    if (active) return pending;
    const currentVisit = visit;
    if (pending) await pending;
    if (active || visit !== currentVisit) return;
    if (forgetSession) reported = undefined;
    active = true;
    if (recovery) {
      render();
      publishSession();
      return;
    }
    player = undefined;
    clearPrivateView();
    failure = message = '';
    render();
    return run(refreshSession);
  }

  function stop() {
    // Keep an unacknowledged code in memory so returning to the panel can reveal it again.
    active = false;
    visit++;
    controls = [];
    root.replaceChildren();
  }

  async function showProfile(handle) {
    const currentVisit = visit;
    if (!active || pending) await start();
    if (!active || recovery || visit !== currentVisit || !handle || handle === '.' || handle === '..') return;
    return run(async () => {
      profile = await request(`${social}/profiles/${encodeURIComponent(handle)}`, 'GET');
      screen = 'profile';
    });
  }

  return {start, stop, showProfile, canOpenPlay: () => Boolean(player && !recovery)};
}

if (typeof module !== 'undefined') module.exports = {initH2HIdentity};
