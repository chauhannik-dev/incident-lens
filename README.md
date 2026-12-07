# Incident Lens

## Local setup

Prerequisite: Go 1.26 or newer.

```sh
go run ./cmd/server
```

Set these environment variables before starting the service:

- `MONGODB_URI` (required; use the Atlas driver connection string)
- `MONGODB_DATABASE` (default `incident_lens`)
- `AUTH0_DOMAIN` (required; your Auth0 tenant domain)
- `AUTH0_CLIENT_ID` (required; the Auth0 SPA application's public client ID)
- `AUTH0_AUDIENCE` (required; your Auth0 API identifier)
- `GEMINI_API_KEY` (optional; enables explicit AI analysis)
- `GEMINI_MODEL` (required when `GEMINI_API_KEY` is set; use your selected model name)
- `LOKI_URL` (optional; configured Loki service base URL, such as `https://logs.example.com`)
- `LOKI_USER` and `LOKI_API_KEY` (optional; set both for Loki Basic Auth, using a read-only credential)
- `HTTP_ADDR` (default `:8080`)
- `PORT` (used when `HTTP_ADDR` is unset; hosting platforms commonly provide it)
- `APP_ENV` (default `development`)

Keep the actual Atlas URI in your local environment; never commit it or paste it into chat. The service connects and pings MongoDB during startup, and disconnects on shutdown.

Then open <http://localhost:8080> or run:

```sh
curl -i http://localhost:8080/api/health
```

The data models cover incidents, evidence, analyses, feedback, and user profiles. The repositories support owner-scoped operations, and collection indexes are ensured during startup. `POST /api/demo/seed` copies the bundled fixture scenarios into the signed-in user's scope; other users receive separate incident and evidence records.

Incident endpoints (`GET` and `POST /api/incidents`, plus `GET`, `PUT`, and `DELETE /api/incidents/:id`) require an Auth0 access token in the `Authorization: Bearer` header. The API verifies the token and uses its subject as the incident owner. `GET /api/auth/me` returns that validated subject.

Incident creation requires a title, description, service, severity (`low`, `medium`, `high`, or `critical`), and start/end timestamps. The time window must be positive and at most seven days. Status defaults to `queued`, source mode defaults to `fixture`, and list results are limited to the newest 100 incidents.

### Fixture investigation API

After signing in, call `POST /api/demo/seed` to create the two sample incidents in your own account. For a selected fixture incident, call `POST /api/incidents/{id}/evidence`, then `POST /api/incidents/{id}/analyze`. The analysis is deterministic and labeled with provider `fixture`; cited evidence IDs point to saved evidence records. Read evidence and the latest analysis with `GET /api/incidents/{id}/evidence` and `GET /api/incidents/{id}/analyses/latest`. Submit feedback to `POST /api/analyses/{analysisId}/feedback` with `{"rating":"helpful"}` or `{"rating":"needs_correction","note":"..."}`. `POST /api/demo/reset` deletes and recreates only your seeded fixture incidents and their evidence, analyses, and feedback.

For AI analysis, configure `GEMINI_API_KEY` and `GEMINI_MODEL` in the server environment. The key is used only by Go. The AI button asks before sending the incident and bounded, redacted evidence excerpts to Gemini. Generated evidence citations are checked against stored IDs before saving. Each user is limited to five AI requests per minute. AI errors do not replace sample output; the sample button remains available.

### Optional Loki evidence

Set `LOKI_URL` on the server to enable live collection. If the Loki gateway uses Basic Auth, set `LOKI_USER` and `LOKI_API_KEY` together; use a read-only account. The browser cannot set the Loki URL or credentials. Incident Lens builds a selector from the incident's service name and queries only its start/end time, with a maximum 24-hour window, 50 records, 1,000 characters per excerpt, a 10-second HTTP timeout, and a 2 MiB response cap. Service names used for Loki must contain only letters, digits, `_`, `-`, `.`, `/`, or `:`. Loki redirects are not followed. `POST /api/incidents/{id}/evidence` stores live records as evidence with source type `loki`; AI analysis can then use those records. Deterministic sample analysis remains available only for fixture incidents.

The Loki URL is operator configuration and should point to a trusted HTTPS endpoint. Do not expose a Loki endpoint that is reachable only through arbitrary user input. The integration does not configure Loki itself or create credentials.

#### Local Loki demo

For a local real-source demonstration, start the standalone demo stack from the sibling repository first:

```sh
cd ../incident-lens-demo-generator
docker compose up --build -d
```

This separate repository runs Loki, Grafana, and the synthetic log generator. Grafana is available at <http://localhost:3001> and Loki at <http://localhost:3101>. Its Compose network is shared with the Incident Lens local-app Compose setup, which points the app at `http://loki:3100` and binds the app only to `127.0.0.1:8080`. The app reads its local server configuration from the ignored `.env` file; Compose passes those settings into the container without printing them.

The generator is maintained in the separate sibling repository `../incident-lens-demo-generator`; it is not part of the Incident Lens app or hosted externally. Its fixtures are grouped into **Fintech**, **SaaS**, and **Ecommerce** scenarios. Grafana has twelve dashboards: three each for Fintech and Ecommerce, and six for SaaS, covering markets/order routing/ledger, campaigns/contacts/webhooks/API and SMTP credential lifecycle/authorized IP policy/transactional email, and catalog/checkout/fulfillment. The generator sends varied synthetic logs with latency, security-audit, delivery, and dependency signals to local Loki; each event has a unique request ID.

Each feature dashboard shows error counts, rolling p95 latency derived from structured `duration_ms` logs, a feature-specific signal, and the event timeline. These are synthetic log-derived panels, not independently scraped Prometheus metrics. In Grafana Explore, filter a vertical with `{industry="fintech", environment="demo"}`, `{industry="saas", environment="demo"}`, or `{industry="ecommerce", environment="demo"}`.

In Incident Lens, sign in at <http://localhost:8080> and create an incident with source **Live Loki**. Use one of these service names: `market-data-api`, `order-routing-api`, `ledger-api`, `campaign-dispatch-api`, `contacts-api`, `webhook-delivery-api`, `tenant-access-api`, `transactional-email-api`, `catalog-search-api`, `checkout-api`, or `fulfillment-api`. Set a suitable time range and describe the symptoms shown by the matching dashboard. Collect evidence, then choose **Run AI analysis**. This sends the bounded synthetic evidence to the configured Gemini model. The AI button appears only when both `GEMINI_API_KEY` and `GEMINI_MODEL` are configured in the app container.

This stack is for local learning only: Grafana anonymous access is enabled and should not be exposed to the internet. From `../incident-lens-demo-generator`, stop it with `docker compose down`; add `-v` only if you also want to delete its stored Loki data.

### Deploy on Render

The repository includes a Dockerfile and `render.yaml` Blueprint for the single Go web service. In Render, create a new Blueprint from this repository and provide `MONGODB_URI`, `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`, and `AUTH0_AUDIENCE` when prompted. Leave Gemini and Loki settings empty for the fixture-first demo. Render supplies `PORT`; the server binds to it unless `HTTP_ADDR` is explicitly set. The `/api/health` endpoint is configured as the deployment health check.

Deploy from Render's **New → Blueprint** flow and connect this repository. For Atlas, use **Network Access → Add IP Address** and allow the Render service's outbound IPs; if your Render plan does not provide stable outbound IPs, use a temporary broad entry only for a disposable learning database and tighten it after deployment. Use a database user limited to the app database, and put the Atlas connection URI only in Render's environment settings. The app currently requires MongoDB and Auth0 config to start, so set the four prompted values before the first deploy.

Once Render gives the service an HTTPS URL, open the Auth0 SPA application's **Settings** and add the exact URL to **Allowed Callback URLs**, **Allowed Logout URLs**, and **Allowed Web Origins**, then save. In Render's service **Environment** settings, confirm the Auth0 values and redeploy. Visit `https://<your-service>/api/health` and the app root; sign in and load the fixture incidents to verify the complete hosted path. If Atlas rejects connections, check its Network Access allowlist and the Render service's outbound IP details.

See [DEMO.md](DEMO.md) for the 3–5 minute fixture-first walkthrough. Render's free web services may sleep after inactivity, and their first request after sleep can be delayed; see [Render's free instance limits](https://render.com/docs/free). The service is suitable for a public learning demo, not production use without additional operational and security work.

### Phase 2 checkpoint

With `MONGODB_URI` exported in your shell, run `go run ./cmd/check-phase2`. It creates a temporary incident, checks create/read/list/update/delete and cross-owner isolation in Atlas, then removes the incident. The repository includes `auth0_sub` in every query and mutation. Confirm the `incidents` collection and its `owner_created_at` index in Atlas. Keep access tokens and connection strings out of chat and source control.

### Phase 3 Auth0 setup

In the Auth0 dashboard, open **Applications → Applications → your SPA → Settings** and add `http://localhost:8080` to **Allowed Callback URLs**, **Allowed Logout URLs**, and **Allowed Web Origins**, then save. Copy the SPA **Client ID** to `AUTH0_CLIENT_ID`. Under **Authentication → Social**, enable the Google connection for this SPA; Universal Login will show the enabled sign-in choices.

Under **Applications → APIs**, create or open the API whose identifier is `AUTH0_AUDIENCE`, and use RS256 signing. Set `AUTH0_DOMAIN` to the tenant domain (without a path) and `AUTH0_AUDIENCE` to that API identifier. The browser reads the public domain, client ID, and audience from `/api/auth/config`; no client secret is used by the SPA.

Open `http://localhost:8080`, sign in, and confirm that your Auth0 name and your incident list appear. The API returns `401` for missing or invalid bearer tokens, and gets the owner subject only from the validated token. For a quick unauthenticated check, run `curl -i http://localhost:8080/api/incidents` and confirm `401 Unauthorized`.
