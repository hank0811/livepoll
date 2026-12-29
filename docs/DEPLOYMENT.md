# Deployment

> Status: live since 29 December 2026. Site: https://livepoll-web.onrender.com, API: https://livepoll-api-r5o1.onrender.com

Limits below were checked on 29 December 2026.

| Part | Host | Free plan limits |
|---|---|---|
| React site | [Render static site](https://render.com/docs/free) | Always on |
| Go API | [Render web service](https://render.com/docs/free) | 0.1 CPU, 512 MB. Sleeps after 15 idle minutes, about a minute to wake |
| Redis | [Render Key Value](https://render.com/docs/free) | 25 MB, 50 connections, loses data on restart |
| MongoDB | [Atlas Free](https://www.mongodb.com/docs/atlas/reference/free-shared-limitations/) | 0.5 GB, 500 connections, 100 operations per second, pauses after 30 unused days |

Losing Redis data is fine, because counters are rebuilt from MongoDB. The 100 operations per second is the real ceiling: a vote takes a few, so expect bursts of a few dozen votes per second. While reviewers have the link, Render's paid instance (listed at $7 a month) removes the sleep.

## 1. MongoDB Atlas

1. Create a free cluster, in Singapore if offered.
2. **Database Access:** add a user with a generated password and the specific privilege `readWrite` on the database `livepoll`. The app needs nothing more.
3. **Network Access:** allow `0.0.0.0/0`. Render's free plan has no fixed address, so the password is the protection.
4. **Connect → Drivers:** copy the connection string and put the password in it.

## 2. GitHub

Push this folder to a public repository. `.env` is ignored. Check that it is not listed:

```bash
git ls-files | grep .env     # only the .env.example files
```

## 3. Render

1. **New → Blueprint**, then pick the repository. Render reads `render.yaml`.
2. Fill in what it asks for:

| Variable | Value |
|---|---|
| `MONGODB_URI` | The Atlas connection string |
| `ALLOWED_ORIGINS` | `https://livepoll-web.onrender.com` |
| `VITE_API_URL` | `https://livepoll-api.onrender.com` |

Both secrets are generated for you. If a name was taken, Render adds a suffix to the address, and the name without it belongs to somebody else. Compare both real addresses before anyone signs up. This happened here: the API became `livepoll-api-r5o1`. Correct the two URLs under *Environment*, then redeploy both services. The site needs a new build because `VITE_API_URL` is built into it.

## 4. Check it

1. `https://<api>/readyz` shows `"status":"ok"`.
2. Sign up, create a poll, and open its results page on a laptop.
3. Vote from a phone on mobile data. The laptop must update without a refresh.
4. Send more votes: `API_URL=https://<api> node scripts/simulate-votes.mjs <slug> 40`
5. **Check the rate limit.** Behind Render, `CF-Connecting-IP` holds the visitor's address. Requests that bring their own value are refused with 403 before they reach the API, so it cannot be faked. This must end in `429`:

```bash
for i in $(seq 25); do curl -s -o /dev/null -w "%{http_code} " -X POST https://<api>/api/v1/auth/login \
  -H "Content-Type: application/json" -d '{"email":"a@b.co","password":"x"}'; done
```

During that minute, log in from a second network, such as a phone on mobile data. If it is blocked too, everyone is sharing one limit and the header name is wrong.

## If it does not work

| Symptom | Cause |
|---|---|
| "We can't reach the server" | `VITE_API_URL` is wrong, or the API is waking up |
| CORS error, or "Reconnecting" forever | `ALLOWED_ORIGINS` differs from the site's address |
| API stops at start | The log names the missing variable, or Atlas blocks the connection |
