# 17-0 milestone tracker

**Resume here:** M20 and M21 verified on the existing Railway pre-launch test target. M26 private queue checkpoint; verify exact-SHA CI and whether the deployed app actually queues or falls back. See the [queue runbook](season-queue.md) and [Railway guide](railway.md). Launch remains open.

## Working agreement

One minor milestone per commit on `main`; push each independently to `origin/main` and verify the remote tip before starting the next milestone. Include this checklist update and any decision or verification notes in the same commit. Use a `Milestone: Mxx` commit trailer to correlate Git history with the checklist. Do not force-push or bypass branch protections; report blockers. On resuming, check `git status --short --branch`, `git log -5 --oneline`, and any unpushed milestone before changing files.

## Milestones and acceptance checks

- [x] **M01 – Research and plan.** Review the reference draft loop, sample historical source data, document design risks, and checkpoint the work in Git.
- [x] **M02 – Draft and storage decisions.** Record approval of rerolls, eligibility and duplicates, persistence boundaries, and launch feature scope.
- [x] **M03 – Go service skeleton.** Race tests, vet, independent review, and binary smoke test passed: custom `PORT`, `GET /healthz` 200, SIGTERM exit 0.
- [x] **M04 – CI checks.** Go format, vet, race tests, and build run in GitHub Actions without historical data downloads. Check the workflow result for this commit on GitHub.
- [x] **M05 – Source contract and fixtures.** Pinned nflverse sources, attributed 2000/2025 fixtures, and exercised schema-drift tests.
- [x] **M06 – Schedule and franchise normalization.** Normalized historical aliases and names; checked the completed schedule, including 271 games in 2022.
- [x] **M07 – Offensive data normalization.** Normalized QB, RB, WR and TE game lines and tested split-team stints.
- [x] **M08 – Kicker normalization.** Validated made, missed and blocked kicks, distance coverage, and incomplete-input behavior.
- [x] **M09 – D/ST normalization.** Cross-checked defensive and special-teams attribution; missing weekly/PBP evidence stays unknown.
- [x] **M10 – Availability inputs.** Joined all 17 injury report seasons (2009–2025); kept stat rows, reports, and conflicting evidence separate without inferring participation.
- [x] **M11 – Scoring contract.** Locked half-PPR, kicker and D/ST points, plus 70% average, 20% floor and 10% ceiling. Injury reports are separate from ranking.
- [x] **M12 – Weekly scoring and summaries.** Tested offense, kicker and D/ST scoring, distance and points-against boundaries, missing evidence, and interpolated seasonal summaries.
- [x] **M13 – Candidate rankings.** Verified 70/20/10 same-season position normalization, exact tie-breaking from weekly scores, and ranked team-role fallbacks.
- [x] **M14 – Catalog builder and historical audit.** Reproduced the catalog for all 830 franchise-seasons from 2000–2025, flagged source gaps separately, and included derived injury-report evidence.
- [x] **M15 – Catalog loading and recovery.** Validated checksum/schema and immutable lookups; exercised idempotent volume seeding, failure readiness, and rollback locally.
- [x] **M16 – Draft core.** Implemented independent schedule-franchise and round-player draws; verified seven-slot auto-selection, cross-season duplicate rejection, and WR fallback.
- [x] **M17 – Rerolls.** Enforced one use per control per draft, unchanged state when no alternative exists, and both Franchise rerolls locking on the first pick.
- [x] **M18 – Stateless game interface.** Verified full drafts against the historical catalog in both modes: Standard receives eligible previews; Pro reveals only locked picks and their stats. Signed continuation state requires no server-side user storage.
- [x] **M19 – Draft UI.** Same-origin mobile-first Bulma Draft Room with Standard/Pro, grouped rerolls, and upfront Franchise warning. Verified seven-pick flows, keyboard focus, and responsive layout locally. Post-push smoke target: [existing Railway endpoint](https://17-0-production-3fa30efe.up.railway.app/).
- [x] **M20 – Results.** 17 chronological games from the approved simulation, with opponent, fictional venue, running record, and modeled injuries. The recap names drafted players and availability spans and distinguishes individual same-draw flips from other absences. Existing record and grades are unchanged.
- [x] **M21 – X sharing.** Standard and Pro have distinct modals and public PNG scorecards. Copy the public result link or use the X composer; no automatic post, guaranteed preview, or stored draft data.
- [ ] **M22 – Release QA and performance.** GitHub Actions checks draft JavaScript syntax and runs the Node renderer regressions alongside the Go suite. Full release QA and performance sign-off remain open.
- [x] **M23 – Railway packaging.** Built Linux AMD64 and ARM64 images with a pinned catalog seed; verified empty-volume startup, unchanged restart, failure readiness, and corrupt-snapshot recovery in local Docker. Hosted staging remains M24.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.
- [x] **M26 – Prioritized season ingress.** Private Redis orders opaque work IDs, while a single local worker generates seasons and stories. Exact rank/total snapshots, bounded FIFO aging, signed retries, and synchronous fallback are tested separately from hosted activation.
- [x] **M27 – Full results styling.** Keep the projected record compact until **See results** opens a wider season report. Standard uses green, white, and gold; Pro retains a distinct dark, warm palette. A responsive recap, roster, and chronological game cards preserve the existing record, injury notes, and share controls.
- [x] **M30 – Franchise leadership refresh.** All 768 franchise-seasons have verified leadership profiles. Named personnel spans cover 12,393 of 12,446 played sides; the other 53 have sourced transition or shared-duty notes. Show game-ratings context once without per-score estimate labels.
- [x] **M32 – Division difficulty chip.** Show the franchise division and color-coded rival strength, using the same six historical matchups that already affect season odds. Pro reveals the difficulty after the final pick.
- [x] **M33 – Season odds recalibration.** Verify healthy elite weak-division reference targets, improve access to 15–2, and preserve injury counterfactuals and matchup effects. See [season odds](season-odds.md).

## Confirmed decisions

- **Draft:** Independent Franchise and Player Draw pairs, with a team and year reroll for each. Standard allows any eligible candidate; Pro hides the pool and auto-selects the highest-ranked eligible player. Both prohibit duplicate NFL players across seasons and use the same WR pool. See [Franchise, schedule, and modes](franchise-and-modes.md).
- **Persistence:** Keep the compact derived team/year catalog on the Railway volume. Do not persist raw season files, full rosters, or user draft data in the app.
- **Results and sharing:** The public link carries only mode and wins; losses and the existing grade are derived. No roster or recap is shared.
- **Injury history:** Use it to calibrate fictional in-season injuries and availability, not to check active injury status or change player ranking. See the [season simulation brief](season-simulation.md).
- **Design:** Use [Bulma](https://bulma.io/documentation/start/responsiveness/) for a mobile-first layout. Verify draft and results on phone, tablet, and desktop.

## Remaining decision gates



- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
- [x] **M35 – Verified scorecards.** Reuse one signed URL per record and mode, retire unsigned cards, and verify the styled homepage button on mobile and desktop.
- [x] **M36 – Dated verified scorecards.** Sign the server generation time, display it in UTC, and preserve existing signed links without inventing a date.
- [x] **M37 – Perfect season celebration.** Confetti on the first 17–0 reveal, a static perfect-season label with reduced motion, and clearer draft, pick, and record motion on mobile.
- [x] **M43 – Trophy Room.** Catalog of 12 shareable awards and four earnable themes. Verify seven-day browser expiry, signed public achievement links, accessible mobile unlocks, and reachability of the 0–17 and roster theme awards. See [Trophy Room](trophy-room.md).
- [x] **M44 – Standard player choice.** Draft any previewed eligible candidate, retain the top-choice shortcut, and reject wrong-slot or duplicate candidates without disclosing the Pro pool.
- [x] **M45 – Game changers.** Use 95+ for the dark-green tier and All-Pro Assembly. Give active elite players extra impact and compound penalties for weak QB, D/ST, and kicker slots. Verify the change on matched historical drafts without altering the schedule or injury frequency. See [season odds](season-odds.md).
- [x] **M46 – Roster weighting.** Scale roster effects by 1.20 and organization effects around the midpoint by 0.80. Verify each effect on matchup odds and replay the same historical draft cohort. See [season odds](season-odds.md).
- [x] **M47 – Trophy Room saves and backups.** Persist season unlocks before results are dismissed, warn when browser persistence is unavailable, and restore unexpired achievements from a local file without resetting expiry.
