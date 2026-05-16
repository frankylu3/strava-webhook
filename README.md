# strava-webhook

Listens for new Strava activities and automatically hides any non-Run activity from the home feed (`hide_from_home: true`).

## How it works

1. Strava POSTs an event to `/webhook` the moment you upload an activity.
2. The server fetches the full activity to read `sport_type`.
3. If it is not a `Run`, it calls the Strava API to set `hide_from_home: true`.

---

## Setup

### 1. Create a Strava API application

Go to https://www.strava.com/settings/api and create an app.
Copy the **Client ID** and **Client Secret**.

### 2. Configure environment variables

```bash
cp .env.example .env
# fill in STRAVA_CLIENT_ID, STRAVA_CLIENT_SECRET, STRAVA_VERIFY_TOKEN, BASE_URL
```

Generate a verify token:
```bash
openssl rand -hex 16
```

### 3. Deploy to Railway

```bash
# Install Railway CLI if needed
npm install -g @railway/cli

railway login
railway init          # creates a new project
railway up            # deploys using the Dockerfile
railway domain        # get your public URL — set this as BASE_URL
```

Set env vars in the Railway dashboard under **Variables**, or:
```bash
railway variables set STRAVA_CLIENT_ID=... STRAVA_CLIENT_SECRET=... STRAVA_VERIFY_TOKEN=... BASE_URL=...
```

### 4. Authenticate with Strava (one-time)

Visit your deployed URL in a browser:
```
https://your-app.up.railway.app/auth
```
Authorise the app. You'll be redirected back and see "Authenticated as athlete …".
This saves your tokens to `tokens.json` on the server.

### 5. Register the webhook with Strava

Run this once from your terminal (replace the values):

```bash
curl -X POST https://www.strava.com/api/v3/push_subscriptions \
  -F client_id=YOUR_CLIENT_ID \
  -F client_secret=YOUR_CLIENT_SECRET \
  -F callback_url=https://your-app.up.railway.app/webhook \
  -F verify_token=YOUR_VERIFY_TOKEN
```

Strava will immediately send a GET to `/webhook` to verify it — the server responds and the subscription is created.

---

## Local development

Use [ngrok](https://ngrok.com) to expose your local server:

```bash
go run .            # starts on :8080
ngrok http 8080     # gives you a public HTTPS URL
```

Set `BASE_URL` to the ngrok URL, then follow steps 4–5 above.

---

## Project structure

```
main.go      — HTTP server, routes, webhook handler
strava.go    — Strava API client (OAuth, get/update activity)
token.go     — Token persistence (reads/writes tokens.json)
Dockerfile   — Multi-stage build for Railway / any container host
```

## Extending

To update additional fields when a non-Run activity is detected, edit the `processActivity` function in `main.go` and add keys to the update map:

```go
body, _ := json.Marshal(map[string]any{
    "hide_from_home": true,
    "name":           "Auto-renamed",
    // any other UpdatableActivity fields
})
```

Supported update fields: `name`, `description`, `commute`, `trainer`, `hide_from_home`, `sport_type`, `gear_id`.
