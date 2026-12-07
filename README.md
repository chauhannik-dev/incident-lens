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
- `HTTP_ADDR` (default `:8080`)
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

### Phase 2 checkpoint

With `MONGODB_URI` exported in your shell, run `go run ./cmd/check-phase2`. It creates a temporary incident, checks create/read/list/update/delete and cross-owner isolation in Atlas, then removes the incident. The repository includes `auth0_sub` in every query and mutation. Confirm the `incidents` collection and its `owner_created_at` index in Atlas. Keep access tokens and connection strings out of chat and source control.

### Phase 3 Auth0 setup

In the Auth0 dashboard, open **Applications → Applications → your SPA → Settings** and add `http://localhost:8080` to **Allowed Callback URLs**, **Allowed Logout URLs**, and **Allowed Web Origins**, then save. Copy the SPA **Client ID** to `AUTH0_CLIENT_ID`. Under **Authentication → Social**, enable the Google connection for this SPA; Universal Login will show the enabled sign-in choices.

Under **Applications → APIs**, create or open the API whose identifier is `AUTH0_AUDIENCE`, and use RS256 signing. Set `AUTH0_DOMAIN` to the tenant domain (without a path) and `AUTH0_AUDIENCE` to that API identifier. The browser reads the public domain, client ID, and audience from `/api/auth/config`; no client secret is used by the SPA.

Open `http://localhost:8080`, sign in, and confirm that your Auth0 name and your incident list appear. The API returns `401` for missing or invalid bearer tokens, and gets the owner subject only from the validated token. For a quick unauthenticated check, run `curl -i http://localhost:8080/api/incidents` and confirm `401 Unauthorized`.
