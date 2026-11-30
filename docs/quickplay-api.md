# Quick Play API

Quick Play uses the same account session cookie as Head to Head. All requests must be same-origin and responses are non-cacheable. It requires online play and PostgreSQL, but not a live opponent, matchmaking worker, or ranked slot.

| Method and path | JSON body | Success |
| --- | --- | --- |
| `GET /api/quickplay/match` | — | `200`: resume your unfinished draft or start a new one if none is active |
| `GET /api/quickplay/match/status` | — | `200`: latest draft or result, or `{ "status": "idle" }`; never starts a draft |
| `POST /api/quickplay/match/pick` | `{ "token": "…", "revision": 0, "slot": "QB", "player_id": "…" }` | `200`: updated draft or final result; `player_id` may be omitted for the default pick |
| `POST /api/quickplay/match/reroll` | `{ "token": "…", "revision": 0, "control": "franchise_team" }` | `200`: updated draft; all four H2H reroll controls are supported |
| `POST /api/quickplay/match/abandon` | `{ "token": "…" }` | `204`: discard your unfinished draft and return to the lobby |

Successful draft responses use the H2H view with `mode: "quickplay"`, `ranked: false`, `opponent_ready: true`, `wait_seconds: 0`, and an opaque `token`. There is no `deadline`. The opponent is labeled `Saved roster` or `House roster`; the opponent franchise and roster are first returned in `result` on the final pick. `result.winner` is `You` or the opponent label. There are no score, league, or award changes.

Use the returned `token` and `draft.revision` for the next command. After a network error retry the **same** request (including a final pick); a committed command replays the latest view of that match without applying again. On `409 draft_revision_conflict` for a pick or reroll, GET `/api/quickplay/match/status` and replace local state; do not automatically resubmit the stale action. GET starts a new draft after settlement, so do not use it to recover a lost final-pick response before retrying the final pick itself. Other `409` codes (such as `reroll_used`) do not require a refresh.

On Exit, POST `/abandon` with the last token. A retry before a new draft starts still returns `204`. A stale token cannot abandon a newer revision or draft (`409 draft_revision_conflict`); return to the lobby without retrying against a new token, or let the user explicitly reopen and exit that draft. Abandoning with the current token after settlement is a no-op. Dropping the token without calling abandon leaves the unfinished draft resumable.

The final pick inserts only the completed player roster snapshot, not the opponent roster or account/session details in its JSON. PostgreSQL retains at most the 100 newest snapshots and chooses uniformly among usable snapshots from other accounts; if none are usable it generates a house roster. Quick Play tables are additive and independent of the live H2H schema version. A Quick Play migration failure disables only Quick Play.
