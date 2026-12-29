# Testing report

29 December 2026, Windows 11, Go 1.27.5, Node 20.16, MongoDB 8.0.40, Redis 8.12.2.

## Automated

| Suite | Result |
|---|---|
| Backend integration, 21 tests on real MongoDB and Redis | Pass |
| Backend unit, 8 tests | Pass |
| Frontend, 14 tests | Pass |
| `go vet`, `gofmt`, ESLint | Clean |
| `npm audit`, `govulncheck` | 0 known vulnerabilities |
| Production builds: frontend, and Go for Linux | Succeed |

| Requirement | Test |
|---|---|
| Updates reach viewers on two servers | `TestVoteReachesViewersOnEveryInstance` |
| 500 voters at once, exact counts, totals never go backwards | `TestManyVotersAtOnce` |
| One voter sends 60 votes at once, exactly one is accepted | `TestOneVoterSubmittingManyTimesAtOnce` |
| Redis counters deleted repeatedly while 400 people vote | `TestCountersSurviveRedisDataLossDuringVoting` |
| Redis connection cut, votes continue, counters catch up | `TestVotingContinuesDuringRedisOutage` |
| Crash between saving and counting a vote | `TestRestartRepairsUncountedVote` |
| Counting twice and partial rebuilds are refused | `TestTallyCountsEachVoteOnceAndRefusesPartialData` |
| Options edited while the first votes arrive | `TestEditRacingWithFirstVotes` |
| Voting rules changed while the first vote arrives | `TestRuleChangeRacingWithFirstVote` |
| Poll deleted while votes arrive | `TestDeleteRacingWithVotesLeavesNothingBehind` |
| An old snapshot cannot undo a newer poll state | `TestSlowSnapshotDoesNotReopenAClosedPoll`, `TestSlowResyncDoesNotReopenAClosedPoll` |
| Viewers coming and going | `TestViewersComingAndGoingLeakNothing` |
| Login, forged tokens, password storage | `TestAuthentication`, `TestTokenServiceRejectsForgeries` |
| Other users cannot see or manage a poll | `TestOnlyTheOwnerCanManageAPoll` |
| Broken JSON, wrong IDs, invalid votes | `TestMalformedRequests` |
| Closing, reopening and deleting, live | `TestCloseReopenAndDeleteAreLive`, `TestClosingTime` |
| Rate limits, CORS, WebSocket origin | `TestRateLimit`, `TestCrossOriginRules` |

**Do the tests catch real bugs?** I removed the check that stops double counting. Two tests failed, one of them reporting 404 votes instead of 400. With the check back, the integration suite passed five times in a row.

## From outside

A separate script started two server processes and used only HTTP, WebSockets and Redis' own `MONITOR`. All 48 checks passed.

| Check | Result |
|---|---|
| 1000 voters and 600 viewers on two servers | Every vote counted, every viewer ended on the exact result |
| Speed on one laptop, everything included | About 250 votes per second |
| Vote on one server to screen on the other | 9 ms typical, 79 ms at most |
| One server killed while 200 people voted and retried | Exactly 200 votes |
| Connection idle for 80 seconds | Stays open, still receives votes |

## In the browser

| Check | Result |
|---|---|
| Sign up, create, share, vote, live results | Works |
| Owner's page during 40 votes, no reload | Counted from 1 to 41 |
| Return to a poll after voting | Shows the vote, no second form |
| Redis stopped, 2 votes, Redis started empty | Both saved, rebuilt to exactly 43, open page stayed correct |
| API process killed and restarted | "Reconnecting", then live again with the right total |
| Poll closed, deleted, or past its closing time | Open voting page changes by itself |
| Sign-in-only poll | Login returns to the poll, then the vote works |
| Widths 320, 375, 768 and 1024 px | No sideways scrolling |

## On the live site

Checked on 29 December 2026 against the deployed app on free plans.

| Check | Result |
|---|---|
| Sign up, create a poll, vote in a second tab | Works. An empty option was refused |
| Votes from 76 more people, with 10 extra viewers | All counted. Every viewer and both browser tabs showed the exact total without a reload |
| From pressing vote to a viewer's screen | 204 ms typical, 373 ms at most (15 votes) |
| 20 simultaneous votes from one browser | 1 counted |
| Closing and reopening | The voter's tab changed by itself. A vote on the closed poll was refused |
| Connection quiet for 71 seconds | Still received the closing |
| No login, forged token, other websites | Refused |
| 25 quick logins | Blocked after 20, also with a faked `X-Forwarded-For` |
| Server log | No errors |

## Bugs found and fixed

1. **The app crashed on load in current Chrome.** An effect returned the result of `window.scrollTo`, which is now a Promise. Unit tests did not show it, the browser did.
2. **Partial counters could be marked complete** if Redis lost its data in the middle of a rebuild. Found by reading the code, then covered by a test.
3. **The header was too wide for small phones** when signed in.
4. **Cancelled requests were logged as server errors.**
5. **A mistyped `REDIS_URL` printed its password in the log.** Found in the review before publishing, now covered by a test.
6. **A vote could slip past a rule change.** If the owner made a poll sign-in-only at the moment of the first vote, both succeeded.
7. **A closed poll could look open again** when a slow snapshot arrived after the change.
8. **A tab left open for more than 24 hours got stuck** on an error in place of the login page.
9. **Deleting a poll while people voted left a few votes in the database.**
10. **`/login?next=//` crashed the page.**

## Not tested

- On the live site: waking up after a quiet period, separate rate limits for visitors on different networks, and large audiences.
- `docker-compose.yml`. The Docker image itself runs in production, and GitHub Actions runs the tests with Go's race detector.
- Safari, Firefox and physical phones. Phone sizes were emulated in Chromium.
- Screen readers.
- More than 1000 voters or 600 simultaneous viewers.
