# AdSense layout and H5 Ads readiness (M67)

The solo page reserves a fixed bottom slot of at least 90 px, plus any bottom safe-area inset. It is empty and noninteractive. The native results dialog (including the expanded recap) scrolls internally and stays above the slot at no more than 75% of the viewport height. The visual treatments for Standard and Pro are unchanged. This milestone does not create a display ad unit, enable Auto ads, offer a rewarded ad in gameplay, or add a reward to any server state.

## Configuration

| Environment variable | Meaning |
| --- | --- |
| `H5_ADS_ENABLED` | Unset or `false` by default. Only the literal `true` enables the SDK, and only with a valid client ID. |
| `ADSENSE_CLIENT_ID` | Public AdSense property code in the form `ca-pub-` followed by exactly 16 digits. Not a credential. An absent or invalid value leaves ads disabled. |
| `H5_ADS_TEST_MODE` | Set to `true` only for local development to add Google's `data-adbreak-test="on"` attribute. Test mode is limited to loopback hosts and disables the SDK entirely on Railway. Unset or `false` supplies no test attribute. |

`GET /api/config` reports the effective configuration with `Cache-Control: no-store`. With ads disabled it returns `{"h5AdsEnabled":false}`, does not disclose the publisher ID, and the page makes no Google SDK request. When enabled, only the solo document gets the nonce-based SDK policy. Its third-party script can execute in the solo page's origin; the non-script policy permits HTTPS ad resources, and `eval` is not allowed. The lobby and share pages do not load the SDK or get its policy. Rollback is to remove `H5_ADS_ENABLED` (or set it to `false`) and restart; no state migration is involved.

## Local and approval checks

- Run `go test ./...` and `node --test cmd/17-0/*_test.cjs`. Node uses a deterministic SDK fixture; it does not contact Google. The fixtures check disabled, unavailable, no-fill, dismissed, timeout, and completed-view paths.
- For an operator test with Google's mock creative, run the local app with `H5_ADS_ENABLED=true H5_ADS_TEST_MODE=true ADSENSE_CLIENT_ID=<your-public-client-id>` and open it on `localhost`. Check the script's data attributes and CSP in DevTools. Use a disposable page or a local-only button bound to `H5Ads.bindRewardButton`; there is no shipped reward button. Test both availability and no-fill (Google cycles between the two), and verify keyboard opt-in, dismissal, and blocked-SDK fallback. Do not click live ads.
- Leave the SDK off on public deployments until the site and H5 Games access are approved, consent/privacy requirements have been configured, and the enabled CSP has been validated with the approved client in the target browser/region. Configure any required `ads.txt` seller entry from the approved account separately; do not publish a placeholder. Leave Auto ads and unapproved formats off in the dashboard. Public activation uses `H5_ADS_ENABLED=true` with the approved ID and **without** `H5_ADS_TEST_MODE`. No approval or live fill is proved by the tests.

## Future solo reward placement

Bind an initially hidden button labeled with the exact offered reward. Do this only on an eligible completed or idle **solo** screen. `H5Ads.bindRewardButton(button, placementName, onRewardCallback)` waits for an SDK offer, shows the button, and invokes Google's show callback only from the button's click. Call the returned disposal function when leaving the screen. `onReward` runs once after a completed view, never from a placement status alone. The resulting reward must not affect ranked play or server-owned state that cannot independently verify it.

`H5Ads.showRewardedAd(placementName)` is the Promise API for an explicit user action. It asks for confirmation if a rewarded ad is available. To connect local game audio/timers, pass `{pause, resume}` as an optional second argument, or use `bindRewardButton(button, {name, onReward, pause, resume})`.

`H5Ads.requestReward({name, offer, pause, resume, signal})` is the lower-level API. `offer` receives the single-use show function and must call it only on an explicit opt-in. `pause` and `resume` are optional local screen/audio hooks; they must not control any server-owned clock. One placement may be active at a time. Unavailable paths resolve with `rewarded: false` and a reason; the disabled result is exactly `{rewarded:false, reason:'disabled'}`. The helper never gates starting, drafting, sharing, or finishing a game.

References: [Ad Placement API](https://developers.google.com/ad-placement/apis), [onReady](https://developers.google.com/ad-placement/docs/manual-sequence), [testing mode](https://developers.google.com/ad-placement/docs/test), [AdSense CSP](https://support.google.com/adsense/answer/16283098?hl=en).
