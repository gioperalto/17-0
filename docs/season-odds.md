# Season odds calibration

The healthy elite reference has a 95 mean player rating, six division games against opponents at −4 points/game, eleven neutral-strength opponents, and eight home, eight away, and one neutral site. Raw ownership and coaching both at 20, 50, or 80 define the weak, average, and top organization anchors. These are game design targets, not real-NFL predictions or guarantees for any draft.

| Organization | 17–0 | Exactly 16–1 | Exactly 15–2 |
|---|---:|---:|---:|
| Weak | 1.0% | 11.5% | 10.4% |
| Average | 4.0% | 30.8% | 18.7% |
| Top | 10.0% | 50.0% | 19.8% |

Base matchup odds retain roster quality, site, opponent point differential per game, and role-specific absence costs. The organization input weights coaching five times as heavily as ownership. Finish weights favor strong seasons: 4.1223 for zero losses, 6.6176 for one loss, 1.8 for two losses, and 1 otherwise. Before each game the simulator calculates the remaining finish value of a win or loss from healthy matchup probabilities. It applies their ratio to the current matchup odds, including current injuries. It never preselects a season record. Injuries still use the same onset and duration model, and causal replay holds the actual entering record and outcome draw fixed.

On the same 16,384 randomly drafted seasons, exact 15–2 finishes rose from 149 to 284; 16–1 from 46 to 237; 17–0 from 3 to 15. That sample describes random drafts under the pinned historical context, not the healthy elite reference slate. Existing public scorecards are unaffected; rerunning a season on a different model version can change its outcome.
