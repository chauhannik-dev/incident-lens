# Incident Lens

## Phase 2: MongoDB connection foundation

Prerequisite: Go 1.26 or newer.

```sh
go run ./cmd/server
```

Set these environment variables before starting the service:

- `MONGODB_URI` (required; use the Atlas driver connection string)
- `MONGODB_DATABASE` (default `incident_lens`)
- `HTTP_ADDR` (default `:8080`)
- `APP_ENV` (default `development`)

Keep the actual Atlas URI in your local environment; never commit it or paste it into chat. The service connects and pings MongoDB during startup, and disconnects on shutdown.

Then open <http://localhost:8080> or run:

```sh
curl -i http://localhost:8080/api/health
```

The data models cover incidents, evidence, analyses, feedback, and user profiles. The incident repository supports owner-scoped CRUD, and collection indexes are ensured during startup. API handlers are the next Phase 2 step.
