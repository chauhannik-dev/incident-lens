# Incident Lens

Incident Lens is a human-reviewed incident investigation assistant. It helps an engineer collect bounded log evidence, form testable hypotheses, and decide what to check next. It never performs remediation or claims that a hypothesis is a confirmed root cause.

## What it demonstrates

- Fixture-first investigations that work without external service credentials.
- Deterministic **Sample analysis** for a repeatable demo.
- Optional **AI analysis** through a server-side analysis adapter.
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

## Architecture

```mermaid
flowchart LR
    User[Engineer] --> UI[Browser UI]
    UI --> API[Go HTTP service]
    API --> Auth[Auth0 JWT validation]
    API --> DB[(MongoDB Atlas)]
    API --> Fixtures[Bundled fixtures]
    API --> Loki[Optional Loki query]
    API --> AI[Optional AI service]
```

The application is intentionally a single Go service. The browser talks to the API, never directly to MongoDB, Loki, or the AI service. MongoDB stores incidents, evidence, analyses, feedback, and user profiles. The authenticated Auth0 subject is used to scope every user-owned query and mutation.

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
| AI provider | Configured AI service | Optional structured investigation analysis |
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
│   ├── analysis/               # Analysis model, repository, and AI adapter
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

AI analysis and Loki are optional for this quickstart. The bundled fixtures and deterministic sample analysis are enough to complete the demo.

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
| `AI_API_KEY` | No | — | Enables AI analysis |
| `AI_MODEL` | With AI analysis | — | Model selected by the backend |
| `LOKI_URL` | No | — | Trusted Loki base URL |
| `LOKI_USER` / `LOKI_API_KEY` | Together, optional | — | Loki Basic Auth credentials |
| `HTTP_ADDR` | No | `:8080` | HTTP bind address |
| `PORT` | No | — | Hosting-platform port when `HTTP_ADDR` is unset |
| `APP_ENV` | No | `development` | Runtime environment label |

For Auth0, add `http://localhost:8080` to the SPA's Allowed Callback URLs, Allowed Logout URLs, and Allowed Web Origins. Create or select an API using the configured audience, use RS256 signing, and enable the Google connection for the SPA.

## Demo walkthrough

The fixture demo works without a live Loki instance. Fixture mode uses synthetic logs bundled with Incident Lens. To run **AI analysis** on those fixtures, the deployment must also have a valid AI API key and model configured; without those, **Sample analysis** remains available. AI analysis sends the incident description and collected fixture excerpts to the configured AI service, so keep this demo data synthetic or redacted.

### Run AI analysis on fixture evidence

1. Open Incident Lens and sign in.
2. Select **Load demo incidents** in the Incident queue. If the demo incidents are already present, continue to the next step.
3. Open **Checkout latency after deployment** (service `checkout`) or **Orders queue backlog** (service `orders-worker`).
4. In the incident form, make sure **Evidence source** is set to **Fixture**. No Loki URL or Loki credentials are needed.
5. Choose **Collect evidence** and wait for the evidence collection to finish. The collected synthetic log excerpts should appear in the evidence panel.
6. Choose **Run AI analysis**. Confirm the prompt explaining that the incident description and selected evidence excerpts are sent to the configured AI service.
7. Review the analysis summary and hypotheses. Open the cited evidence records to check that each claim is supported by the fixture logs, and review the suggested safe next checks.

Each signed-in user can start up to three AI analysis attempts per UTC calendar day. Failed attempts count toward that allowance. Only one AI analysis can run per user at a time, with at most two running concurrently across the service. If the AI configuration is missing or the provider reports an error, the evidence remains saved; use **Run sample analysis** for deterministic fixture output.

### Complete the sample walkthrough

1. Open the deployment-latency incident, collect fixture evidence, and run **Sample analysis**.
2. Follow a citation to its evidence record and review the safe next check.
3. Open the ambiguous queue incident and note its unknowns and lower-confidence hypothesis.
4. Submit feedback, then use **Reset demo data** if you want to repeat the walkthrough.

See [DEMO.md](DEMO.md) for the hosted-demo checklist and optional AI/Loki steps.

### Optional Loki demo

The optional local Loki stack is maintained in the sibling repository `../incident-lens-demo-generator`:

```sh
cd ../incident-lens-demo-generator
docker compose up --build -d
```

It provides Grafana at <http://localhost:3001> and Loki at <http://localhost:3101>. In Incident Lens, choose **Live Loki**, use a known service such as `checkout-api` or `ledger-api`, collect evidence, and then run AI analysis if it is configured. The integration queries only the configured Loki host, selected service, and incident time range.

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

The Render Blueprint deploys only the Go web service. Synthetic demo logs can be uploaded from the sibling generator folder without running a paid background worker.

1. Create a Render Blueprint from this repository.
2. Provide `MONGODB_URI`, `AUTH0_DOMAIN`, `AUTH0_CLIENT_ID`, and `AUTH0_AUDIENCE` when prompted.
3. For Loki evidence collection, configure the web service's `LOKI_URL`, `LOKI_USER`, and `LOKI_API_KEY` with the hosted Loki endpoint, instance user ID, and a `logs:read` token.
4. Leave the optional AI variables empty for the fixture-first deployment.
5. After Render supplies an HTTPS URL, add that exact URL to the Auth0 callback, logout, and web-origin settings.
6. Verify `/api/health`, sign in, and load the fixture incidents.

Atlas must allow the Render web service to connect, and the database user should be limited to the application database. Render supplies `PORT`; the Blueprint uses `/api/health` as its health check.

### Synthetic log generator

The generator scripts, synthetic log fixtures, and upload instructions now live
outside this repository in `../incident-lens-logs-generator`. From this repository:

```sh
cd ../incident-lens-logs-generator
python3 ingest_history.py
```

See that folder's README for Loki ingestion and dashboard uploads. It is a separate
local folder and is not included when cloning Incident Lens. The Go application
continues to query hosted Loki using its existing read-only configuration.

## Investigation features

- Collect evidence once, or refresh to create a new snapshot. The latest 20 analyses can be compared, and citations open the snapshot used in their run.
- The timeline combines logs, metric observations, trace observations and manually recorded deployments. Deployment timing is measured against the first collected log or window start. HTTPS deployment links can point to GitHub, CI or release records.
- Import bounded JSON observations in the investigation workspace. A metric requires `kind`, `at` and `observation`. A trace also requires `from`, `to` and `outcome` (`ok` or `error`). Use RFC 3339 timestamps inside the incident window.
- Review individual hypotheses, attach contradicting evidence from the run, and draft a Markdown postmortem from the selected analysis. Saving a reviewed postmortem marks the incident completed and makes it eligible for owner-scoped similarity search.
- Open `/playground/` to replay bundled incidents without a sign-in or AI call.
- Run `go run ./cmd/evaluate` for the synthetic baseline or `go run ./cmd/evaluate -ai` with `AI_API_KEY` and `AI_MODEL`. Load the resulting JSON under **Fixture evaluation**. Keyword matches and expected citation counts are proxies for review.

## Security and limitations

- AI and Loki credentials are server-side only; the browser never receives them.
- AI requests require an explicit user action and use bounded, redacted evidence excerpts.
- Loki is read-only, limited to 50 records, 1,000 characters per excerpt, a 24-hour maximum window, a 10-second timeout, and a 2 MiB response cap.
- Auth0 subjects scope every incident, evidence, analysis, and feedback query.
- Fixture logs are synthetic. Do not send production or sensitive logs to a free-tier model.
- This is a learning/demo application, not a production incident-management or remediation system.

## AI analysis rules

- Analysis must be explicitly requested by the signed-in user.
- Only one AI analysis may run at a time for each user.
- At most two AI analyses run concurrently across the service instance.
- Each authenticated user may start three AI analysis attempts per UTC calendar day. The count is stored in MongoDB and survives restarts.
- Failed AI attempts count toward the daily limit. A new UTC calendar day starts a new allowance.
- AI service errors remain visible and do not replace saved evidence.
