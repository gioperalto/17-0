# Franchise, schedule, and draft modes

## Confirmed scope

- **Franchise** is the club the roster represents in the season simulation. It is a separate franchise/year pair from the **Player Draw**, whose team/year supplies the draft candidates each round. The franchise pair determines the season-era division and schedule; changing it never changes the active player draw or auto-pick rules.
- Group the four reroll controls under **Franchise** (team, year) and **Player Draw** (team, year). Each button can be used once per draft and changes only its labeled axis. If there is no eligible alternative, keep the current draw and do not spend the reroll. Player Draw rerolls that haven't been used remain available in later rounds.
- **Standard:** Before locking a slot, show team-year candidate previews such as notable players, historical averages, and ratings. **Pro:** Before locking a slot, show only the player draw's team and year; do not include player previews in the Pro response. Both modes still auto-select the highest-ranked eligible player for the chosen slot and disallow duplicate players across eras.
- Generate 17 played games, excluding the bye. Three divisional rivals play the user's team twice apiece, once home and once away; same-year opponent strength must affect game difficulty and the simulated record. Neither the draft draw nor the owner by themselves determine opponent strength.
- Key historical identity by stable franchise and season; attach season-specific name, conference, division and sourced ownership context. Ownership is not assumed to be a gameplay modifier. Do not invent an owner when the record is incomplete.

## Scheduling default to approve

Use the modern NFL opponent formula as the game rule, not a claim of replaying the historical calendar: 6 divisional games, 4 against a rotating same-conference division, 4 against a rotating opposite-conference division, 2 same-conference same-place games, and 1 opposite-conference same-place game.[1] Generate the game order separately; keep schedules reproducible and use prior-season standings for same-place matchups or document a deterministic fallback when historical divisions or prior standings do not line up.

The four-team division alignment started in 2002.[2] Both independent draws use the same pool of cataloged franchise-seasons starting in 2002. The earlier catalog seasons remain available for offline historical audits, not gameplay.

Both Franchise rerolls lock as soon as the first roster pick succeeds. In M19, show **“Want a different franchise? Reroll before your first pick. Your franchise locks when you fill your first roster slot.”** next to the Franchise controls before any pick. Afterward, keep those controls visible but disabled and label the franchise **“Locked after your first pick.”** Distinguish used Player Draw rerolls from unused ones.

Suggested Pro reveal: reveal the selected player after locking the slot but never expose the unpicked pool. Confirm Pro reveal timing and whether ownership is context only before downstream implementation.

## Sources

[1] https://operations.nfl.com/updates/the-game/2025-opponents-determined — 2025 Opponents Determined
[2] https://static.clubs.nfl.com/image/upload/saints/drvelgt4g5cpan63lfls.pdf — 2002 New Orleans Saints Record & Fact Book
