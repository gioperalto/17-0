# 17-0 scoring contract

This contract defines candidate selection and ranking. The roster-to-record projection is a separate milestone.

## Weekly fantasy points

- **Offense (half-PPR):** 0.04 per passing yard, 4 per passing TD, −2 per interception thrown; 0.1 per rushing or receiving yard, 6 per rushing or receiving TD, 0.5 per reception. Award 2 per passing, rushing, or receiving two-point conversion credited to that player; subtract 2 per lost sack, rushing, or receiving fumble.
- **K:** 3 for a made field goal under 40 yards, 4 from 40–49, 5 from 50+; 1 per made extra point and −1 per non-made field goal or extra point, including blocks. Require the made field-goal distances to score a game; miss distances are not needed.
- **D/ST:** 1 per sack, 2 per interception, opponent fumble recovery, or safety, and 6 per defensive or special-teams touchdown. Attribute touchdowns once to the scoring team. Add an opponent scoreboard-points bonus: 0 points → +10, 1–6 → +7, 7–13 → +4, 14–20 → +1, 21–27 → 0, 28–34 → −1, 35+ → −4. Scoreboard points include scores against any unit. A missing defensive box or unverified play-by-play TD count makes that game unscored, not a zero.

## Season summaries and ranking

1. Use completed regular-season games and keep each player’s franchise-season stint separate. Average, floor, and ceiling are the arithmetic mean and the 25th/75th percentiles of scored weekly observations. Interpolate percentiles linearly between sorted observations using index `p × (n−1)`; display the unadjusted values and the number of games scored. Missing evidence is excluded rather than scored zero.
2. For ranking only, stabilize each statistic with a four-game prior at the matching season/position median for that statistic: `(games × stint statistic + 4 × median) / (games + 4)`. Use stints with at least three scored games as the comparison population. A stint with one or two scored games is a labeled fallback, ordered behind qualified candidates within its team/role; never invent a candidate when there is no scored evidence. If a comparison population cannot be established, flag the gap in the catalog audit and keep any scored candidates as unranked fallbacks.
3. Convert adjusted statistics to same-season, same-position percentile ranks. Use the midpoint of the ranks in tied groups, and use 50 for a one-member population. Combine component percentiles as **70% average, 20% floor, 10% ceiling**. Overall rank compares franchise-season stints across eras within a position; it never compares positions by raw fantasy points. Use composite score descending, then average percentile descending, then scored-game count descending, then stable franchise, season, and player ID in ascending order as deterministic tie-breakers. Both WR slots use the same WR ranking.
4. Show corroborated injury-report evidence separately where available; it is not a ranking weight. Missing reports, conflicting reports, and missing stat rows are not evidence of inactivity or good health. See [data sources](data-sources.md#availability-evidence).
