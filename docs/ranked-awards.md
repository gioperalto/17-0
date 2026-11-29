# Permanent ranked achievements

The Standard and Pro settlement transactions grant the server trophies below. It updates both ratings and records, saves the result and rating events, writes any trophies, and closes the match atomically. Both final-pick and deadline settlement use this path. The transaction-level ranked lock serializes standings snapshots across ranked matches; it is separate from the matchmaking lock. Existing awards keep their original unlock time on conflict. Unranked games neither earn awards nor count toward (or break) a ranked streak.

| Key | Name | Requirement |
| --- | --- | --- |
| `h2h-pro` | Called Up | Cross into Pro (tier 3, 1000+) from below. Starting at 1000 does not qualify. |
| `h2h-elite` | Gold Jacket | Cross into Elite (tier 5, 1400+) from below. |
| `h2h-ten` | Ten Straight | Win 10 consecutive ranked games. |
| `h2h-five` | Rebuild Year | Lose 5 consecutive ranked games. |
| `h2h-upset` | Any Given Sunday | Win against a player at least one tier higher before the match. |
| `h2h-giant` | Giant Slayer | Win against a player at least two tiers higher before the match; also qualifies for Any Given Sunday. |
| `h2h-first` | King of the Hill | Place #1 after a ranked settlement, with at least one ranked game on that ladder. |
| `h2h-top-ten` | Playoff Picture | Place in the top 10 after a ranked settlement, with at least one ranked game on that ladder. |

`GET /api/achievements` includes the eight definitions. `GET /api/identity/trophies` returns earned keys with `source: "server"`; the verified public profile projection uses the same catalog. Browser imports and solo achievement issuance/sharing continue to accept only the solo keys. Either ladder’s verified `h2h-first` unlocks The Gold Throne theme.

All accounts occupy leaderboard positions, ordered by score descending, wins descending, losses ascending, then handle ascending under `COLLATE "C"`. The played-game requirement is applied **after** positions are assigned. Settlement checks the whole top ten, including nonparticipants who move up. No trophies are issued at signup. There is no schema migration or retrospective award pass in this slice: old ranked events can extend a streak on a new settlement, but past promotions, upsets, ended streaks, and historical placements are not retroactively awarded. Current placements are first evaluated on the next ranked settlement.

Badges belong to the account, but a qualifying streak, promotion, upset, or placement must come from one ladder. Existing ranked games are Standard history. Earning the same badge on the other ladder does not change its original unlock time.
