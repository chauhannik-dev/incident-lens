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

The generator is maintained as a separate repository in the sibling folder `../incident-lens-demo-generator` and runs as the local `incident-lens-log-generator` Docker container defined in `docker-compose.loki.yml`; it is not part of the Incident Lens app or hosted externally. Clone or place that repository next to Incident Lens before starting this stack. The generator sends about one structured log every two seconds to the local Loki container, rotating through three synthetic production-style incidents after deployment `2026.12.07-rc2`: checkout failures from payment database pool saturation, inventory delays from Redis timeouts and slow database fallback, and token issuance failures from identity database pool saturation. Latencies and saturation values vary between events, each event gets a unique request ID, and the deployment event is sent once per generator start. A rough estimate from the current log-line sizes and send rate is around 0.3 GB/month if left running continuously; this is an estimate and excludes platform-specific accounting overhead.

Grafana provisions three dashboards automatically: **Checkout API — Payment Database Saturation**, **Inventory API — Redis Cache Degradation**, and **Identity API — Token Issuance Degradation**. Each dashboard puts error rates and a rolling p95 operation latency estimate next to the relevant dependency signals and log timeline. These demo latency series are calculated from `duration_ms` values in the synthetic Loki logs; they are intended to add debugging context, rather than represent an independently scraped Prometheus metrics service. In Grafana Explore, inspect a service with `{service_name="checkout-api", environment="demo"}`, `{service_name="inventory-api", environment="demo"}`, or `{service_name="identity-api", environment="demo"}`.

In Incident Lens, sign in at <http://localhost:8080> and create an incident with source **Live Loki**, choose one of `checkout-api`, `inventory-api`, or `identity-api`, set a 15-minute time range, and describe the symptoms shown by its dashboard. Collect evidence, then choose **Run AI analysis**. This sends the bounded synthetic evidence to the configured Gemini model. The AI button appears only when both `GEMINI_API_KEY` and `GEMINI_MODEL` are configured in the app container.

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
