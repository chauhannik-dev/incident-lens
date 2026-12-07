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
- `AUTH0_AUDIENCE` (required; your Auth0 API identifier)
- `HTTP_ADDR` (default `:8080`)
- `APP_ENV` (default `development`)

Keep the actual Atlas URI in your local environment; never commit it or paste it into chat. The service connects and pings MongoDB during startup, and disconnects on shutdown.

Then open <http://localhost:8080> or run:

```sh
curl -i http://localhost:8080/api/health
```

The data models cover incidents, evidence, analyses, feedback, and user profiles. The incident repository supports owner-scoped CRUD, and collection indexes are ensured during startup. Fixture records will be copied into each authenticated user's scope when the demo seeding flow is added; they will not be shared across users.

Incident endpoints (`GET` and `POST /api/incidents`, plus `GET`, `PUT`, and `DELETE /api/incidents/:id`) require an Auth0 access token in the `Authorization: Bearer` header. The API verifies the token and uses its subject as the incident owner. `GET /api/auth/me` returns that validated subject.

Incident creation requires a title, description, service, severity (`low`, `medium`, `high`, or `critical`), and start/end timestamps. The time window must be positive and at most seven days. Status defaults to `queued`, source mode defaults to `fixture`, and list results are limited to the newest 100 incidents.

### Phase 2 checkpoint

With `MONGODB_URI` exported in your shell, run `go run ./cmd/check-phase2`. It creates a temporary incident, checks create/read/list/update/delete and cross-owner isolation in Atlas, then removes the incident. The repository includes `auth0_sub` in every query and mutation. Confirm the `incidents` collection and its `owner_created_at` index in Atlas. Keep access tokens and connection strings out of chat and source control.
