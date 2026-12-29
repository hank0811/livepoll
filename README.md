# LivePoll

Create a poll, share the link, and watch the results change as people vote. Nobody has to refresh.

**Live app:** https://livepoll-web.onrender.com (free hosting: after a quiet period, the first visit can take about a minute)

## What it does

- **Polls:** sign up, write a question with 2–10 options, get a link and a QR code.
- **Voting without an account:** one vote per browser, enforced by the server.
- **Live results:** every open page updates over a WebSocket, on any number of servers.
- **Management:** edit, close, reopen or delete your own polls. Viewers see changes live.

Extras, and why they are here:

| Extra | Reason |
|---|---|
| QR code and full-screen results | Polls are mostly run in a room, with a projector |
| Sign-in-only polls | One vote per account, for when one per browser is not strict enough |
| Multiple choice | Common need. Percentages are based on voters, not ticks |
| Closing time | The poll ends by itself, on the server and on every screen |
| "Watching" count | Shows the presenter that people have joined. The owner is not counted |

## Stack

| Layer | Technology | Its job |
|---|---|---|
| Frontend | React 19, Vite, React Router | Pages, forms, live updates |
| Backend | Go, Gin, gorilla/websocket | REST API, validation, login, WebSocket connections |
| Database | MongoDB | Permanent users, polls and votes. A unique index blocks duplicate votes |
| Realtime | Redis | Vote counters, Pub/Sub between servers, viewer presence, rate limits |

## How a vote travels

```mermaid
sequenceDiagram
    participant V as Voter
    participant A as Go server A
    participant M as MongoDB
    participant R as Redis
    participant B as Go server B
    participant W as Viewers
    V->>A: POST /votes
    A->>A: Validate poll, voter and options
    A->>M: Insert vote (unique index)
    A->>R: Lua script: count once and publish
    R-->>A: New totals
    A-->>V: 201 with results
    R-->>A: Pub/Sub event
    R-->>B: Pub/Sub event
    A-->>W: WebSocket push
    B-->>W: WebSocket push
```

More in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Run it locally

You need Go 1.27+, Node 20+, and MongoDB and Redis. If you have Docker, `docker compose up -d` starts both databases.

**Backend**, from `backend/`:

```bash
cp .env.example .env     # then set JWT_SECRET and VOTER_SECRET
go run ./cmd/server      # http://localhost:8080
```

Generate each secret with `openssl rand -hex 32`. The server refuses to start if one is missing, short, or the same as the other.

**Frontend**, from `frontend/`:

```bash
npm install
npm run dev              # http://localhost:5173
```

**See it move.** Open a poll's results page, then send 40 votes from separate voters:

```bash
node scripts/simulate-votes.mjs <poll slug> 40
```

### Tests

```bash
cd backend  && go test ./...          # needs MongoDB and Redis running
cd backend  && go test -short ./...   # unit tests only
cd frontend && npm test && npm run lint
```

What was tested, and what was not, is in [docs/TESTING_REPORT.md](docs/TESTING_REPORT.md).

## Environment variables

**Backend** (`backend/.env`)

| Name | Required | Meaning |
|---|---|---|
| `MONGODB_URI` | yes | MongoDB connection string |
| `REDIS_URL` | yes | `redis://` or `rediss://` URL |
| `JWT_SECRET` | yes | Signs login tokens, at least 32 characters |
| `VOTER_SECRET` | yes | Signs voter tokens, at least 32 characters. Changing it lets everyone vote again |
| `ALLOWED_ORIGINS` | yes | Frontend addresses, comma separated |
| `APP_ENV` | no | `production` turns off Gin's debug output |
| `PORT` | no | Default `8080` |
| `MONGODB_DATABASE`, `REDIS_PREFIX` | no | Default `livepoll` |
| `JWT_TTL_HOURS` | no | Default `24` |
| `TRUSTED_PLATFORM_HEADER` | no | Header holding the real client IP on your host |
| `VOTE_LIMIT_PER_MINUTE` | no | Per IP address, default `300` |
| `AUTH_LIMIT_PER_MINUTE` | no | Per IP address, default `20` |

**Frontend** (`frontend/.env`): `VITE_API_URL`, the API address. Default `http://localhost:8080`.

## Folders

```
backend/
  cmd/server/    Start-up and graceful shutdown
  app/           Connects all the parts. Used by main and by the tests
  config/        Environment variables and their checks
  routes/        URLs, CORS, middleware order
  middleware/    Login check, rate limit, logging, body limit
  handlers/      HTTP in and out, nothing else
  services/      Business rules
  repository/    All MongoDB access
  redis/         All Redis access: tally, events, presence, rate limit
  websocket/     Connections grouped by poll
  models/        Data types and errors
  tests/         Integration tests against real databases
frontend/src/
  api/           Requests and saved tokens
  context/       Who is logged in
  hooks/         useLivePoll and other shared behaviour
  components/    Reusable interface parts
  pages/         One file per page
```

## Database

| Collection | Main fields | Indexes |
|---|---|---|
| `users` | name, email, passwordHash | unique `email` |
| `polls` | slug, ownerId, question, options[], status, votingStarted, closesAt | unique `slug`; `ownerId + createdAt` |
| `votes` | pollId, voterKey, optionIds[] | unique `pollId + voterKey` |

Options live inside the poll because they are always read together and there are at most ten. Votes have their own collection because they grow without limit.

## Key decisions

**MongoDB is the truth, Redis is a fast copy.** A vote is saved in MongoDB first. If Redis is wiped, its counters are rebuilt from the saved votes. If Redis is down, voting still works.

**Each vote is counted exactly once.** The hard case is rebuilding counters while new votes arrive: a vote could be counted by both. Redis therefore keeps a marker per vote, and a Lua script raises the counters only when the marker is new. Repeating a vote does nothing, so rebuilds need no locks. The price is about 69 bytes per vote.

**The database stops duplicates, not the code.** "Check, then insert" fails when two requests arrive together. A unique index cannot.

**Anonymous voters get a signed token.** Nobody can invent voter identities, but clearing browser storage or using another browser does give a new one. Blocking by IP address would be worse, because a classroom often shares one. Polls that need certainty can require sign-in.

**Options lock at the first vote.** Otherwise an owner could change what earlier votes meant. An atomic update settles the race between an edit and the first vote.

**Events carry full totals, not "+1".** A missed message is fixed by the next one, a reconnect only needs the latest, and bursts can be merged. In testing, 500 votes reached each viewer in 11–12 messages.

**Login token in `localStorage`.** The frontend and API are on different sites, where browsers increasingly block cookies. The cost is that a cross-site scripting bug could read the token. React escapes all output, and tokens last 24 hours.

## Known limits

- One vote per browser is not one vote per person, and a script can pose as many browsers (`simulate-votes.mjs` does). Rate limits only slow that down. Use sign-in-only polls when it matters.
- No password reset or email verification.
- Logging out removes the token from the browser. The token itself stays valid until it expires.
- The number of WebSocket connections per visitor is not limited.
- On free hosting the API sleeps after 15 idle minutes, and the first visit then takes about a minute.

## More

[API](docs/API.md) · [Architecture](docs/ARCHITECTURE.md) · [Deployment](docs/DEPLOYMENT.md) · [Testing report](docs/TESTING_REPORT.md)
