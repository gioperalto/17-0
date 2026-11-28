# Draft HTTP API

All commands are same-origin `POST` requests with `Content-Type: application/json`. Use relative URLs from the browser; there are no CORS grants. The API rejects cross-site and sibling-origin browser requests. When TLS terminates at a proxy, preserve the public `Host`: an HTTPS `Origin` reaching a plaintext upstream requires the browser's `Sec-Fetch-Site: same-origin` header. Clients such as `curl` can omit browser metadata. Request bodies are limited to 8 KiB. Responses (including command errors) are JSON with `Cache-Control: no-store`. The API does not set cookies.

| Path | JSON body |
| --- | --- |
| `/api/draft/start` | `{"mode":"standard"}` or `{"mode":"pro"}` |
| `/api/draft/pick` | `{"token":"…","slot":"WR1"}` |
| `/api/draft/reroll` | `{"token":"…","control":"player_year"}` |

Slots: `QB`, `RB`, `WR1`, `WR2`, `TE`, `D/ST`, `K`. Reroll controls: `franchise_team`, `franchise_year`, `player_team`, `player_year`. Each successful reroll changes only its own axis and can be used once per draft history. Both Franchise controls lock after the first successful pick. A pick automatically takes the highest-ranked eligible player for that slot; the two WR slots share a candidate pool, and stable player IDs prevent duplicates even across seasons.

## Responses

Every successful command returns HTTP 200 and the full current view:

- `mode`, `token`: mode and continuation token to send with the next command.
- `franchise`, `draw`: independent `{ "franchise": "BUF", "season": 2002, "name": "Buffalo Bills" }` pairs. `name` is the catalog's season-specific team name. `draw` becomes `null` when the roster is complete.
- `roster`: seven ordered `{ "slot": "QB", "pick": null }` entries. Filled slots have `pick: { "draw": { "franchise": "BUF", "season": 2002, "name": "Buffalo Bills" }, "player": { … } }`; the pair is the team and year for that pick, not the next draw. Both modes reveal the selected player and stats immediately once the slot locks and on subsequent responses.
- `franchise_locked`, `complete`: booleans. `rerolls_used` contains all four control names with boolean values.
- `previews`: Standard only, before completion. This object maps open slot names to arrays of eligible players in pick order (empty if the slot has no eligible player). Pro omits the field entirely, including after a reroll. Pro gets no candidate list or per-slot availability signal before picking.
- `leadership`: Historical `owners`, `personnel`, and `coaches` for the current Franchise, not the Player Draw. Each ordered list contains stints with `first_week`, `last_week`, and a played `games` count, plus `name`, `title`, `source`, and `interim` when applicable. An unnamed stint marks unverified games. Standard receives leadership immediately; Pro omits it until the seventh successful pick. Both modes omit it if the optional context could not be loaded. This is independent of simulated results.

- `franchise_ratings`: `overall`, `ownership`, `talent`, and `coaching` are 0–100 display scores for the drawn historical Franchise. `ownership_estimated` and `coaching_estimated` mark thin historical samples. Ownership, Talent, and Coaching are mapped linearly onto 45–100 using fixed raw anchors (30–75, 50–84.5, and 32–75 respectively) and clamped at the endpoints. Overall is the weighted average of those display scores: 20% Ownership, 35% Talent, and 45% Coaching, before display rounding. Simulation inputs and drafted player scores are unchanged. Standard receives the scores immediately; Pro omits them until the seventh successful pick. Without a validated rated context or a complete rated historical lineup, the field is omitted. Ratings never enter the continuation token.

Player objects contain `id`, `name`, `games`, `average`, `floor`, and `ceiling`. `rating` and `rank` are present when ranked; `fallback` is present when true. No player objects include internal injury evidence.

With the playable simulation enabled, completed drafts include `results`: `wins`, `losses`, `recap`, and a chronological `timeline` of the 17 played games (no bye). Each row includes the game `number`, `opponent`, fictional `venue` (`home`, `away`, `neutral`), `won`, and cumulative `wins` and `losses` after the game. Optional `absences` list drafted `player` names and a `decisive` flag, true only when restoring that player alone would flip that loss on the same game draw. The recap reports modeled availability, not historical injuries or diagnoses. No result data is included in the continuation token.

`results.grade` and `grade_tone` are computed from wins. `results.share` provides the canonical result `url` and X `intent_url`. Public `GET /share/{mode}/{wins}` returns the card landing page and Open Graph/X metadata; its `/card.png` suffix returns a 1200×630 PNG. Only `standard` or `pro` and a canonical decimal win count from 0 to 17 are accepted, without query parameters. Cards do not attest to a draft or store results and contain no token, roster, or user data. The canonical origin is the Railway public domain when it is a valid `*.up.railway.app` host; on Railway without one it uses the existing 17–0 test host. Other runs use `http://127.0.0.1:$PORT` (default 8080), for local sharing tests only. Request host and forwarding headers are never used to build links.

Errors have shape `{"error":"invalid_token"}`. A rejected command does not return a new token; retain the current token if retrying a legal action.

| Status | Codes |
| --- | --- |
| 400 | `invalid_json`, `invalid_mode`, `invalid_token`, `invalid_slot`, `invalid_control` |
| 403 | `cross_origin` |
| 405 | `method_not_allowed` (`Allow: POST`) |
| 409 | `pick_unavailable`, `reroll_used`, `franchise_locked`, `no_reroll_alternative`, `draft_complete` |
| 413 | `body_too_large` |
| 415 | `json_required` |
| 503 | `draft_unavailable` |
| 500 | `draft_error` |

## State and startup

The server keeps the immutable historical catalog in memory, but no per-user drafts, sessions or results. The client carries a versioned, HMAC-authenticated token in the JSON body. Treat it as opaque: it is signed, not encrypted, and contains only version and expiry, draft mode, team/year axes, selected IDs with their team/year, reroll usage, and a random per-draft nonce. Picks and rerolls preserve the nonce. The server derives the season seed from that nonce and its private key; the seed is not sent to the client. There are no unpicked candidates or stats in the token. Tokens expire 24 hours after start and are invalid after a process restart or on another instance. An older issued token can be replayed or used to fork a draft; there is no single-use token enforcement or anti-cheat guarantee. Clients should serialize commands and replace the token only on success.

See [Railway startup and catalog configuration](railway.md) for the pinned seed and mounted snapshot. Without catalog configuration, `/healthz` still returns 200 for local development and all draft commands return 503. When a catalog is configured but cannot be loaded or initialized for drafting, `/healthz` and draft commands return 503. The same-origin browser client at `/` keeps its draft in memory, not in browser storage. Results simulation and deployment packaging are separate milestones.
