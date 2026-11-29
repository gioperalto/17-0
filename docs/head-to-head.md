# Head-to-head release plan

## Product contract

- Two players draft independent seven-slot rosters and play one neutral-site game. The server owns the 60-second deadline. On expiry it fills any open slots with legal picks; submitted picks stay locked. Resolve a finished game exactly once, even after simultaneous requests, disconnects or an app restart.
- Matchmaking takes the oldest eligible request in your tier first, then searches the nearest tier with a waiting player. Five provisional bands: Rookie (0–799), Starter (800–999), Playmaker (1000–1199), All-Pro (1200–1399), and Legend (1400–2400). Start at 1000. Update both scores from the pre-game ratings in the same transaction. Elo-style updates reward upsets and make expected losses less costly. Tier is derived from score; upward and downward threshold crossings are automatic.
- Public profiles show the generated handle, H2H standings, and achievements designated public. A profile does not disclose a sign-in identifier or private contact graph. Handles are immutable, assigned by the server, and unique under a database constraint. Players can add a profile to contacts and send a private invitation. Direct challenges are unranked by default to prevent score farming.

## Data and identity

Use Railway Postgres via an app-private `DATABASE_URL` reference, without a public database proxy. Configure backups before activating persistent accounts. Keep Redis and solo mode independent. Disable H2H cleanly before its configuration is present; do not start the public queue on an unverified schema.

- Accounts start without email. The server assigns an immutable public handle. A private recovery code restores access in another browser; the public handle is never an authentication secret.
- Only unexpired browser progress can be imported. Authenticate the account first and dedupe by `(player_id, achievement_id)`; retries must not overwrite a server-earned trophy with a legacy claim. Imported trophies are permanent and marked as legacy. Old signed share links attest to game issuance, not identity or original expiry. Legacy claims must not influence ranked results. New achievements are permanent when awarded by the server to a signed-in player. Players without accounts retain the existing browser-only Trophy Room.
- Proposed match data: membership, draft state/deadline, result, and rating event. Use a unique match settlement ID, atomic queue claims, one active membership per player and explicit idempotency for retries. Keep credentials/session hashes and migration data private; publish only the explicit profile fields.

## Checkpoints

1. League rules: test thresholds, queue selection and rating changes in Go.
2. Database and identity: test schema up/down or rollback, repeated migrations, handle collision handling, credential recovery, and legacy import twice against an isolated Postgres instance.
3. Solo achievement persistence and profile: test authorized award writes, public/private projections, browser migration and existing public links.
4. H2H draft and settlement: test 59.999/60-second behavior, partial auto-picks, duplicate commands, atomic result and rating writes, and restart recovery with two real browser sessions.
5. Contacts and challenges: test expiry, cancellation, acceptance only by the recipient, rate limits, and no ranked effect from direct challenges.
6. Deployment: verify private PostgreSQL access, tested backup/restore, and a two-client staging match before public activation.
