# Incident Lens

Incident Lens is a human-reviewed incident investigation assistant. It helps an engineer collect bounded log evidence, form testable hypotheses, and decide what to check next. It never performs remediation or claims that a hypothesis is a confirmed root cause.

## What it demonstrates

- Fixture-first investigations that work without Gemini or Loki credentials.
- Deterministic **Sample analysis** for a repeatable demo.
- Optional **AI analysis** through a Go backend adapter for Gemini.
- Optional read-only evidence collection from Grafana Loki.
- Evidence-backed hypotheses with citations that resolve to stored records.
- Auth0 sign-in and owner-scoped MongoDB records.
- Human feedback through **Helpful** and **Needs correction** actions.

## Table of contents

- [Architecture](#architecture)
- [Investigation flow](#investigation-flow)
- [Tech stack](#tech-stack)
- [Project structure](#project-structure)
- [Quickstart](#quickstart)
- [Run locally](#run-locally)
- [Configuration](#configuration)
- [Demo walkthrough](#demo-walkthrough)
- [API reference](#api-reference)
- [Deploy on Render](#deploy-on-render)
- [Security and limitations](#security-and-limitations)
- [Learning checkpoints](#learning-checkpoints)

## Architecture

```mermaid
flowchart LR
    User[Engineer] --> UI[Browser UI]
    UI --> API[Go HTTP service]
    API --> Auth[Auth0 JWT validation]
    API --> DB[(MongoDB Atlas)]
    API --> Fixtures[Bundled fixtures]
    API --> Loki[Optional Loki query]
    API --> Gemini[Optional Gemini API]
```

The application is intentionally a single Go service. The browser talks to the API, never directly to MongoDB, Loki, or Gemini. MongoDB stores incidents, evidence, analyses, feedback, and user profiles. The authenticated Auth0 subject is used to scope every user-owned query and mutation.

## Investigation flow

1. Sign in with Auth0 and select a seeded incident or create one.
2. Choose **Fixture** or **Live Loki** as the source mode.
3. Collect bounded evidence for the incident's service and time window.
4. Explicitly choose **Sample analysis** or **AI analysis**.
5. Review the summary, ranked hypotheses, citations, unknowns, and safe next checks.
6. Open cited evidence and submit feedback.

Sample analysis is deterministic and labeled as sample output. AI failures preserve the incident and evidence; they do not silently fall back to sample output.

## Tech stack

| Layer | Technology | Purpose |
| --- | --- | --- |
| Backend | Go 1.26+, Gin | HTTP API and application services |
| Persistence | MongoDB Atlas | Incidents, evidence, analyses, feedback, and profiles |
| Authentication | Auth0 Universal Login | Google sign-in, PKCE, and JWT validation |
| AI provider | Gemini Developer API | Optional structured investigation analysis |
| Telemetry source | Grafana Loki | Optional bounded, read-only log queries |
| Frontend | Static HTML/CSS/JavaScript | Incident queue and investigation UI |
| Deployment | Docker, Render Blueprint | Local container and single-service hosting |

## Project structure

```text
incident-lens/
├── cmd/
│   ├── server/                 # Application entry point and web assets
│   └── check-phase2/           # Atlas CRUD and owner-isolation checkpoint
├── internal/
│   ├── analysis/               # Analysis model, repository, and Gemini adapter
│   ├── auth/                   # Auth0 JWT middleware
│   ├── config/                 # Environment-backed configuration
│   ├── evidence/               # Evidence model and repository
│   ├── feedback/               # Feedback model and repository
│   ├── incidents/              # Incident model, validation, storage, and HTTP
│   ├── investigation/          # Fixture/Loki collection and analysis workflow
│   ├── storage/                # MongoDB connection and indexes
│   └── users/                  # Minimal user profile model
├── fixtures/                   # Incident scenarios and sample log evidence
├── Dockerfile
├── docker-compose.local-app.yml
├── render.yaml
├── DEMO.md
└── REQUIREMENTS.md             # Product and implementation source of truth
```

## Quickstart

For the fastest fixture-only demo:

1. Make sure Go 1.26+ and MongoDB are available.
2. Configure `MONGODB_URI`, `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`, and `AUTH0_AUDIENCE` in your local environment.
3. Start the service:

   ```sh
   go run ./cmd/server
   ```

4. Open <http://localhost:8080>, sign in, and choose **Load demo incidents**.
5. Open an incident, choose **Collect evidence**, then run **Sample analysis**.

Gemini and Loki are optional for this quickstart. The bundled fixtures and deterministic sample analysis are enough to complete the demo.

## Run locally

### Prerequisites

- Go 1.26 or newer.
- A MongoDB instance. MongoDB Atlas M0 is sufficient for the learning/demo deployment.
- An Auth0 SPA application and API. Fixture mode still requires Auth0 for user accounts.

Clone the repository, configure the variables below in your local environment, and start the service:

```sh
go run ./cmd/server
```

Open <http://localhost:8080> or check the service:

```sh
curl -i http://localhost:8080/api/health
```

The server pings MongoDB during startup, ensures collection indexes, and disconnects cleanly on shutdown.

## Configuration

Set these variables locally or in the hosting provider. Never commit `.env` or paste credentials into an issue or chat.

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `MONGODB_URI` | Yes | — | MongoDB/Atlas connection string |
| `MONGODB_DATABASE` | No | `incident_lens` | Database name |
| `AUTH0_DOMAIN` | Yes | — | Auth0 tenant domain, without a path |
| `AUTH0_CLIENT_ID` | Yes | — | Public Auth0 SPA client ID |
| `AUTH0_AUDIENCE` | Yes | — | Auth0 API identifier |
| `GEMINI_API_KEY` | No | — | Enables AI analysis |
| `GEMINI_MODEL` | With Gemini | — | Model name used by the backend |
| `LOKI_URL` | No | — | Trusted Loki base URL |
| `LOKI_USER` / `LOKI_API_KEY` | Together, optional | — | Loki Basic Auth credentials |
| `HTTP_ADDR` | No | `:8080` | HTTP bind address |
| `PORT` | No | — | Hosting-platform port when `HTTP_ADDR` is unset |
| `APP_ENV` | No | `development` | Runtime environment label |

For Auth0, add `http://localhost:8080` to the SPA's Allowed Callback URLs, Allowed Logout URLs, and Allowed Web Origins. Create or select an API using the configured audience, use RS256 signing, and enable the Google connection for the SPA.

## Demo walkthrough

The complete fixture demo takes about 3–5 minutes:

1. Start the app and sign in.
2. Choose **Load demo incidents**.
3. Open the deployment-latency incident, collect evidence, and run **Sample analysis**.
4. Follow a citation to its evidence record and review the safe next check.
5. Open the ambiguous queue incident and note its unknowns and lower-confidence hypothesis.
6. Submit feedback, then use **Reset demo incidents** if you want to repeat the walkthrough.

See [DEMO.md](DEMO.md) for the hosted-demo checklist and optional Gemini/Loki steps.

### Optional Loki demo

The optional local Loki stack is maintained in the sibling repository `../incident-lens-demo-generator`:

```sh
cd ../incident-lens-demo-generator
docker compose up --build -d
```

It provides Grafana at <http://localhost:3001> and Loki at <http://localhost:3101>. In Incident Lens, choose **Live Loki**, use a known service such as `checkout-api` or `ledger-api`, collect evidence, and then run AI analysis if Gemini is configured. The integration queries only the configured Loki host, selected service, and incident time range.

## API reference

Protected endpoints require `Authorization: Bearer <Auth0 access token>`.

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `GET` | `/api/health` | Health and non-secret runtime status |
| `GET` | `/api/auth/config` | Public Auth0 SPA configuration |
| `GET` | `/api/auth/me` | Return the validated user subject/profile |
| `GET` / `POST` | `/api/incidents` | List or create owner-scoped incidents |
| `GET` / `PUT` / `DELETE` | `/api/incidents/:id` | Read, update, or delete an incident |
| `POST` | `/api/incidents/:id/evidence` | Collect fixture or Loki evidence |
| `GET` | `/api/incidents/:id/evidence` | List stored evidence |
| `POST` | `/api/incidents/:id/analyze` | Run sample or AI analysis |
| `GET` | `/api/incidents/:id/analyses/latest` | Read the latest analysis |
| `POST` | `/api/analyses/:analysisId/feedback` | Save helpful/correction feedback |
| `POST` | `/api/demo/seed` | Copy bundled scenarios into the signed-in user's scope |
| `POST` | `/api/demo/reset` | Reset only that user's seeded demo records |

Incident creation requires a title, description, service, severity (`low`, `medium`, `high`, or `critical`), and a positive time window of at most seven days. List results are limited to the newest 100 incidents.

## Deploy on Render

The repository includes a Dockerfile and `render.yaml` Blueprint for one Go web service.

1. Create a Render Blueprint from this repository.
2. Provide `MONGODB_URI`, `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`, and `AUTH0_AUDIENCE` when prompted.
3. Leave Gemini and Loki variables empty for the fixture-first deployment.
4. After Render supplies an HTTPS URL, add that exact URL to the Auth0 callback, logout, and web-origin settings.
5. Verify `/api/health`, sign in, and load the fixture incidents.

Atlas must allow the Render service to connect, and the database user should be limited to the application database. Render supplies `PORT`; the Blueprint uses `/api/health` as its health check.

## Security and limitations

- Gemini and Loki credentials are server-side only; the browser never receives them.
- AI requests require an explicit user action and use bounded, redacted evidence excerpts.
- Loki is read-only, limited to 50 records, 1,000 characters per excerpt, a 24-hour maximum window, a 10-second timeout, and a 2 MiB response cap.
- Gemini requests are rate-limited to five per minute per user. Provider errors remain visible and do not replace saved evidence.
- Auth0 subjects scope every incident, evidence, analysis, and feedback query.
- Fixture logs are synthetic. Do not send production or sensitive logs to a free-tier model.
- This is a learning/demo application, not a production incident-management or remediation system.

## Learning checkpoints

The project is implemented phase by phase. The current repository includes a Phase 2 verification command:

```sh
go run ./cmd/check-phase2
```

With `MONGODB_URI` configured, it checks incident CRUD and cross-owner isolation, then removes its temporary record. Keep connection strings and access tokens out of source control and chat.

See [REQUIREMENTS.md](REQUIREMENTS.md) for the product decisions, acceptance checklist, and full phase plan.
