# Head-to-head social API

All routes are under `/api/h2h`. Errors use the game's JSON error format. Responses use `Cache-Control: no-store`.

| Method and path | Request | Success |
| --- | --- | --- |
| `GET /profiles/{handle}` | No session required | `200 {handle, score, tier, league, wins, losses, rank, pro?: {score, wins, losses, rank, league}, quickplay: {wins, losses, rank?}, achievements: [achievementId, ...], badges: [{id, name, source}, ...]}`. Top-level standings mirror Pro; the legacy Standard standings are not public. Pro ranks include all accounts. Quick Play ranks include only accounts with recorded results; an unplayed account has zero wins and losses and no rank. `achievements` lists verified IDs only. `badges` shows verified awards (`server`) and catalog badges saved from a browser (`legacy`, not verified). Browser-only storage and older private imports are not visible unless explicitly published. The browser import request sets `publish: true` only when the player uses the public-profile save button. Missing profile: `404`. |
| `GET /contacts` | Session required | `200 {contacts: [{handle}, ...]}` sorted by handle. |
| `PUT /contacts/{handle}` | Session required | `204`; adding the same profile twice is harmless. |
| `DELETE /contacts/{handle}` | Session required | `204`; removal is idempotent. |
| `GET /challenges` | Session required | `200 {challenges: [...]}`; pending first, then most recent, limited to the latest 100 entries in that order. |
| `POST /challenges` | Session and JSON `{ "handle": "recipient-handle" }` | `201` with the challenge. |
| `POST /challenges/{id}/accept` | Recipient session required | `200` with the accepted challenge and `matchId`. Retrying acceptance returns the same match ID. |
| `POST /challenges/{id}/decline` | Recipient session required | `200` with the declined challenge. |
| `POST /challenges/{id}/cancel` | Sender session required | `200` with the cancelled challenge. |

A challenge has `id`, `sender`, `recipient` (public handles), `status` (`pending`, `expired`, `accepted`, `declined`, or `cancelled`), `createdAt`, `expiresAt` (RFC 3339 UTC timestamps), `ranked: false`, and `matchId` only after acceptance. Invitations expire after 10 minutes. A sender can create at most five invitations per rolling minute and have only one pending invitation to a given recipient. A pending duplicate is `409`; an exceeded rate limit is `429` with `Retry-After`. Invalid transitions and expired invitations return `409`, while unknown or unauthorized challenge IDs return the same `404`. Self-contacts and self-challenges are rejected. Contacts are private, one-way bookmarks; a contact relationship is not required to challenge a profile.

Integration: run `migrateSocial(ctx, db)` after the account/match migrations and call `registerSocial(mux, accounts, createUnrankedMatch)`. Pass nil accounts if the schema is unavailable; the routes report `503`. The callback signature is `func(context.Context, *sql.Tx, string, string) (string, error)` (sender and recipient player IDs). It must create **only** an unranked match using the supplied transaction and must not commit it; acceptance and creation commit together. Wrap `errSocialMatchUnavailable` for domain conflicts such as a player already being in an active match.
