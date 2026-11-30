# Permanent online achievements

Pro Arena settlement updates both players’ ratings and records, saves the result and rating events, and grants eligible trophies in one transaction. Both final-pick and deadline settlement use this path. Direct challenges and legacy Standard matches cannot earn new online trophies or affect a Pro Arena streak.

## Pro Arena

- **Called Up** (`h2h-pro`): Cross into Pro League from below.
- **Gold Jacket** (`h2h-elite`): Cross into Elite League from below.
- **Ten Straight** (`h2h-ten`): Win 10 consecutive Pro Arena games.
- **Rebuild Year** (`h2h-five`): Lose 5 consecutive Pro Arena games.
- **Any Given Sunday** (`h2h-upset`): Beat an opponent at least one league higher before the match.
- **Giant Slayer** (`h2h-giant`): Beat an opponent at least two leagues higher; this also qualifies for Any Given Sunday.
- **King of the Hill** (`h2h-first`): Reach #1 after playing at least one Pro Arena match. Unlocks **The Gold Throne**.
- **Playoff Picture** (`h2h-top-ten`): Reach the top 10 after playing at least one Pro Arena match.

The Pro Arena board sorts by score, wins, fewest losses, then handle. All accounts have a position, but only players who have played qualify for placement achievements. Settlement checks the whole top ten, including nonparticipants who move up.

## Quick Play

- **Quick Play Royalty** (`quickplay-first`): Reach #1 after completing at least one Quick Play match. Unlocks **Mascot Mayhem**.

Each completed Quick Play match adds one win or loss to the drafting account’s record. The saved opponent’s account is unaffected. The board sorts by most wins, fewest losses, then handle. Older Quick Play results are not backfilled. Quick Play doesn’t affect Pro Arena ratings or trophies.

Both boards use a stable handle order (`COLLATE "C"`). Achievements are permanent: previously earned Standard awards remain in the account, with their original unlock dates. `GET /api/achievements` lists current criteria; `GET /api/identity/trophies` and public profiles project verified server awards. Browser imports and solo achievement sharing still accept only solo badges.
