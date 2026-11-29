# Head-to-head release plan

## Product contract

- Two players draft independent seven-slot rosters and play one neutral-site game. The server owns the 60-second deadline. On expiry it fills any open slots with legal picks; submitted picks stay locked. Resolve a finished game exactly once, even after simultaneous requests, disconnects or an app restart.
- Matchmaking takes the oldest eligible request in your league first, then searches the nearest league with a waiting player. Five leagues: Garbage Time (0–999), Rookie League (1000–1199), Pro League (1200–1599), Contender League (1600–1999), and Elite League (2000–2400). Start at 1000 in Rookie League on each ladder. Update both scores from the pre-game ratings in the same transaction. Elo-style updates reward upsets and make expected losses less costly. League is derived from score; upward and downward threshold crossings are automatic.
- Ranked Standard and Pro have separate matchmaking, ratings, and leaderboards. Standard shows player choices; Pro shows eligible slots without player names and picks the best eligible player when you select a slot. Direct challenges stay unranked and use Standard rules. The match room explains the selected mode before you queue.
- Public profiles show the generated handle, H2H standings, and achievements designated public. A profile does not disclose a sign-in identifier or private contact graph. Handles are immutable, assigned by the server, and unique under a database constraint. Players can add a profile to contacts and send a private invitation. Direct challenges are unranked by default to prevent score farming.

## Data and identity

Use Railway Postgres via an app-private `DATABASE_URL` reference, without a public database proxy. Configure backups before activating persistent accounts. Set `ONLINE_PLAY_ENABLED=true` only when ready to enable online play. The app requires a loaded draft catalog and all three PostgreSQL schemas before serving online routes or starting the deadline worker. Missing or unusable configuration leaves solo play and its health check available; online API calls report that the feature is unavailable.

Ranked joins and direct match acceptance enter the existing Redis season ingress on Railway. Both kinds of matchup share its single worker and 32-job admission limit with solo season generation. Keep one app replica. Redis stores only opaque work IDs; PostgreSQL still owns matchmaking, deadlines and results. When Redis is unavailable, new matchmaking requests receive `503` and `Retry-After`, and unadmitted requests do not create matches. If the shared queue is configured, solo work can still run through its bounded local worker. Existing drafts, queue reads and heartbeats, cancellations, and deadline settlement do not wait for Redis admission.

- Accounts start without email. The server assigns an immutable public handle. A private recovery code restores access in another browser; the public handle is never an authentication secret. Recovery issues a pending replacement valid for confirmation for ten minutes. Confirming after saving the new code activates the session and revokes the previous code and sessions. Until confirmation, the old code can restart recovery if the browser lost the response. New signups share a database-backed limit of 20 per rolling minute and 300 per rolling 24 hours. A blocked signup returns `429` with `Retry-After`; existing account access is unaffected.
- Only unexpired browser progress can be imported. Authenticate the account first and dedupe by `(player_id, achievement_id)`; retries must not overwrite a server-earned trophy with a legacy claim. Imported trophies are permanent and marked as legacy. Old signed share links attest to game issuance, not identity or original expiry. Legacy claims must not influence ranked results. New achievements are permanent when awarded by the server to a signed-in player. Players without accounts retain the existing browser-only Trophy Room.
- Proposed match data: membership, draft state/deadline, result, and rating event. Use a unique match settlement ID, atomic queue claims, one active membership per player and explicit idempotency for retries. Keep credentials/session hashes and migration data private; publish only the explicit profile fields.

## Deployment and beta

The initial Head to Head release is a reset-tolerant beta on the existing Railway plan. No plan upgrade is required. The lobby warns players before account creation that accounts, ranked records, and account trophies may be reset. Keep PostgreSQL private and do not give the app or CI Railway management tokens. Code deployment and enabling `ONLINE_PLAY_ENABLED` are separate steps. For a durable release after beta, verify a hosted recovery path before removing the warning.

## Checkpoints

1. League rules: test thresholds, queue selection and rating changes in Go.
2. Database and identity: test schema up/down or rollback, repeated migrations, handle collision handling, credential recovery, and legacy import twice against an isolated Postgres instance.
3. Solo achievement persistence and profile: test authorized award writes, public/private projections, browser migration and existing public links.
4. H2H draft and settlement: test 59.999/60-second behavior, partial auto-picks, duplicate commands, atomic result and rating writes, and restart recovery with two real browser sessions.
5. Contacts and challenges: test expiry, cancellation, acceptance only by the recipient, rate limits, and no ranked effect from direct challenges.
6. Deployment: verify private PostgreSQL access, tested backup/restore, and a two-client staging match before public activation.
