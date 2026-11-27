# 17-0 milestone tracker

**Resume here:** M01–M16 complete. Next: M17, independent rerolls, after confirming budgets and franchise lock timing in [franchise and modes](franchise-and-modes.md). The release seed is not yet packaged for Railway; see the [Railway guide](railway.md).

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
- [ ] **M17 – Rerolls.** Test separate franchise team/year and player team/year controls, independent budgets, axis preservation, and no-op cases.
- [ ] **M18 – Stateless game interface.** Complete a draft in both modes without server-side user data. Test that Pro never receives unpicked candidate previews and Standard does.
- [ ] **M19 – Draft UI.** Build a mobile-first Bulma UI with mode selection and grouped Franchise and Player Draw controls; test visible information in both modes.
- [ ] **M20 – Results.** Generate 17 played games with home-and-away games against each historical division rival and difficulty based on opponents. Show rating, record, and an injury-aware recap consistent with the simulated game log.
- [ ] **M21 – X sharing.** Include record and rating in the prefilled composer and copy fallback without automatic posting or persisted results.
- [ ] **M22 – Release QA and performance.** Test keyboard/mobile/full draft flows and measure startup, response latency and catalog memory against recorded budgets.
- [ ] **M23 – Railway packaging.** Build and smoke-test the deployment image/config with a mounted catalog and readiness checks.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.

## Confirmed decisions

- **Draft:** Independent Franchise and Player Draw pairs, with a team and year reroll for each. Standard previews candidates; Pro hides the pool before selection. Both auto-select the highest-ranked eligible player, prohibit duplicate NFL players across seasons, and use the same WR pool. See [Franchise, schedule, and modes](franchise-and-modes.md).
- **Persistence:** Keep the compact derived team/year catalog on the Railway volume. Do not persist raw season files, full rosters, or user draft data in the app.
- **Results and sharing:** Launch with a roster rating and a projected 17-game record; include both when sharing on X.
- **Injury history:** Use it to calibrate fictional in-season injuries and availability, not to check active injury status or change player ranking. See the [season simulation brief](season-simulation.md).
- **Design:** Use [Bulma](https://bulma.io/documentation/start/responsiveness/) for a mobile-first layout. Verify draft and results on phone, tablet, and desktop.

## Remaining decision gates


- **M16–M20:** Both independent draws start in 2002 and use the same cataloged franchise-seasons. Confirm reroll timing, ownership treatment, and Pro reveal timing before the respective implementation. Approve the opponent-strength and injury calibration for results.
- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
