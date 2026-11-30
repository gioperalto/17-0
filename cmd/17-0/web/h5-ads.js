(() => {
  'use strict';

  const initDeadline = 8_000;
  const offerDeadline = 20_000;
  const playbackDeadline = 120_000;
  const unavailable = reason => ({ rewarded: false, reason });
  const nonce = document.currentScript?.nonce;
  let active = false;

  async function initialize() {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), initDeadline);
    let config;
    try {
      const response = await fetch('/api/config', { signal: controller.signal });
      if (response.ok) config = await response.json();
    } catch {
      return 'disabled';
    } finally {
      clearTimeout(timer);
    }
    if (config?.h5AdsEnabled !== true || typeof config.adsenseClientId !== 'string' ||
        !/^ca-pub-[0-9]{16}$/.test(config.adsenseClientId)) return 'disabled';

    return new Promise(resolve => {
      const script = document.createElement('script');
      let settled = false;
      const finish = reason => {
        if (settled) return;
        settled = true;
        clearTimeout(timeout);
        script.onerror = null;
        if (reason) script.remove();
        resolve(reason);
      };
      const timeout = setTimeout(() => finish('sdk-unavailable'), initDeadline);
      try {
        window.adsbygoogle ??= [];
        const enqueue = options => window.adsbygoogle.push(options);
        window.adConfig = enqueue;
        window.adBreak = enqueue;
        script.async = true;
        script.crossOrigin = 'anonymous';
        if (nonce) script.nonce = nonce;
        script.src = `https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js?client=${config.adsenseClientId}`;
        script.dataset.adClient = config.adsenseClientId;
        if (config.h5AdsTestMode === true) script.dataset.adbreakTest = 'on';
        script.onerror = () => finish('sdk-unavailable');
        // SDK load alone is insufficient: wait for the placement API and preloading.
        window.adConfig({ preloadAdBreaks: 'on', sound: 'on', onReady: () => finish(null) });
        document.head.append(script);
      } catch {
        finish('sdk-unavailable');
      }
    });
  }

  const init = initialize().catch(() => 'sdk-unavailable');

  // For a completed/idle solo screen only. pause/resume belong to the caller;
  // this module does not control timers, draft state, accounts or live matches.
  async function requestReward({ name = 'solo-optional-reward', offer, pause, resume, signal } = {}) {
    const unavailableReason = await init;
    if (unavailableReason) return unavailable(unavailableReason);
    if (signal?.aborted) return unavailable('cancelled');
    if (active) return unavailable('busy');
    if (typeof offer !== 'function') return unavailable('no-offer');
    active = true;

    return new Promise(resolve => {
      let done = false, accepted = false, paused = false, viewed = false, dismissed = false;
      let offered = false, started = false, timer;
      const restore = () => {
        if (!paused) return;
        paused = false;
        try { resume?.(); } catch { /* A caller hook must not strand the placement. */ }
      };
      const finish = reason => {
        if (done) return;
        done = true;
        clearTimeout(timer);
        signal?.removeEventListener('abort', cancel);
        restore();
        active = false;
        resolve(reason ? unavailable(reason) : { rewarded: true, reason: 'viewed' });
      };
      const cancel = () => {
        // The SDK owns playback once invoked. Don't release the pause or let
        // another placement in until it completes (or its watchdog expires).
        if (!accepted) finish('cancelled');
      };
      const watchdog = duration => {
        clearTimeout(timer);
        timer = setTimeout(() => finish('timeout'), duration);
      };
      signal?.addEventListener('abort', cancel, { once: true });
      watchdog(offerDeadline);
      try {
        window.adBreak({
          type: 'reward',
          name,
          beforeReward(showAd) {
            if (done || offered) return;
            if (typeof showAd !== 'function') return finish('sdk-unavailable');
            offered = true;
            try {
              offer(() => {
                if (done || accepted || signal?.aborted) return;
                accepted = true;
                watchdog(playbackDeadline);
                try { showAd(); } catch { finish('sdk-unavailable'); }
              });
            } catch {
              finish('sdk-unavailable');
            }
          },
          beforeAd() {
            if (done || !accepted || started) return;
            started = paused = true;
            try { pause?.(); } catch { /* Keep the SDK cleanup callbacks running. */ }
          },
          afterAd() { if (!done) restore(); },
          adDismissed() { if (!done) dismissed = true; },
          adViewed() { if (!done && accepted && !dismissed) viewed = true; },
          adBreakDone(info) {
            if (signal?.aborted) finish('cancelled');
            else if (dismissed || info?.breakStatus === 'dismissed') finish('dismissed');
            else if (viewed && info?.breakStatus === 'viewed') finish(null);
            else if (info?.breakStatus === 'timeout') finish('timeout');
            else if (['error', 'invalid', 'notReady'].includes(info?.breakStatus)) finish('sdk-unavailable');
            else finish('no-fill');
          },
        });
      } catch {
        finish('sdk-unavailable');
      }
    });
  }

  // Call from an explicit reward action on an idle or completed solo screen.
  // Availability can be asynchronous; require an opt-in after an offer arrives.
  async function showRewardedAd(placementName, { pause, resume } = {}) {
    const controller = new AbortController();
    const result = await requestReward({
      name: placementName, pause, resume, signal: controller.signal,
      offer(play) {
        if (window.confirm('Watch an ad to claim this reward?')) play();
        else controller.abort();
      },
    });
    return result.rewarded ? { rewarded: true } : result;
  }

  // The button must describe the opt-in and the promised reward. Do not bind
  // it unless the screen is eligible, and dispose it before changing screens.
  function bindRewardButton(button, placementName, onRewardCallback) {
    const {name, onReward, pause, resume} = typeof placementName === 'string'
      ? {name: placementName, onReward: onRewardCallback} : placementName ?? {};
    const controller = new AbortController();
    let show;
    const hide = () => {
      button.hidden = true;
      button.classList?.add("is-hidden");
      button.removeEventListener('click', accept);
      show = null;
    };
    function accept() {
      const play = show;
      hide();
      play?.();
    }
    hide();
    if (typeof onReward === 'function') {
      void requestReward({
        signal: controller.signal, name, pause, resume,
        offer(play) {
          show = play;
          button.addEventListener('click', accept);
          button.hidden = false;
          button.classList?.remove("is-hidden");
        },
      }).then(result => {
        if (controller.signal.aborted) return;
        hide();
        if (result.rewarded) return onReward();
      }).catch(() => { if (!controller.signal.aborted) hide(); });
    }
    return () => {
      if (controller.signal.aborted) return;
      controller.abort();
      hide();
    };
  }

  window.H5Ads = Object.freeze({ showRewardedAd, requestReward, bindRewardButton });
})();
