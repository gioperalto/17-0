# 17-0 milestone tracker

**Resume here:** M01–M04 checkpointed. Next: M05, validate source schemas and prepare fixtures. See the decisions below and the [research brief](research.md). No Railway resources exist yet.

## Working agreement

One minor milestone per commit on `main`; push each independently to `origin/main` and verify the remote tip before starting the next milestone. Include this checklist update and any decision or verification notes in the same commit. Use a `Milestone: Mxx` commit trailer to correlate Git history with the checklist. Do not force-push or bypass branch protections; report blockers. On resuming, check `git status --short --branch`, `git log -5 --oneline`, and any unpushed milestone before changing files.

## Milestones and acceptance checks

- [x] **M01 – Research and plan.** Review the reference draft loop, sample historical source data, document design risks, and checkpoint the work in Git.
- [x] **M02 – Draft and storage decisions.** Record approval of rerolls, eligibility and duplicates, persistence boundaries, and launch feature scope.
- [x] **M03 – Go service skeleton.** Race tests, vet, independent review, and binary smoke test passed: custom `PORT`, `GET /healthz` 200, SIGTERM exit 0.
- [x] **M04 – CI checks.** Go format, vet, race tests, and build run in GitHub Actions without historical data downloads. Check the workflow result for this commit on GitHub.
- [ ] **M05 – Source contract and fixtures.** Pin inputs and attribution; test schema drift and representative early/recent fixtures.
- [ ] **M06 – Schedule and franchise normalization.** Test expansions, moves, aliases, and historical names; only completed regular-season games count.
- [ ] **M07 – Offensive data normalization.** Turn QB, RB, WR and TE rows into team-stint game lines; prove split-team isolation.
- [ ] **M08 – Kicker normalization.** Validate makes, misses and distance inputs; handle incomplete fields explicitly.
- [ ] **M09 – D/ST normalization.** Verify defense and special-teams attribution, including returns and points allowed, against representative box scores.
- [ ] **M10 – Availability inputs.** Distinguish participation and missing data; audit older seasons and report coverage before labeling any risk.
- [ ] **M11 – Scoring contract.** After user approval, freeze rules for points, averages, floor/ceiling, samples, availability and positional ranking.
- [ ] **M12 – Weekly scoring and summaries.** Test offense, K and D/ST scoring, percentiles, and sample counts.
- [ ] **M13 – Candidate rankings.** Test era normalization, rankings, deterministic ties, and multiple ranked options for fallback.
- [ ] **M14 – Catalog builder and historical audit.** Audit coverage from 2000 through the latest completed season and flag gaps in selectable roles.
- [ ] **M15 – Catalog loading and recovery.** Validate version/checksum, index in memory, fail readiness safely, and rehearse rollback.
- [ ] **M16 – Draft core.** Test valid franchise-season sampling, auto-selection, duplicate rejection and WR fallback across seven slots.
- [ ] **M17 – Rerolls.** Test both single-use budgets, axis preservation, exclusion of the current value, and no-op cases.
- [ ] **M18 – Stateless game interface.** Complete a draft without server-side user data; validate client inputs and reload behavior.
- [ ] **M19 – Draft UI.** After flow approval, build a mobile-first Bulma UI with controls and cards showing team, year, stats and positional rank.
- [ ] **M20 – Results.** Show both roster rating and projected 17-game record; calibrate and test the projection and explain the rules.
- [ ] **M21 – X sharing.** Include record and rating in the prefilled composer and copy fallback without automatic posting or persisted results.
- [ ] **M22 – Release QA and performance.** Test keyboard/mobile/full draft flows and measure startup, response latency and catalog memory against recorded budgets.
- [ ] **M23 – Railway packaging.** Build and smoke-test the deployment image/config with a mounted catalog and readiness checks.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.

## Confirmed decisions

- **Draft:** One team reroll and one year reroll for the entire draft; each preserves the other axis. No duplicate NFL players across seasons. Either WR slot takes the best remaining eligible receiver.
- **Persistence:** Keep the compact derived team/year catalog on the Railway volume. Do not persist raw season files, full rosters, or user draft data in the app.
- **Results and sharing:** Launch with a roster rating and a projected 17-game record; include both when sharing on X.
- **Design:** Use [Bulma](https://bulma.io/documentation/start/responsiveness/) for a mobile-first layout. Verify draft and results on phone, tablet, and desktop.

## Remaining decision gates

- **M11:** Approve scoring weights and the treatment of limited historical availability evidence after the data audit.
- **M19–M20:** Approve draft presentation and projection model; both rating and record are already in scope.
- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
