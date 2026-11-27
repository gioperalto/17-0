# Historical catalog and coverage audit

Build the catalog offline using the [nflverse releases](https://github.com/nflverse/nflverse-data/releases) ([CC BY 4.0](https://github.com/nflverse/nflverse-data/blob/master/LICENSE)). See [source credits and contracts](data-sources.md). Put the original release assets in a local input directory with these names:

| Release asset | Local filename |
|---|---|
| `schedules/games.csv` | `games.csv` |
| `stats_player/stats_player_week_<year>.csv` | `player<year>.csv` |
| `stats_team/stats_team_week_<year>.csv` | `team<year>.csv` |
| `pbp/play_by_play_<year>.csv.gz` | `pbp<year>.csv.gz` |
| `injuries/injuries_<year>.csv` (2009 onward) | `injuries<year>.csv` |

The paths in the first column are relative to `https://github.com/nflverse/nflverse-data/releases/download/`. The [input manifest](catalog-inputs.sha256) pins the exact 96 assets used below; check it from the input directory (`shasum -a 256 -c /path/to/docs/catalog-inputs.sha256`). The 2025 season is the last completed season in this run. Supply `-through` explicitly when refreshing; the builder requires a complete regular-season schedule for each included season, with the 2022 BUF–CIN cancellation accounted for. Keep the raw inputs and both outputs outside Git, place both outputs outside the input directory, and only deploy `catalog.json`.

```sh
go run ./cmd/catalog -input /path/to/inputs -through 2025 \
  -out /path/to/output/catalog.json -audit /path/to/output/catalog-audit.json
```

The builder loads one season's source data at a time, then ranks all derived stints together using the [scoring contract](scoring.md). Catalog version 1 records ordered candidates per franchise, season, and role (including WR alternatives), with summary and ranking fields. Report-era player stints carry counts of observed stat rows, joined report games, conflicts, and known statuses. These counts are not estimates of injuries, games missed, good health, or player participation. No weekly rows are retained in the catalog. Missing assets, invalid schemas, or failed required joins stop the build before either output is written. Observed gaps appear in the separate audit rather than being imputed as zero. Each output replaces its target atomically after encoding; the two files are not a transactional pair.

## Observed coverage: 2000–2025

26 seasons, 830 franchise-seasons, 6,719 completed regular-season games (13,438 team-games). All franchise-seasons have at least one scored candidate per role and at least two WRs. No season/role lacks a comparison population.

| Role | Scored observations | Candidate stints | 1–2 game fallbacks | Team-games with no scored line |
|---|---:|---:|---:|---:|
| QB | 16,045 | 2,031 | 494 | 37 |
| RB | 37,779 | 3,949 | 590 | 24 |
| WR | 57,078 | 5,722 | 772 | 20 |
| TE | 27,799 | 3,116 | 483 | 158 |
| K | 13,746 | 1,167 | 154 | 50 |
| D/ST | 13,289 | 830 | 0 | 149 |

- All 13,746 available kicker rows were scorable. The 50 team-games with no scored kicker line do not imply no kicking took place. Likewise, a player position without a scored line is an observation about the feed, not about who played.
- D/ST: 13,418 weekly boxes and 13,304 team-games with verified PBP; 13,289 had both. The 20 missing boxes are all from 2000–2002. The 134 unverified PBP team-games span 67 games: two absent entirely, 64 that failed the terminal-score check, and `2012_06_KC_TB`, where a flagged punt return TD lacks a return team. Five team-games are missing both types of evidence. The audit lists each game ID, franchise, role, and reason (443 gap entries total, counting overlapping reasons separately).
- Injury reports: 2000–2008 unavailable; 2009–2025 included all 32 franchises per season. There were 87,189 distinct joinable player/franchise/game reports, including two conflicts. Of those, 26,768 joined to scored candidate stints. A report without a game status or with conflicting statuses is not a known status.

Two full runs on these inputs produced byte-identical output. The catalog was 3,005,388 bytes (SHA-256 `22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb`); the per-season audit was 50,737 bytes (SHA-256 `4f2a38445973b48a54dc243ade7c09a5ebb0f70d3b52ae952eab3757d8708d5d`).
