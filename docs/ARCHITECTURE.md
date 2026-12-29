# Architecture

```mermaid
flowchart LR
    subgraph Browsers
        O[Owner]
        P[Voters and viewers]
    end
    subgraph Go["Go servers (any number)"]
        G[Gin routes and middleware] --> H[Handlers] --> S[Services]
        S --> RP[Repository]
        S --> RD[Redis package]
        HB[WebSocket hub]
    end
    O -- REST --> G
    P -- REST --> G
    HB == WebSocket ==> O
    HB == WebSocket ==> P
    RP --> M[(MongoDB)]
    RD -- "counters, presence, limits" --> R[(Redis)]
    R == "Pub/Sub" ==> HB
```

Dependencies point one way: handlers → services → repository and redis. Services state what they need as small interfaces, and `app/app.go` plugs in the real parts.

## Redis

| Key | Type | Purpose | Lifetime |
|---|---|---|---|
| `livepoll:poll:<id>:tally` | Hash | Counters and counted-vote markers | 7 days after the last vote |
| `livepoll:poll:<id>:viewers` | Sorted set | Connected viewers, scored by expiry time | 2 minutes, refreshed every 20 s |
| `livepoll:poll:<id>:events` | Pub/Sub channel | Results, poll changes, presence | Not stored |
| `livepoll:rate:<name>:<ip>` | String | Requests in this minute | 1 minute |

The tally hash:

| Field | Meaning |
|---|---|
| `ready` | Every saved vote has been applied |
| `total` | Number of voters |
| `o:<option>` | Votes for one option |
| `v:<vote>` | This vote is already counted |

Counts and markers share one key, so Redis can only lose them together. In separate keys, losing just the markers would make a rebuild count everything twice.

### Keeping counters correct

| What goes wrong | How it is noticed | Repair |
|---|---|---|
| Redis restarted or evicted the key | `ready` is missing | Rebuild before use |
| Redis failed while counting | The command returns an error | Poll is marked and retried every 3 s |
| Server died between saving and counting | Total is lower than MongoDB's | Checked on first use, then every minute |
| Redis lost data during a rebuild | Fewer votes than were loaded | `ready` is refused, rebuild starts over |

Every repair is the same action: apply all saved votes again. That is safe at any moment, because a vote that is already marked is skipped.

## WebSocket hub

- One room per watched poll. A server subscribes to a poll's channel when its first viewer arrives, and unsubscribes when the last one leaves.
- **Merging:** each room sends at most every 100 ms. Events are full snapshots, so only the newest matters. A single vote after a pause goes out at once.
- **Missed events:** Pub/Sub does not store messages. Whenever Redis confirms a subscription, including after a reconnect, the hub sends fresh state.
- **Joining:** a viewer enters the room before its snapshot is read, so a vote in between is not lost.
- **Slow viewers:** a full send buffer means disconnection. The browser reconnects and gets current state.
- **Order:** votes are never removed, so hub and browser ignore results with a lower total. Polls carry a `revision` that grows with every change by the owner, so a snapshot that loaded slowly cannot reopen a poll that was just closed.

## When something is down

| Down | Effect |
|---|---|
| Redis | Votes are saved. Results come from MongoDB. Viewers on the same server stay live, those on other servers catch up afterwards. Rate limits pause |
| MongoDB | Voting stops with an error, because a vote that cannot be saved must not be confirmed |
| One Go server | Browsers reconnect with growing, random delays |

## Security

- Passwords are hashed with bcrypt. Login gives the same answer, in similar time, for an unknown email and a wrong password.
- Login tokens: fixed algorithm, required expiry, checked issuer.
- Ownership is part of the MongoDB query. Another user's poll returns 404, which does not reveal that it exists.
- JSON with unknown fields or extra data is refused. Input is decoded into typed structs, so MongoDB operators cannot be injected.
- Stored voter keys are keyed hashes that differ per poll, so votes cannot be linked across polls.
- The WebSocket checks `Origin` itself, because browsers do not apply CORS there.
- Logs contain routes and status codes, never bodies, tokens or passwords.
