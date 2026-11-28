# Offline historical season context

`cmd/season-context` assembles the audited modern opponent plans and [historical leadership](historical-leadership.md) into a standalone gzip-compressed JSON artifact. It does not change the draft catalog, application startup, or simulation.

Use local files with the following SHA-256 digests to reproduce the audited build. Check both with `shasum -a 256` before building; the command validates their contents via the existing projections but does not pin arbitrary inputs at runtime.

| Input | SHA-256 |
|---|---|
| nflverse schedule `games.csv` | `5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8` |
| Published division standings CSV | `83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa` |

```sh
go run ./cmd/season-context -games /absolute/path/to/games.csv \
  -standings /absolute/path/to/standings.csv \
  -out /absolute/path/to/output/season-context.json.gz
```

Choose a new file in an existing output directory on a filesystem that supports hard links. The command publishes only after a successful build and encode, and never replaces an existing file. Keep raw inputs and intermediate outputs outside Git; copy only the verified rated gzip to `release/season-context-v2.json.gz` for packaging (see below).

Version 1 contains 768 rows, sorted by season and canonical franchise code (32 clubs × 2002–2025). The 2000–2001 entries in the separate draft catalog are outside this projection's scope. Each row has the club's completed regular-season game count, its 17 planned opponent slots, and ownership, personnel, and coaching stints. Slot margins are the opponent's **total** same-season regular-season point differential, with a separate completed-games denominator. The canceled 2022 BUF–CIN matchup stays in the plan but contributes no score. A slot's optional `designation` is a divisional home/away assignment, not a physical site. A leadership stint with no name represents unverified played games, not a bye or a claim that the role was vacant.

For the frozen v1 release, two builds with Go 1.26.2 and the pinned inputs produced identical gzip files: 93,068 bytes compressed, 1,303,237 bytes uncompressed (including the terminal newline). Gzip SHA-256: `53ec715c53bbf5cfe62746ce30f0c502e742eb96217623282efae665a8f22c35`.

```sh
NFLDATA_ROTATION_AUDIT=/absolute/path/to/games.csv \
NFLDATA_STANDINGS_AUDIT=/absolute/path/to/standings.csv \
  go test ./internal/catalog -run '^TestHistoricalSeasonContextArtifact$' -count=1 -v
```

## Read-only loading

`catalog.LoadSeasonContext(path, pin, playableKeys)` loads one gzip member into a separate in-memory index. Supply the trusted SHA-256 of the **compressed file** and the catalog keys eligible for the franchise draw (not the 2000–2001 rows). The loader bounds reads to 1 MiB compressed and 4 MiB decompressed, validates version 1 or 2 and its rows, and returns no index if a playable key is missing. Lookup returns a copy. A zero point differential with a valid completed-game denominator is evidence, and unnamed leadership stints remain unassigned.

The image verifies the compressed digest at build time, then supplies `SEASON_CONTEXT_PATH=/app/season-context.json.gz` and `SEASON_CONTEXT_SHA256` to the app. The historical context is read-only and separate from the mounted draft catalog. Startup validates configured context even without a season model so that the Franchise panel can display leadership. Missing or invalid context leaves drafting available without leadership. Packaging the rated artifact supplies offline ratings inputs but does not, by itself, enable simulated results.

To exercise the loader against the pinned artifact and checked-in release draft catalog:

```sh
SEASON_CONTEXT_AUDIT=/absolute/path/to/season-context.json.gz \
  go test ./internal/catalog -run '^TestHistoricalSeasonContextLoad$' -count=1 -v
```

## Rated release

Use the same two pinned inputs and add `-ratings` to the command above. Build twice to new paths and compare the gzip files byte for byte before updating the image and loader test pins. Go 1.26.2 produced identical v2 builds; the compressed artifact is 134,999 bytes, SHA-256 `83f82f513d9f7816bec8e7c0519403f3073db4877a33638e95950c4698c3450d`. The checked-in v1 artifact remains a frozen compatibility fixture; a new build without `-ratings` also incorporates the refreshed source rows and will not reproduce the frozen v1 digest.
