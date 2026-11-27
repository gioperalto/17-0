# M20 historical leadership evidence

`nfldata.ReadHistoricalLeadership(games)` builds an offline index for 2002–2025. `Lookup(season, team)` accepts historical aliases and returns the historical team identity, the played-game counts for each consecutive coaching stint, and the known controlling owner and GM or football personnel lead. `Played` preserves the per-game leadership join and final scoreboard, so downstream code can group games coached under each owner without using the player draw. Unknown owner/personnel games have zero-valued terms; no matching coach is represented by an empty name. An empty interim source means the appointment's interim status is not independently verified, not that the coach was permanent.

## Inputs and limitations

- The base is the [nflverse schedule](https://github.com/nflverse/nflverse-data/releases/download/schedules/games.csv), pinned in [Offline NFL data contracts](data-sources.md). Use the coach fields on the two sides of each completed regular-season game. The source is not a definitive record of who stood on the sideline for every game, especially for short acting appointments. Unplayed/cancelled games and postseason games never count.
- The checked-in [leadership seed](../internal/nfldata/data/leadership.csv) is intentionally partial. Each row has its own source. Prefer official club media guides, announcements and contemporaneous league reports for appointment dates and titles. Encyclopedic executive directories can point to leads, but yearly ranges alone cannot resolve overlap, interim service, or a controlling interest. An announced deal, a league approval vote, and a closing can happen on different dates; prefer the transfer of control, not an announcement or a minority transaction.
- The CSV accepts inclusive season bounds and optional effective-date bounds `[from, until)` in `YYYY-MM-DD`. A blank bound does not assert a transaction date. Only provide season-wide evidence if supported for the regular season; if a role is documented only for part of a season, leave the remainder unassigned. Use one row for a controlling group or jointly controlling owners. The `personnel` role preserves the sourced title, even when it is not “General Manager.” Season summaries show only terms matched to played games, not offseason-only appointments.
- Dated `interim_coach` rows are authoritative for the games in their window, while `ScheduleCoach` retains the upstream value. For a change announced after a game, start the game-level override after that game. For example, the [Packers' announcement](https://packers.com/news/packers-announce-head-coaching-change) was on December 2, 2018, after that day's game. Leave gaps when the duration is uncertain. The seed resolves two observed discrepancies: the raw feed lists Ron Rivera for all of Carolina's 2019 season despite [Perry Fewell's December appointment](https://www.panthers.com/news/carolina-panthers-part-ways-with-head-coach-ron-rivera), and lists “Jay Rosburg” for the last two Denver games of 2022, where the club names [Jerry Rosburg](https://www.denverbroncos.com/news/broncos-name-jerry-rosburg-as-interim-head-coach).
- No runtime downloads, UI/API changes, grades, simulation adjustments, or Pro disclosure are included.

## Reproduce the real-data audit

```sh
LEADERSHIP_GAMES_CSV=/absolute/path/to/games.csv go test ./internal/nfldata -run '^TestHistoricalLeadershipAudit$' -count=1 -v
```

The test checks the schedule SHA-256, 32 teams per season, expected completed games (including the cancelled 2022 Buffalo–Cincinnati game), and sourced transitions including Cleveland's 2012 ownership transfer and 2018 coaching change. Results on that snapshot:

| Evidence | Franchise-seasons with any | Franchise-seasons with every played game | Team-game sides |
| --- | ---: | ---: | ---: |
| Head coach name (raw and enriched) | 768 / 768 | 768 / 768 | 12,446 / 12,446 |
| Controlling ownership | 31 / 768 | 31 / 768 | 503 / 12,446 |
| GM or titled personnel lead | 22 / 768 | 20 / 768 | 350 / 12,446 |

All three roles cover every played game in 13 franchise-seasons. There are 38 multi-coach franchise-seasons in the raw feed and 41 after corrections. Verified interim evidence covers 36 team-game sides in six franchise-seasons; 24 team-game coach names differ from the raw feed. The 2025 audit checks the [Giants' switch to Mike Kafka](https://www.giants.com/news/week-11-green-bay-packers-mike-kafka-jameis-winston-jaxson-dart-russell-wilson-graham-gano-micah-parsons) and the [Titans' switch to Mike McCoy](https://www.tennesseetitans.com/news/interim-coach-mike-mccoy-extends-plenty-of-thank-yous-after-titans-wrap-up-2025-season), preserving both raw coaches. These are evidence coverage counts, not independent verification of all upstream coaching names.
