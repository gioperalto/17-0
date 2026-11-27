# 17-0 milestone tracker

**Resume here:** M01–M14 complete. Next: M15, catalog loading, startup seeding, and recovery. See the [catalog audit](catalog.md), [Railway guide](railway.md), and [season simulation brief](season-simulation.md). The Railway endpoint serves the Go skeleton; the user reports the volume is attached.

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
- [ ] **M15 – Catalog loading and recovery.** Validate version/checksum, index in memory, fail readiness safely, and rehearse rollback.
- [ ] **M16 – Draft core.** Test valid franchise-season sampling, auto-selection, duplicate rejection and WR fallback across seven slots.
- [ ] **M17 – Rerolls.** Test both single-use budgets, axis preservation, exclusion of the current value, and no-op cases.
- [ ] **M18 – Stateless game interface.** Complete a draft without server-side user data; validate client inputs and reload behavior.
- [ ] **M19 – Draft UI.** After flow approval, build a mobile-first Bulma UI with controls and cards showing team, year, stats and positional rank.
- [ ] **M20 – Results.** Show the roster rating, projected 17-game record, and a recap based on simulated events. Test that calibrated injuries can change game outcomes and that the recap matches the game log.
- [ ] **M21 – X sharing.** Include record and rating in the prefilled composer and copy fallback without automatic posting or persisted results.
- [ ] **M22 – Release QA and performance.** Test keyboard/mobile/full draft flows and measure startup, response latency and catalog memory against recorded budgets.
- [ ] **M23 – Railway packaging.** Build and smoke-test the deployment image/config with a mounted catalog and readiness checks.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.

## Confirmed decisions

- **Draft:** One team reroll and one year reroll for the entire draft; each preserves the other axis. No duplicate NFL players across seasons. Either WR slot takes the best remaining eligible receiver.
- **Persistence:** Keep the compact derived team/year catalog on the Railway volume. Do not persist raw season files, full rosters, or user draft data in the app.
- **Results and sharing:** Launch with a roster rating and a projected 17-game record; include both when sharing on X.
- **Injury history:** Use it to calibrate fictional in-season injuries and availability, not to check active injury status or change player ranking. See the [season simulation brief](season-simulation.md).
- **Design:** Use [Bulma](https://bulma.io/documentation/start/responsiveness/) for a mobile-first layout. Verify draft and results on phone, tablet, and desktop.

## Remaining decision gates


- **M19–M20:** Approve draft presentation and the projection's injury and outcome calibration. Rating, record, and a simulation-derived recap are already in scope.
- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
