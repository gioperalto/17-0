# Head-to-head HTTP API

H2H uses the app's account session cookie and Postgres. JSON is private/no-store. Mutations use the same-origin check used by solo draft routes. The API is unavailable unless H2H initialization succeeds; solo play does not depend on it.

| Method and path | Body | Success |
| --- | --- | --- |
| `POST /api/h2h/queue` | none | Join/retry ranked matchmaking. Returns queue status. |
| `GET /api/h2h/queue` | none | Read queue status; returns `waiting`, `matched`, `settled` (latest played match), or `idle`. |
| `PUT /api/h2h/queue` | none | Renew an existing unexpired wait without changing arrival order. Does not rejoin an expired wait. |
| `DELETE /api/h2h/queue` | none | Cancel waiting. If already matched, returns the match; cancellation never forfeits it. |
| `GET /api/h2h/matches/{id}` | none | Read a match you belong to. |
| `POST /api/h2h/matches/{id}/pick` | `{"revision":0,"slot":"QB","player_id":"…"}` | Lock an eligible player; omit `player_id` to take the top available candidate. |

A wait expires 30 seconds after joining or the last heartbeat, whichever is later. The browser sends heartbeats while its Head to Head lobby is open and the page is visible. After expiry, the player must join again. A match already assigned is unaffected by queue expiry.

Queue responses have `status` and, when applicable, `match_id`. Match responses have `id`, `status` (`drafting`/`settled`), `ranked`, `deadline` (RFC3339 UTC), `opponent` (handle), `draft` (`franchise`, `draw`, `roster`, `choices`, `revision`), and `opponent_ready`. After settlement `result` also contains `winner` (handle), `win_probability` (for the requesting player), and `opponent_roster`; ranked games include `score_before` and `score_after`. Draft slots are `QB`, `RB`, `WR1`, `WR2`, `TE`, `D/ST`, `K`. Picks start at revision 0 and advance by one. Repeating the same revision with the same payload does not pick twice. A stale or conflicting command returns `409`; ineligible picks return `422`. An expired draft settles before considering a new submission; a late request returns the settled match instead of locking a submitted pick. Non-members and unknown matches get `404`; unauthenticated requests get `401`.

A join or cancellation retry is safe while queued or matched; a join after settlement starts a new search. Settings and deadlines are server-owned and the deadline applies at the point the server obtains the match lock. Both seven-slot drafts are independent. At expiry, only unfilled slots are auto-picked. Settlement uses the difference between the rosters’ neutral-site log odds with equal coaching and ownership; the match's stored random seed makes a failed settlement retry reproducible with the same catalog and model. A match settles immediately if both drafts finish before their deadline. Ranked settlement records each player's score change and ranked win/loss atomically; unranked settlement changes neither.

Integration (Go): `newH2H(ctx, accounts, catalogIndex)` initializes the versioned store/schema. `registerH2H(mux, api)` accepts nil to explicitly return 503. Run `api.run(ctx)` in the app lifecycle for deadline recovery even without requests; it exits on context cancellation. Pass `api.createUnrankedMatch` to `registerSocial`. It runs in the invitation acceptance transaction, removes any ranked queue entries for both participants, and refuses if either already has an active match. It does not commit the transaction.

Run the HTTP integration tests with `TEST_DATABASE_URL=<disposable Postgres URL> go test ./cmd/17-0 -run '^TestH2H' -v`. The test database user must be allowed to create and drop isolated schemas. Keep the same loaded catalog across restarts draining active drafts; the durable draft and result records reference catalog player IDs and team-years.
