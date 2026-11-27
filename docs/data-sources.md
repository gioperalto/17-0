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
