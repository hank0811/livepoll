# API

Base path `/api/v1`. Requests and responses are JSON.

| Header | Used for |
|---|---|
| `Authorization: Bearer <token>` | Signed-in requests |
| `X-Voter-Token: <token>` | Voting without an account |

## Errors

```json
{ "error": { "code": "VALIDATION_FAILED", "message": "Check the highlighted fields.", "fields": { "options.1": "This option is already in the list." } } }
```

`fields` appears only for validation errors.

| Status | Codes |
|---|---|
| 400 | `INVALID_JSON`, `VOTER_REQUIRED` |
| 401 | `UNAUTHORIZED`, `INVALID_CREDENTIALS`, `LOGIN_REQUIRED` |
| 404 | `NOT_FOUND` (also for polls that belong to someone else) |
| 405 | `METHOD_NOT_ALLOWED` |
| 409 | `EMAIL_TAKEN`, `ALREADY_VOTED`, `POLL_CLOSED`, `OPTIONS_LOCKED` |
| 413 | `BODY_TOO_LARGE` (over 16 KB) |
| 422 | `VALIDATION_FAILED` |
| 429 | `RATE_LIMITED`, with a `Retry-After` header |
| 500 | `INTERNAL` |

## Accounts

| Request | Body | Response |
|---|---|---|
| `POST /auth/signup` | `name`, `email`, `password` (8–72) | 201 `{token, expiresAt, user}` |
| `POST /auth/login` | `email`, `password` | 200 `{token, expiresAt, user}` |
| `GET /auth/me` | | 200 `{user}` |

## Managing polls (login required)

| Request | Purpose | Response |
|---|---|---|
| `GET /polls?page=1&pageSize=12` | Your polls, newest first | 200 `{items, total, page, pageSize}` |
| `POST /polls` | Create | 201 `{poll, results}` |
| `GET /polls/:id` | One poll | 200 `{poll, results}` |
| `PUT /polls/:id` | Replace the editable fields | 200 `{poll, results}` |
| `POST /polls/:id/close` | Stop voting | 200 `{poll, results}` |
| `POST /polls/:id/reopen` | Allow voting again | 200 `{poll, results}` |
| `DELETE /polls/:id` | Delete the poll and its votes | 204 |

Body for `POST` and `PUT`:

```json
{
  "question": "Which topic next?",
  "description": "Optional",
  "options": [{ "text": "Go" }, { "text": "Redis" }],
  "allowMultiple": false,
  "requireLogin": false,
  "closesAt": "2027-01-15T10:30:00Z"
}
```

- Question 5–200 characters, description up to 500, 2–10 different options of up to 100.
- `closesAt` is `null` or between one minute and one year ahead.
- In `PUT`, send the `id` of options you keep. Once voting has started, options and voting rules cannot change.

## Voting (public)

| Request | Purpose | Response |
|---|---|---|
| `POST /public/voters` | Get a signed voter token | 201 `{voterToken}` |
| `GET /public/polls/:slug` | Poll, results and your own vote | 200 `{poll, results, myVote}` |
| `POST /public/polls/:slug/votes` | Vote with `{"optionIds": ["..."]}` | 201 `{poll, results, myVote}` |

`results` looks like this. `totalVotes` counts voters, so multiple-choice counts can add up to more.

```json
{ "pollId": "...", "counts": { "1c029f344aa0": 3, "bc98d7022ad7": 1 }, "totalVotes": 4 }
```

## Live updates

Connect to `/ws/polls/:slug` (no `/api/v1`). The server sends the full state first, then an event for each change. Clients send nothing.

| Event | Content |
|---|---|
| `{"type":"poll","poll":{...}}` | The poll was edited, closed or reopened |
| `{"type":"results","results":{...}}` | New totals |
| `{"type":"presence","viewers":12}` | People watching |
| `{"type":"deleted"}` | The poll is gone |

Add `?observer=1` to watch without being counted as a viewer. Browsers must connect from an address in `ALLOWED_ORIGINS`.

## Health

- `GET /healthz`: the process is running.
- `GET /readyz`: `ok`, `degraded` (Redis down, voting still works) or `unavailable` (MongoDB down, status 503).
