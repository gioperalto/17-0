# 17-0 milestone tracker

**Resume here:** M01 complete. M02 is waiting on user approval of draft rules, storage interpretation, and scoring direction. See [research](research.md). No application code or Railway resources exist yet.

## Working agreement

One minor milestone per commit on `main`; push each independently to `origin/main` and verify the remote tip before starting the next milestone. Include this checklist update and any decision or verification notes in the same commit. Use a `Milestone: Mxx` commit trailer to correlate Git history with the checklist. Do not force-push or bypass branch protections; report blockers. On resuming, check `git status --short --branch`, `git log -5 --oneline`, and any unpushed milestone before changing files.

## Milestones and acceptance checks

- [x] **M01 – Research and plan.** Review the reference draft loop, sample historical source data, document design risks, and checkpoint the work in Git.
- [ ] **M02 – Draft and storage decisions.** Record approval of rerolls, eligibility and duplicates, persistence boundaries, and launch feature scope.
- [ ] **M03 – Go service skeleton.** Local start/shutdown and HTTP smoke test pass; service reads `PORT`.
- [ ] **M04 – CI checks.** Go format, vet, race tests, and build run on `main` without real upstream downloads.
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
- [ ] **M19 – Draft UI.** After approving the flow, exercise controls and responsive cards showing team, year, stats and positional rank.
- [ ] **M20 – Results.** After approving the outcome, calibrate and test the completed-roster screen, and document what any projected record means.
- [ ] **M21 – X sharing.** Exercise the prefilled composer link and copy fallback without automatic posting or persisted results.
- [ ] **M22 – Release QA and performance.** Test keyboard/mobile/full draft flows and measure startup, response latency and catalog memory against recorded budgets.
- [ ] **M23 – Railway packaging.** Build and smoke-test the deployment image/config with a mounted catalog and readiness checks.
- [ ] **M24 – Railway staging.** After Railway target/cost approval, validate volume retention through redeploy, rollback, and share behavior.
- [ ] **M25 – Production launch.** After launch approval, deploy, verify the public URL and seven-pick flow, and publish catalog refresh/recovery instructions.

## Decision gates

- **M02:** Confirm one team and one year reroll per draft, other axis fixed; best eligible WR regardless of whether WR1 or WR2 is clicked first; no duplicate NFL players. Confirm what the Railway volume may retain.
- **M11:** Approve scoring weights and the treatment of limited historical availability evidence after the data audit.
- **M19–M20:** Approve draft presentation and results treatment before locking the interface or projected-record model.
- **M24–M25:** Confirm Railway workspace, plan/spend, environment, domain, and launch timing before provisioning or public release.
