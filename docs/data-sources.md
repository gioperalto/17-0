# Offline NFL data contracts

The `internal/nfldata/testdata` CSVs are small row/column projections, not full seasons. The 2000 Chargers–Raiders and 2025 Chiefs–Chargers examples come from the assets below. Credit: nflverse contributors (schedule data originally maintained by Lee Sharpe). Release repository license: [CC BY 4.0](https://github.com/nflverse/nflverse-data/blob/master/LICENSE); see the [release repository](https://github.com/nflverse/nflverse-data) and [nflreadr dataset documentation](https://nflreadr.nflverse.com/reference/index.html). No images or upstream fantasy-score columns are needed.

Pinned endpoint verification inputs (SHA-256 of the original bytes; release assets may be regenerated, so match the digest before reproducing the audit):

| Asset | SHA-256 |
|---|---|
| [Schedule](https://github.com/nflverse/nflverse-data/releases/download/schedules/games.csv) | `5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8` |
| [2000 player](https://github.com/nflverse/nflverse-data/releases/download/stats_player/stats_player_week_2000.csv) | `f0b95af81312d29de98947bd1e5aca049edfb1f9d7a7d74862f5c12bf47ad1bd` |
| [2025 player](https://github.com/nflverse/nflverse-data/releases/download/stats_player/stats_player_week_2025.csv) | `f7b117394e1435efd368e31ed8a83fe14188c4f96d886b0e8930d986bb75bc1b` |
| [2000 team](https://github.com/nflverse/nflverse-data/releases/download/stats_team/stats_team_week_2000.csv) | `b837c3dde818163f3f08a3a8109492ace944ecde907efdab24c8c8218bdf952b` |
| [2025 team](https://github.com/nflverse/nflverse-data/releases/download/stats_team/stats_team_week_2025.csv) | `f27f6ae1d97cd606b34f25e653b3e1f590c61b8c4b3a7b4e120fe51e82467064` |

Importers receive decompressed CSV streams. Required columns are selected by name; reordered and extra columns are allowed, missing/duplicate headers and inconsistent row widths fail. Tests use local fixtures only. For additional seasons use the same weekly filename patterns with the desired year and record the exact asset digests. Asset existence is not evidence of complete games or coverage.

See [M20 historical leadership evidence](historical-leadership.md) for the offline coaching, ownership and personnel join and the opt-in audit against the pinned schedule.

## D/ST evidence

PBP inputs (gzip bytes; credit nflverse/nflfastR): [2000](https://github.com/nflverse/nflverse-data/releases/download/pbp/play_by_play_2000.csv.gz) `18804cf9e8299adbbb6cdaca479aa2b33f3a76f4389afe5ccdc654b12477d7e8`; [2025](https://github.com/nflverse/nflverse-data/releases/download/pbp/play_by_play_2025.csv.gz) `a518c6b8750cc671f6078e71aa7a44033b37b5ba02dbd714e5fc9faee782c758`. The fixture projects only TDs and final play rows. Match PBP final scores to the schedule before using TD counts. This is a sanity check, not proof that every play is present. Do not substitute `pt_return_tds` (punting side) or sum aggregate TD columns as if they were disjoint. In particular, the 2025 Baltimore weekly `def_tds` is zero despite a verified fumble-return score. Points against is the opponent's final scoreboard total from all units, not a scoring-policy decision about which points a defense should be charged.

Cross-checks (comparison only, not ingested): [2000 DEN–STL](https://pro-football-reference.com/boxscores/200009040ram.htm): STL punt return and DEN interception return, 41–36; [2000 SD–OAK](https://pro-football-reference.com/boxscores/200009030rai.htm): Oakland safety, 9–6; [2025 NE–MIA](https://www.espn.com/nfl/boxscore/_/gameId/401772728): NE kickoff and MIA punt returns, 33–27; [2025 CLE–BAL](https://www.clevelandbrowns.com/news/ravens-41-browns-17-final-score-stats-game-recap): Baltimore punt block and defensive fumble return, 41–17; [2025 SEA–PIT](https://www.espn.com/nfl/game/_/gameId/401772836): Seattle's own kickoff recovery TD, 31–17. A muffed punt recovered for a TD by the kicking side (2000 DEN–KC) belongs in other kick-play TDs, not the initial return team's totals. `Nil` evidence for a scheduled game is separate from a known zero. Both teams in `2000_03_SD_KC` and `2000_06_BUF_MIA` are absent in both weekly team and PBP releases.

## Availability evidence

Use the [nflverse injury report CSVs](https://github.com/nflverse/nflverse-data/releases/tag/injuries), documented as starting in [2009](https://nflreadr.nflverse.com/reference/load_injuries.html). The 2009–2025 releases contained reports for all 32 teams each season; neither that coverage nor the absence of an individual report establishes health or participation. The week-17 2022 Buffalo–Cincinnati reports are excluded because the game does not appear among completed games; conflicting reports (two cases in the 2024 asset) remain unknown instead of letting file order decide. Stats rows, report rows, and report status are separate evidence; the schedule is not the player's employment or participation denominator. No injury probability or missed-game rate is inferred. Before 2009 report evidence is unavailable.
