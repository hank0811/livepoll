# Testing report

29 December 2026, Windows 11, Go 1.27.5, Node 20.16, MongoDB 8.0.40, Redis 8.12.2.

## Automated

| Suite | Result |
|---|---|
| Backend integration, 18 tests on real MongoDB and Redis | Pass |
| Backend unit, 6 tests | Pass |
| Frontend, 9 tests | Pass |
| `go vet`, `gofmt`, ESLint | Clean |
| `npm audit` | 0 vulnerabilities |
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
| Login, forged tokens, password storage | `TestAuthentication`, `TestTokenServiceRejectsForgeries` |
| Other users cannot see or manage a poll | `TestOnlyTheOwnerCanManageAPoll` |
| Broken JSON, wrong IDs, invalid votes | `TestMalformedRequests` |
| Closing, reopening and deleting, live | `TestCloseReopenAndDeleteAreLive`, `TestClosingTime` |
| Rate limits, CORS, WebSocket origin | `TestRateLimit`, `TestCrossOriginRules` |

**Do the tests catch real bugs?** I removed the check that stops double counting. Two tests failed, one of them reporting 404 votes instead of 400. With the check back, the integration suite passed five times in a row.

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

## Bugs found and fixed

1. **The app crashed on load in current Chrome.** An effect returned the result of `window.scrollTo`, which is now a Promise. Unit tests did not show it, the browser did.
2. **Partial counters could be marked complete** if Redis lost its data in the middle of a rebuild. Found by reading the code, then covered by a test.
3. **The header was too wide for small phones** when signed in.
4. **Cancelled requests were logged as server errors.**
5. **A mistyped `REDIS_URL` printed its password in the log.** Found in the review before publishing, now covered by a test.

## Not tested

- **Any deployed version.** Everything above ran on one computer.
- The Docker image, `docker-compose.yml` and the GitHub Actions workflow. Docker was not available.
- Go's race detector, which needs a C compiler here. The workflow runs it.
- Safari, Firefox and physical phones. Phone sizes were emulated in Chromium.
- Screen readers.
- More than 500 voters, or many simultaneous viewers.
