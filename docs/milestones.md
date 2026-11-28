# 17-0 milestone tracker

**Resume here:** M01–M19 and M23 complete locally and on `main`. Next: smoke-test the M19 deploy at the existing Railway URL, then proceed to M20 after calibration approval. Railway readiness and Pro start were verified on the M23 deployment. See the [draft API](game-api.md), [franchise and modes](franchise-and-modes.md), and [Railway guide](railway.md).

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
- [ ] **M20 – Results.** Generate 17 played games with home-and-away games against each historical division rival and difficulty based on opponents. Show rating, record, and an injury-aware recap consistent with the simulated game log.
- [ ] **M21 – X sharing.** Include record and rating in the prefilled composer and copy fallback without automatic posting or persisted results.
- [ ] **M22 – Release QA and performance.** GitHub Actions checks draft JavaScript syntax and runs the Node renderer regressions alongside the Go suite. Full release QA and performance sign-off remain open.
- [x] **M23 – Railway packaging.** Built Linux AMD64 and ARM64 images with a pinned catalog seed; verified empty-volume startup, unchanged restart, failure readiness, and corrupt-snapshot recovery in local Docker. Hosted staging remains M24.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.

## Confirmed decisions

- **Draft:** Independent Franchise and Player Draw pairs, with a team and year reroll for each. Standard previews candidates; Pro hides the pool before selection. Both auto-select the highest-ranked eligible player, prohibit duplicate NFL players across seasons, and use the same WR pool. See [Franchise, schedule, and modes](franchise-and-modes.md).
- **Persistence:** Keep the compact derived team/year catalog on the Railway volume. Do not persist raw season files, full rosters, or user draft data in the app.
- **Results and sharing:** Launch with a roster rating and a projected 17-game record; include both when sharing on X.
- **Injury history:** Use it to calibrate fictional in-season injuries and availability, not to check active injury status or change player ranking. See the [season simulation brief](season-simulation.md).
- **Design:** Use [Bulma](https://bulma.io/documentation/start/responsiveness/) for a mobile-first layout. Verify draft and results on phone, tablet, and desktop.

## Remaining decision gates


- **M19–M20:** Confirm ownership treatment before implementing it. Approve the opponent-strength and injury calibration for results.
- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
