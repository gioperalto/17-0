# Season simulation: injury and recap brief

## Confirmed direction

- The roster rating remains 70% average, 20% floor, and 10% ceiling. Historical injury evidence affects simulated availability, not the draft rank or roster rating. Do not look up active injury status.
- Simulate the 17 games in order. An injury can change which games a player contributes to and can change the projected record. It should not be flavor text added after the outcome is calculated.
- Build the recap from the actual simulated game and injury events. Clearly label it as fiction, not an incident that happened to the real player. The wording must respect the timeline: a team that won Game 7 was 7–0 entering Game 8.
- Surface the strongest genuine turning point: a first loss after an unbeaten start, a key absence, a return, or a streak. Do not force an injury onto every roster or suggest that an injury cost a win merely because it preceded one.

## Calibration proposal for M20 approval

Use historical report evidence for the selected player-season when it is sufficient and shrink sparse evidence toward a position-level baseline. A report is not proof of a missed game, and missing reports are not proof of good health. For sparse or unavailable history, use the baseline rather than zero risk. Tune simulated onset and missed-game duration separately, and validate the resulting season-level event rates before launch. Retain only the derived calibration inputs in the catalog, not raw weekly injury reports.

With the same roster, catalog version, model version, and seed, the game log and recap should be reproducible. For causal wording, replay the affected game using the same draw without the absence; only say the injury cost the win if that modeled comparison flips the result. Otherwise report the events without attributing the loss. A shared summary can include a short turning point if it fits, without storing the draft or result server-side.
