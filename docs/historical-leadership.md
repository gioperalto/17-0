# M20 historical leadership evidence

`nfldata.ReadHistoricalLeadership(games)` builds an offline index for 2002–2025. `Lookup(season, team)` accepts historical aliases and returns the historical team identity, the played-game counts for each consecutive coaching stint, and the known controlling owner and GM or football personnel lead. `Played` preserves the per-game leadership join and final scoreboard, so downstream code can group games coached under each owner without using the player draw. Unknown owner/personnel games have zero-valued terms; no matching coach is represented by an empty name. An empty interim source means the appointment's interim status is not independently verified, not that the coach was permanent.

## Inputs and limitations

- The base is the [nflverse schedule](https://github.com/nflverse/nflverse-data/releases/download/schedules/games.csv), pinned in [Offline NFL data contracts](data-sources.md). Use the coach fields on the two sides of each completed regular-season game. The source is not a definitive record of who stood on the sideline for every game, especially for short acting appointments. Unplayed/cancelled games and postseason games never count.
- The checked-in [leadership seed](../internal/nfldata/data/leadership.csv) covers controlling ownership for every completed regular-season game side in this snapshot. Football personnel and verified interim evidence remain partial. Each row has its own source. Prefer official club media guides, announcements and contemporaneous league reports for appointment dates and titles. Encyclopedic executive directories can point to leads, but yearly ranges alone cannot resolve overlap, interim service, or a controlling interest. An announced deal, a league approval vote, and a closing can happen on different dates; prefer the transfer of control, not an announcement or a minority transaction.
- The CSV accepts inclusive season bounds and optional effective-date bounds `[from, until)` in `YYYY-MM-DD`. A blank bound does not assert a transaction date. Only provide season-wide evidence if supported for the regular season; if a role is documented only for part of a season, leave the remainder unassigned. Use one row for a controlling group or jointly controlling owners. The `personnel` role preserves the sourced title, even when it is not “General Manager.” Season summaries show only terms matched to played games, not offseason-only appointments.
- Dated `interim_coach` rows are authoritative for the games in their window, while `ScheduleCoach` retains the upstream value. For a change announced after a game, start the game-level override after that game. For example, the [Packers' announcement](https://packers.com/news/packers-announce-head-coaching-change) was on December 2, 2018, after that day's game. Leave gaps when the duration is uncertain. The seed resolves two observed discrepancies: the raw feed lists Ron Rivera for all of Carolina's 2019 season despite [Perry Fewell's December appointment](https://www.panthers.com/news/carolina-panthers-part-ways-with-head-coach-ron-rivera), and lists “Jay Rosburg” for the last two Denver games of 2022, where the club names [Jerry Rosburg](https://www.denverbroncos.com/news/broncos-name-jerry-rosburg-as-interim-head-coach).
- No runtime downloads, UI/API changes, grades, simulation adjustments, or Pro disclosure are included.

## Reproduce the real-data audit

```sh
LEADERSHIP_GAMES_CSV=/absolute/path/to/games.csv go test ./internal/nfldata -run '^TestHistoricalLeadershipAudit$' -count=1 -v
```

The test checks the schedule SHA-256, 32 teams per season, expected completed games (including the cancelled 2022 Buffalo–Cincinnati game), and sourced transitions including nine in-season ownership splits and Cleveland's 2018 coaching change. Results on that snapshot:

| Evidence | Franchise-seasons with any | Franchise-seasons with every played game | Team-game sides |
| --- | ---: | ---: | ---: |
| Head coach name (raw and enriched) | 768 / 768 | 768 / 768 | 12,446 / 12,446 |
| Controlling ownership | 768 / 768 | 768 / 768 | 12,446 / 12,446 |
| GM or titled personnel lead | 22 / 768 | 20 / 768 | 350 / 12,446 |

All three roles cover every played game in 20 franchise-seasons. There are 38 multi-coach franchise-seasons in the raw feed and 41 after corrections. Verified interim evidence covers 36 team-game sides in six franchise-seasons; 24 team-game coach names differ from the raw feed. The 2025 audit checks the [Giants' switch to Mike Kafka](https://www.giants.com/news/week-11-green-bay-packers-mike-kafka-jameis-winston-jaxson-dart-russell-wilson-graham-gano-micah-parsons) and the [Titans' switch to Mike McCoy](https://www.tennesseetitans.com/news/interim-coach-mike-mccoy-extends-plenty-of-thank-yous-after-titans-wrap-up-2025-season), preserving both raw coaches. These are evidence coverage counts, not independent verification of all upstream coaching names.

## Ownership decisions audited

Previously the ownership seed matched 31 franchise-seasons and 503 game sides. The expansion covers all 32 franchises in each season of the pinned schedule. Coverage counts distinguish assigned, sourced terms from the precision of their dates: a season boundary means all games in that regular season are supported, not that legal control changed on opening day. This is not a cap table and does not track every minority investor or family member. Where known only between dated reports, the bounds leave the interval unassigned rather than asserting a closing date.

- Buffalo's Wilson trust covers the first five games of 2014. The Bills identify October 10 as the date the Pegulas became official owners; the new investors announced in 2024 took non-controlling interests.[76][62][85]
- Jacksonville's sale agreement was signed in November 2011; the club records January 4, 2012 as the actual transfer, after the 2011 regular season. The Weavers and their partners therefore retain the entire 2011 regular season.[39]
- Miami's first Ross purchase did not transfer control: Huizenga remained managing partner after the 50% transaction in 2008. The second purchase gave Ross majority ownership before the 2009 regular season.[87][20]
- The Seahawks identify the Paul G. Allen Trust as owner and Jody Allen as trustee and chair.[63] Paul Allen's term ends at his October 15, 2018 death; the trust term starts at the [October 24 announcement naming Jody Allen executor and trustee](https://www.king5.com/article/news/local/paul-allens-sister-named-executor-of-his-estate/281-607755300), not an asserted legal transfer date.[51] October 15–23 remains unassigned: Seattle played October 14 and October 28 with no game in between.
- The Texans distinguish Cal McNair's 2018 chair/CEO role from Janice McNair's principal ownership and Cal's later succession.[18] The Texans date Bob McNair's death to November 23, 2018.[37]
- The Jets' chair and CEO duties changed during Woody Johnson's ambassadorship; that was not a sale. The 49ers' 2025 minority investment left control with the York family; the Chargers likewise identify the Spanos family's continuing control after the Gores investment.[84][58][59]
- Cleveland leaves the interval between Al Lerner's October 23 death and the October 25 report naming Randy Lerner unassigned.[53][68]
- Cleveland's 2012 sale was approved October 16 but [closed October 25](https://www.nfl.com/news/sale-of-cleveland-browns-to-jimmy-haslam-finalized-0ap1000000085361). [Haslam Sports Group identifies Dee, Jimmy and the Haslam family as the buyers](https://haslamsports.com/teams/cleveland-browns), so the Dee and Jimmy Haslam term starts at closing and continues without an inferred 2013 handoff.
- The [contemporaneous NFL report](https://web.archive.org/web/20190331192903/http:/www.nfl.com/news/story/09000d5d822f1af5/article/davis-family-will-keep-ownership-of-raiders-executive-says) says Carol and Mark Davis retained the Raiders' controlling interest after Al Davis died on October 8, 2011. The [later AP obituary on NFL.com](https://www.nfl.com/news/carol-davis-widow-of-al-davis-and-first-lady-of-raider-nation-dies-at-93) says Mark took over running the franchise while Carol retained an ownership share. The seed tracks the Davis family's controlling interest, not Mark's operational role or an allocation of shares.
- Tennessee leaves the interval between Bud Adams' October 21 death and the October 29 announcement of family control unassigned, as neither that gap nor Cleveland's 2002 gap contains a completed regular-season game for the franchise.[64][55] The [AP account](https://apnews.com/titans-minority-owner-selling-her-portion-of-the-nfl-team-3836478ff4ef4d1fbebb7f96ab24fa89) identifies Susie Adams Smith as the initial controlling owner and Tommy Smith as team president; the [club's 2017 update](https://www.tennesseetitans.com/news/update-on-titans-ownership-19149086) calls Tommy, its former president/CEO, the predecessor Amy Adams Strunk replaced in March 2015. The October 2013 announcement supports family control and names Tommy as president/CEO; given the conflicting accounts of individual control, the seed keeps the Adams family term through the 2014 season and assigns Strunk starting with the 2015 season.[55]
- Denver's Pat Bowlen Trust and Walton-Penner terms track controlling ownership, not who ran football operations. In Washington, the announcement, league vote and closing are distinct; the Harris term starts at the July 21, 2023 closing.[34][75][48]

## Sources

[18] https://houstontexans.com/news/cal-mcnair-approved-as-principal-owner-of-houston-texans
[20] https://www.nfl.com/news/majority-owner-ross-says-parcells-will-remain-with-dolphins-in--09000d5d80e3efe4
[34] https://denverbroncos.com/news/pat-bowlen-s-legacy-will-live-on
[37] https://houstontexans.com/news/texans-to-wear-red-ribbon-to-honor-mcnair-s-memory
[39] https://www.jaguars.com/news/khan-era-begins-6748337
[48] https://www.commanders.com/news/josh-harris-announces-acquisition-of-washington-commanders
[51] https://www.seahawks.com/news/statement-on-the-death-of-paul-g-allen
[53] https://www.clevelandbrowns.com/news/the-day-the-browns-rallied-from-18-points-down-to-beat-the-jets-15840474
[55] https://www.tennesseetitans.com/news/adams-family-names-son-in-law-titans-president-ceo-11674355
[58] https://www.49ers.com/news/san-francisco-49ers-announce-new-owner-partners
[59] https://www.chargers.com/news/joint-statement-on-nfls-approval-of-tom-gores-as-los-angeles-chargers-limited-partner
[62] https://buffalobills.com/photos/2014-photos-of-the-year-14703963
[63] https://www.seahawks.com/news/seahawks-in-good-hands-under-leadership-of-jody-allen
[64] https://www.tennesseetitans.com/news/titans-owner-k-s-bud-adams-jr-passes-away-11586605
[68] https://www.sportsbusinessjournal.com/Daily/Issues/2002/10/25/Franchises/Amatter-Of-Trust-Randy-Lerner-Named-Browns-Owner-Chair
[75] https://www.nfl.com/news/with-denver-broncos-sale-approved-by-nfl-owners-franchise-begins-new-era-amid-so
[76] https://buffalonews.com/2014/03/25/whats-next-for-the-bills-for-now-the-team-will-be-controlled-by-a-trust
[84] https://www.newyorkjets.com/news/president-trump-intends-to-nominate-woody-johnson-to-ambassador-positio-18989999
[85] https://buffalobills.com/news/buffalo-bills-welcome-10-new-limited-partners-to-ownership-group
[87] https://www.nfl.com/news/nfl-owners-unanimously-approve-50-percent-sale-of-dolphins-09000d5d8078021f
