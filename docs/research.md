# 17-0: Research and MVP recommendation

## Game loop

The original 82-0 randomizes a franchise and decade, lets the player fill one slot each round, and ends with a simulated record.[16] A separate browser adaptation documents a useful rule: one team reroll and one era reroll per draft, each keeping the other variable fixed.[2] We could not verify that exact reroll rule in the original browser game; use it as a design reference, not a claim about the original.

Proposed for 17-0: seven rounds, each drawing one valid NFL franchise-season. Click an unfilled QB, RB, WR1, WR2, TE, D/ST, or K card to lock in the highest-ranked eligible candidate from that draw. WR1 and WR2 draw from the same WR ranking; if the top receiver is already drafted, take the next eligible receiver. Propose no duplicate NFL player IDs even across teams or years. Spend at most one team reroll and one year reroll per run, before locking a pick; each excludes the current value and preserves the other axis. Only sample draws that allow at least one legal pick for the remaining slots. Map relocations to a stable franchise key, but display the historical team identity, and never offer a franchise in a year it did not play. Repeated draws across rounds are allowed in the proposal where a legal pick remains.

## Historical data and feasibility

- Use nflverse weekly player and team CSV releases as primary inputs, plus schedules for actual team-games and opponent scores.[3][4][6]
- Use play-by-play only for gaps that matter to the chosen scoring rules. nflverse documents play-by-play back to 1999.[7]
- Sampled the public release CSVs for 2000 and 2025: weekly regular-season player data had 15,899 and 18,540 rows, respectively, including all five individual positions. Team data had 492 rows across 31 teams in 2000 and 544 across 32 teams in 2025. Spot checks found fields for made field goals and extra points, sacks, defensive interceptions, opponent fumble recoveries, defensive TDs and safeties in both endpoint years.[13][14] The team CSVs did not have fields literally named `punt_return_tds` or `kickoff_return_tds`; verify the available return fields or use play-by-play before locking D/ST scoring. Two seasons are a sample, not proof of uninterrupted coverage or stat correctness.
- Injury reports start in 2009; 2000–2008 cannot be scored consistently from that source alone.[5][15] Recommend one historical availability measure across the entire timeline, with report-backed injury context shown separately where coverage supports it. An absent weekly stat row is not proof of an injury, or even necessarily a missed game. Audit roster/participation joins and minimum samples; use `unknown` where evidence is insufficient. Never label an observed missed-game rate as a medical prediction.
- The release repo declares CC BY 4.0.[9] Check the specific input files and any upstream restrictions before distribution; credit the datasets and transformations. Start with historical names and original graphics rather than importing logos or headshots.

## Scoring proposal (not locked)

Start with half-PPR for offensive positions and explicit, published rules for K and D/ST. Calculate regular-season average fantasy points and floor/ceiling (proposed 25th/75th percentiles), show games counted and per-game position stats, and keep played-game production separate from availability. Segment a traded player's season by team so a card displays production for the team drawn, not stats earned elsewhere. Set minimum samples, shrink small stint estimates toward their positional-season baseline, and handle ties deterministically. For positional comparisons across eras, turn the component stats into position/year percentiles first; combine average, floor, ceiling, and documented availability with weights to be approved, then provide a cross-era rank within the position. Do not rank QB against K using raw points. Compare rankings for representative peak seasons before accepting the formula.

For the end screen, recommend a transparent **projected** 17-game record and roster rating from position-adjusted scores; not a literal replay of NFL matchups. Calibrate how often 17-0 is reachable before publishing; a rating-only launch is a simpler alternative.

## Architecture proposal (not locked)

- A single small Go service using `net/http`, server-rendered HTML, and minimal JavaScript. Precompute a versioned candidate snapshot outside the request path; retain just enough ranked options to support second WR and duplicate fallback. Load validated snapshots into immutable Go indexes. No game request hits the upstream provider.
- Interpret “isn’t persisted year by year” as **no raw historical tables, season files, or full rosters persisted by the app**. The only durable app data would be a compact, replaceable aggregate index with a manifest and optional last-known-good copy. Entries necessarily carry season keys for team-year lookup, but raw inputs are discarded. If even those derived records cannot persist, use an embedded or startup-built index in memory and confirm what should occupy the volume instead.
- Use a single Railway service with a `/data` volume for that catalog; prepare updates separately, validate them, then publish atomically. Mounts are available at runtime, not during build or pre-deploy. Bind to `PORT` and only return ready when the catalog loads. A mounted volume can cause brief deployment downtime even with a health check.[10][11]
- Keep game state in browser memory by default (reload starts over); no accounts, saved games, draft telemetry, or result rows. Share a short roster/result and a link via X's Web Intent, which prefills a composer instead of publishing on the user's behalf.[12] A self-contained roster link or social image can be considered later; neither needs a saved game.

## Sources

[2] https://www.blacktoptrivia.com/82-0 — 82-0 Basketball Game | Build an Undefeated NBA Team
[3] https://nflreadr.nflverse.com/reference/load_player_stats.html — Load Player Level Stats — load_player_stats
[4] https://nflreadr.nflverse.com/reference/load_team_stats.html — Load Team Level Stats — load_team_stats
[5] https://nflreadr.nflverse.com/reference/load_injuries.html — Load Injury Reports — load_injuries
[6] https://nflreadr.nflverse.com/reference/load_schedules.html — Load Game/Schedule Data — load_schedules
[7] https://nflreadr.nflverse.com/reference/load_pbp.html — Load Play By Play — load_pbp
[9] https://github.com/nflverse/nflverse-data — nflverse/nflverse-data
[10] https://docs.railway.com/volumes — Using Volumes
[11] https://docs.railway.com/guides/healthchecks — Healthchecks
[12] https://docs.x.com/x-for-websites/post-button/guides/web-intent — Web intent
[13] https://github.com/nflverse/nflverse-data/releases/tag/stats_player — Release Player Summary Stats · nflverse/nflverse-data
[14] https://github.com/nflverse/nflverse-data/releases/tag/stats_team — Release Team Summary Stats · nflverse/nflverse-data
[15] https://github.com/nflverse/nflverse-data/releases/tag/injuries — Release injuries · nflverse/nflverse-data
[16] https://www.espn.com/nba/story/_/id/48976391/82-0-viral-game-tyrese-haliburton-milwaukee-bucks-trey-murphy — 82-0? Pacers' Haliburton, Bucks, more get in on viral game - ESPN
