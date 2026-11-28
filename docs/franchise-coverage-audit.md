# Franchise coverage refresh

## Why it looked incomplete

The checksum-pinned 2002–2025 schedule has 768 franchise-seasons and 12,446 completed regular-season team-game sides. Every side had a controlling owner and a coach name before this refresh. The two real gaps were missing personnel tenures and a schedule that sometimes carried the outgoing coach through a replacement's entire stint. The browser rendered personnel gaps as “Unverified” and repeated “(estimate)” next to model scores, conflating missing facts with limited prior-game evidence.

| Evidence | Before | After |
| --- | ---: | ---: |
| Personnel, any game | 316 / 768 | 768 / 768 |
| Personnel, every played game | 312 / 768 | 759 / 768 |
| Unassigned personnel game sides | 7,332 | 53 |
| Sourced interim/acting coaching sides | 36 | 323 |
| Coach names corrected versus raw feed | 24 | 87 |

## Evidence decisions

- Buffalo’s club history supplies five older leads, including Russ Brandon as chief operating officer, not GM. Buddy Nix took over December 31, 2009, before Buffalo’s January 3 season finale.[42]
- The Tennessee media guide anchors older GM terms; the December 6, 2022 club announcement documents the handoff from Jon Robinson to personnel VP Ryan Cowden. Arizona explicitly named Quentin Harris and Adrian Wilson co-interim GMs. We represent both together, rather than arbitrarily choosing one.[37][40][22]
- Seattle’s 2002–2009 evidence spans Mike Holmgren, Bob Ferguson, Tim Ruskell and interim GM Ruston Webster; the December 3, 2009 Ruskell/Webster handoff splits 11 and five played games.[19][53] Kansas City’s December 2008 resignation announcement explicitly says Carl Peterson would serve through the end of the season; the announcement is not a midseason handoff.[60]
- Denver’s 2011 contemporaneous media guide lists John Elway as executive VP of football operations and Brian Xanders as GM. The later executive history identifies Elway as the top executive from that season; use his 2011 title, not the later combined title.[31][36]
- Detroit’s final five personnel games in 2020 stay unassigned: the club described a five-person cooperative, not a single interim GM. The 2015 Eagles' final personnel game stays unassigned after Chip Kelly was dismissed and the club announced a shared approach.[64][65]
- A dated league-wide interim list provides evidence when it agrees with the pinned schedule. Club or league reports support the conflicting labels and separate temporary stints. For example, the Jets and Saints announcements substantiate overrides for Jeff Ulbrich and Darren Rizzi.[15][14] Detroit’s December 2020 report confirms Robert Prince acted for one game during Darrell Bevell’s interim stint.[13] This sweep is not a census of every short absence or sideline substitution.[1]

Miami identifies Chris Grier as its GM for 2016–2018, even though he reported to football operations EVP Mike Tannenbaum until the 2018 season ended. The named role here is GM, not the ultimate decision-maker. [Club announcement](https://www.miamidolphins.com/news/miami-dolphins-announce-general-manager-chris-grier-to-oversee-football-operatio); [AP reporting on the original appointment](https://www.foxsports.com/stories/nfl/dolphins-finalize-hiring-of-chris-grier-as-general-manager).

Washington’s 2002 records document Joe Mendes as the football operations lead before Cerrato took over personnel. In 2005, Charley Armey was the Rams’ titled GM while Mike Martz was on leave; this does not assert interim coach Joe Vitt inherited personnel authority. Both sources are in the tenure CSV.

For the 2015 Miami finale, Dennis Hickey had already departed and Chris Grier had not yet been appointed. NFL reporting identifies Mike Tannenbaum as the football operations executive through whom personnel decisions ran; the tenure records his actual title, not an interim GM title.

## Ratings and remaining gaps

The UI shows one game-ratings note, with the affected components named where evidence is thin. The existing API flags stay intact. Ownership and Coaching require prior games on the same franchise under the matched tenure, looking back up to three seasons. A short sample is pulled toward 50; no match is 50. The flag means at least one played side has fewer than 16 matched prior games. A known incoming coach or owner can therefore still have limited data. Personnel is displayed independently and is not a score input.

The rerun leaves 67 Ownership flags and increases Coaching flags from 227 to 234. The corrections split previously conflated appointments; 25 Coaching rating inputs change, while all Ownership ratings, ownership terms, and opponent rows are unchanged. No formula, threshold, API shape, or Pro disclosure rule changed.

The follow-up adds 69 cited tenure rows across 171 franchise-seasons. Row-level sources are linked in the personnel CSV. Every season has a named personnel assignment; 9 are partial. The remaining 53 sides are ATL 2003 (1), 2020 (11); CAR 2020 (2); CLE 2004 (5), 2009 (8); DET 2020 (5); LV 2011 (12); NO 2012 (8); PHI 2015 (1). These are games without a verified individual lead, not missing seasons or evidence that no decisions were made.

The draft view now explains five documented shared arrangements (Raiders 2011, Saints 2012, Eagles 2015, Falcons 2020 and Lions 2020) covering 37 of the 53 sides without a named lead. These do not count as individual assignments. The other four intervals (Atlanta 2003, Cleveland 2004 and 2009, and Carolina 2020) show dated departures, interim coaching or the GM search, and the eventual hire. All 53 sides have context; the notes do not assert who exercised unreported duties. Source links and exact stint boundaries are in `cmd/17-0/game_staffing.go`.

Reproduce using the checksum-pinned schedule and standings in [season-context.md](season-context.md) and run `TestHistoricalLeadershipAudit`, `TestHistoricalLeadershipProjectionAudit`, `TestHistoricalRatedSeasonContextArtifact`, and `TestBundledRatedSeasonContextLoad`. The last test opens the shipped artifact with its trusted digest and the actual release catalog's playable keys.

## Sources

[1] https://profootballrumors.com/2025/10/the-nfls-interim-coaches-since-2000
[13] https://www.detroitlions.com/news/lions-shuffle-coaching-staff-ahead-of-saturday-s-game-bevell-prince-ryan
[14] https://www.neworleanssaints.com/news/dennis-allen-saints-head-coach-relieved-of-duties-darren-rizzi-interim-head-coach-november-4-2024
[15] https://www.newyorkjets.com/news/jeff-ulbrich-interim-jets-interim-head-coach-10-08-2024
[19] https://archive.seattletimes.com/archive/20030211/hawk11/seahawks-bring-gm-ferguson-back-home
[22] https://azcardinals.com/news/quentin-harris-talks-about-added-responsibility-with-steve-keim-leave
[31] https://media.denverbroncos.com/wp-content/uploads/2019/01/2011_Broncos_Media_Guide.pdf
[36] https://static.clubs.nfl.com/image/upload/saints/itrzqkq7s2rrjuatvdbi.pdf
[37] https://static.clubs.nfl.com/image/upload/v1770241807/titans/lhaqbsmgxshjfwmqhtvs.pdf
[40] https://tennesseetitans.com/news/titans-part-ways-with-gm-jon-robinson
[42] https://www.buffalobills.com/news/a-history-of-bills-general-managers-10160193
[53] https://www.nfl.com/news/ruskell-done-running-seahawks-so-will-team-turn-to-holmgren-09000d5d814ad94c
[60] https://www.nfl.com/news/chiefs-gm-peterson-resigns-will-finish-season-with-team-09000d5d80d59f85
[64] https://detroitlions.com/news/key-questions-what-changes-did-defense-make-in-second-half-vs-bears
[65] https://www.philadelphiaeagles.com/news/who-will-be-the-eagles-next-head-coach-16609057