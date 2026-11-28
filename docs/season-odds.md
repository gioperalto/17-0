# Season odds calibration

The healthy elite reference has a 95 mean player rating, six division games against opponents at −4 points/game, eleven neutral-strength opponents, and eight home, eight away, and one neutral site. Raw ownership and coaching both at 20, 50, or 80 define the weak, average, and top organization anchors. These are game design targets, not real-NFL predictions or guarantees for any draft.

| Organization | 17–0 | Exactly 16–1 | Exactly 15–2 |
|---|---:|---:|---:|
| Weak | 1.4% | 14.9% | 12.4% |
| Average | 5.0% | 35.1% | 19.6% |
| Top | 11.4% | 52.6% | 19.1% |

Base matchup odds retain roster quality, site, opponent point differential per game, and role-specific absence costs. The organization input weights coaching five times as heavily as ownership. Finish weights favor strong seasons: 4.1223 for zero losses, 6.6176 for one loss, 1.8 for two losses, and 1 otherwise. Before each game the simulator calculates the remaining finish value of a win or loss from healthy matchup probabilities. It applies their ratio to the current matchup odds, including current injuries. It never preselects a season record. Injuries still use the same onset and duration model, and causal replay holds the actual entering record and outcome draw fixed.

## Game changers and weak slots

Raw player ratings of **95+** earn the dark green tier and a separate matchup bonus. That bonus starts at 0.012 log odds at 95 and rises by 0.018 per rating point above 95. A player who misses a game no longer contributes their elite bonus to that game. The usual roster average and role-based injury costs still apply.

A **QB, D/ST, or kicker** below 65 reduces matchup log odds by 0.012, 0.008, or 0.006 per point below 65, respectively. These penalties stack; a weak kicker alone does not count as much as a weak QB. The cutoffs and weights are game balance settings, not estimates of NFL performance. Opponent strength, venues, organization weighting, and injury frequency are unchanged.

In a replay of the same 65,536 randomly drafted seasons with the pinned historical context and identical seeds, finishes with at most four wins increased from 613 (0.9%) to 3,786 (5.8%). Among the 9,083 drafts with all three critical slots below 65, these finishes increased from 246 (2.7%) to 1,788 (19.7%). Perfect finishes were 52 before and 55 after. This cohort is not a prediction for strategic drafting. Existing public scorecards are unaffected; rerunning a season on a different model version can change its outcome.
