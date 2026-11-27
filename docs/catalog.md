# Historical catalog and coverage audit

For the separate offline M20 artifact, see [historical season context](season-context.md).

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

## Startup and recovery

The app does not download NFL data at runtime. A release can provide the builder's raw `catalog.json` at `CATALOG_SEED_PATH`, outside the mounted volume, and pin the exact release bytes (including whitespace) with `CATALOG_SEED_SHA256`. Set the digest from a trusted build, not from whatever file is present at startup. To test automatic seeding locally:

```sh
mkdir -p ./test-volume
RAILWAY_VOLUME_MOUNT_PATH="$PWD/test-volume" \
  CATALOG_SEED_PATH=/absolute/path/to/catalog.json \
  CATALOG_SEED_SHA256=22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb \
  go run ./cmd/17-0
```

The digest in this example is for the audited build above. With no mount, a configured seed is validated and loaded only into memory. With no catalog settings, `/healthz` returns 200 in development mode. With any catalog setting, readiness returns 200 only after startup has loaded usable data; otherwise `/healthz` serves 503 and the startup log explains the failure. Correct the configuration or storage and restart; the running process does not reload files.

On a mount, startup first validates `catalog.json`. The app's snapshot format is envelope version 1: JSON containing `envelope_version`, `sha256`, and the base64 `payload` of the original builder bytes. The stored digest detects corruption, not tampering by someone with volume write access. The builder format remains version 1 and is unchanged. A legacy raw mounted file is accepted only if its bytes match the configured digest. The loader also checks usable role depth and candidate structure before indexing. Candidate IDs must be at most 128 bytes so signed draft continuations fit the 8 KiB request limit even after JSON escaping and base64 encoding. Builder payloads are limited to 16 MiB.

A valid mounted catalog wins regardless of the release seed and isn't rewritten. If the file is absent or corrupt, startup validates the release seed, writes and syncs a temporary snapshot on the same filesystem, and atomically renames it over the active file. An invalid seed never replaces the mounted file. The service must be the sole writer during startup; stop it before modifying the volume.

**Refresh or rollback:** Save a known-good envelope outside the active path. To select a different pinned release seed, stop the service, move the previous catalog aside, and start with the desired release seed and digest so it seeds the now-empty path. A deploy by itself doesn't replace a valid mounted catalog. To roll back, stop the service, put a known-good snapshot in a temporary file on the volume, and rename it over `catalog.json`. Restart and check `/healthz`; the restored envelope is independent of the newer release seed. Keep the snapshot and release configuration paired if using legacy raw files. Railway image packaging and staging verification are separate milestones.
