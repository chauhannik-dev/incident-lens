# Incident Lens — MVP Requirements

**Version:** 0.2  
**Status:** Product and implementation reference  
**Purpose:** A small, demonstrable AI incident investigation assistant that helps an engineer gather evidence, form a testable hypothesis, and decide what to check next.

## New-session handoff

This is the source of truth for continuing the Incident Lens project in a fresh chat. The user wants to learn Go and contribute by implementing the project themselves. **Do not build or edit implementation code unless the user explicitly asks.** Work phase by phase: explain the concepts, give a small task and a concrete checkpoint, review the user's changes, and help debug before moving on.

### Agreed MVP decisions

- Product: a human-reviewed AI incident investigation assistant; it suggests evidence-backed hypotheses and safe next checks, and never performs remediation.
- Backend: one Go HTTP service.
- Persistence: MongoDB Atlas, starting with the free M0 cluster for learning/demo use.
- Authentication: Auth0 Universal Login, Google sign-in, SPA Authorization Code Flow with PKCE, and JWT validation in the Go API. Every user's incidents and related records are isolated by the validated Auth0 `sub`.
- Repeatability: fixture mode with at least two bundled scenarios, including one clear cause and one ambiguous case. Fixture analysis is deterministic and clearly labeled **Sample analysis**; it requires no model key or Loki access.
- AI: Gemini Developer API free tier as the first hosted model option. Calls happen only after an explicit user action and are made by the Go backend. AI results are clearly labeled and schema/citation validated. If quota/rate limits are exhausted, show a specific error and keep sample analysis available; never silently substitute sample output for failed AI output.
- Live telemetry: optional, read-only Loki integration, initially for the user's other application. The intended learning path is instrument that app with OpenTelemetry, route its logs to Loki, and query a bounded service/time range. Grafana is for inspecting/visualizing telemetry; it is not required by Incident Lens to query Loki. Prometheus metrics and traces are future extensions, outside MVP.
- UI: evolve the existing static Incident Lens prototype into a UI backed by the Go API.
- Collaboration: the user implements each phase; the assistant teaches, breaks work into manageable steps, reviews, and debugs. Do not take over implementation by default.

### Start here in a fresh session

Begin with **Phase 0** below. First orient to the project files and confirm what already exists; do not assume that the static prototype is a working app. Help the user settle the local setup and external account configuration one step at a time. Do not ask them to paste secrets into chat. Once Phase 0 is complete, proceed to Phase 1 and continue only after each checkpoint is reviewed together.

## 1. Product goal

A user submits or selects one software incident, supplies a service and time window, and runs an investigation. The app retrieves a limited set of logs and incident context, asks an AI model to analyze that evidence, then shows a concise hypothesis with traceable citations and a human-verifiable next step.

The MVP is an **investigation copilot**, not an autonomous remediation agent. It does not change production systems or declare root cause as fact.

## 2. Demo success criteria

A first-time viewer can, in under five minutes:

1. Open the demo and select a seeded incident.
2. See the incident symptoms, affected service, severity, and time range.
3. Run or replay an analysis and see a summary, one or more hypotheses, evidence references, uncertainty, and a next check.
4. Open each cited log excerpt and see exactly what supports the hypothesis.
5. Submit a correction or mark the result useful.

At least one scenario must show a plausible cause supported by evidence; another should show incomplete or conflicting evidence and make the assistant express uncertainty.

## 3. MVP scope

### Included

- Auth0-based sign-in and sign-up, including Google social login; each user sees only their own incidents.
- Incident queue with seeded incidents and a form to create an incident.
- Incident fields: title, description/symptoms, affected service, severity, region (optional), and start/end time; include an incident source mode (fixture or Loki).
- Evidence collection from a local fixture pack and, optionally, one read-only Grafana Loki connection.
- AI-generated structured investigation using a model API configured on the backend.
- Evidence citations linking each finding to a source and excerpt.
- Human feedback: helpful / needs correction, with optional note.
- MongoDB Atlas persistence for incidents, evidence, analyses, and feedback; use the free M0 cluster for the learning/demo deployment, subject to its current limits.
- Clear demo mode and clear display of whether the result came from fixtures or a live Loki query.

### Excluded from MVP

- Automatic alert ingestion, on-call scheduling, incident chat, or paging.
- Metrics and distributed-trace connectors; use logs first. Add OpenTelemetry metrics/traces later if needed.
- Automatic root-cause confirmation, remediation, rollback, shell execution, or write access to monitoring systems.
- Enterprise SSO, billing, team/workspace sharing, advanced RBAC, or production-grade secrets management.
- Web crawling, arbitrary code execution, fine-tuning, vector database, or multi-agent orchestration.
- Image capture, dashboards embedded in the app, and broad vendor integrations.

## 4. User workflow

1. **Sign in:** use Auth0 Universal Login with Google or an enabled Auth0 database connection.
2. **Choose input mode:** “Fixture” or “Live Loki”. Fixture mode must work without Loki credentials. Live mode is available only when the operator configures a Loki endpoint and read-only credentials on the backend.
3. **Create/select incident:** enter title, symptoms, service, severity, and time window; optionally include region and a recent deployment note.
4. **Collect evidence:** retrieve a bounded time-window of logs matching the service. Show source, timestamp, and result count. In fixture mode, load the corresponding sample evidence.
5. **Analyze:** the user explicitly chooses **Sample analysis** or **AI analysis**. Sample analysis returns the deterministic fixture result without a model call. AI analysis sends only the relevant, bounded evidence and prompt to Gemini. Do not silently change modes when Gemini fails.
6. **Review:** display summary, ranked hypotheses, cited evidence, confidence as a qualitative label, unknowns, and suggested next check.
7. **Verify and feedback:** user opens cited sources, marks the answer helpful or needing correction, and may add a note.

If log retrieval or model analysis fails, show a useful error and preserve the incident and evidence. Do not silently invent a result.

## 5. AI behavior and integration

### Model usage

- Use Gemini Developer API through a Go backend adapter as the initial provider. Keep the model name configurable by environment variable.
- Keep the API key server-side in an environment variable. Never ship it to browser code or commit it.
- Call the model only after the user requests analysis. No background polling or automatic repeated requests.
- Send a compact incident description plus a capped evidence bundle (for example, at most 50 relevant log records and a configured character/token budget).
- Ask for structured output validated against a JSON schema and validate it again in Go. Structured output controls shape, not factual accuracy; citations must be checked against evidence IDs supplied to the model.
- Handle provider errors, timeouts, rate limits, malformed output, and refusal without losing evidence. Limit retries to one controlled retry for transient failures.
- Record provider/model name, request time, latency, evidence IDs, and token usage when returned. Do not store API keys or unnecessary raw prompts.
- Use the Gemini Developer API free tier as the initial live model option, with model name configured server-side. Free-tier model availability and quotas can change; do not promise permanent free availability.
- Provide deterministic fixture-analysis mode so the complete demo works without model credentials or quota. Label it **Sample analysis**. Label provider results **AI analysis** and show provider/model.
- Map provider quota/rate exhaustion to a stable app error such as `MODEL_QUOTA_EXCEEDED`; show a clear UI message that the quota/rate limit was reached, evidence is saved, and fixture analysis remains available. Do not claim a reset time unless the provider supplies one. Distinguish quota/rate limit, invalid key, timeout, provider outage, and malformed response. Never automatically switch from a failed live analysis to sample analysis without telling the user.
- Show a disclosure before model submission. Use synthetic/redacted logs for demos: Google’s free-tier terms state submitted content may be used to improve its products. Avoid sensitive or production logs on the free tier.

### Required analysis response

```json
{
  "summary": "Short description of impact and observed behavior",
  "hypotheses": [
    {
      "title": "Possible cause",
      "explanation": "Why this may explain the symptoms",
      "confidence": "low | medium | high",
      "evidence_ids": ["ev-001"],
      "counter_evidence": ["Evidence or missing signal that weakens this explanation"]
    }
  ],
  "unknowns": ["What cannot be established from the supplied evidence"],
  "next_checks": ["A safe, concrete check for the engineer to perform"]
}
```

Rules: The model may cite only supplied evidence IDs. It must distinguish observed facts from hypotheses, mention when evidence is insufficient, avoid unsupported numerical probabilities, and suggest read-only checks. The UI must not present a confidence label as a calibrated probability.

### Initial integrations

- **Required for demo:** local JSON fixtures containing incidents and timestamped logs. No external account required.
- **Optional live source:** Grafana Loki HTTP API `query_range`, restricted to a configured base URL and read-only credentials. Query only the selected service and time window; enforce a result limit and request timeout. Do not accept arbitrary user-supplied URLs. A Loki connection is optional because hosted Loki setup and credentials can complicate a public demo.
- **AI provider:** Gemini Developer API free tier as the first optional hosted provider, invoked only by backend. Fixture analysis works with no key or when quota is exhausted. Re-check provider pricing, eligible models, data terms, and quotas before deployment.

## 6. Functional requirements

- **FR-1 Incident queue:** list seeded and user-created incidents with status, severity, service, and updated time.
- **FR-2 Incident details:** show description, service, severity, region, time window, and input mode.
- **FR-3 Evidence retrieval:** load fixture evidence or run a bounded Loki query; show retrieval status and errors.
- **FR-4 Analysis:** invoke fixture result or model adapter and persist the structured result.
- **FR-5 Evidence citations:** every cited evidence ID resolves to an actual displayed record. Invalid model citations are rejected or omitted and surfaced as a validation issue.
- **FR-6 Feedback:** save feedback and optional correction note with incident and analysis IDs.
- **FR-7 Demo reset:** restore seeded data through an explicit reset action.
- **FR-8 Honest state:** distinguish queued, collecting evidence, analyzing, completed, and failed states; distinguish demo output from live model output.

## 7. Backend shape (Go)

Keep the first backend as one Go service with clear packages/interfaces: `http`, `incidents`, `evidence`, `analysis`, and `storage`. No microservices or queue are needed for this synchronous MVP.

### Suggested API

- `GET /api/health` — health and mode (never expose secrets).
- `GET /api/incidents` — list incidents.
- `POST /api/incidents` — create incident.
- `GET /api/incidents/{id}` — incident detail.
- `POST /api/incidents/{id}/evidence` — retrieve fixture/Loki evidence for a time window.
- `POST /api/incidents/{id}/analyze` — analyze currently stored evidence; returns analysis ID and result.
- `GET /api/incidents/{id}/analyses/latest` — latest analysis.
- `POST /api/analyses/{analysisId}/feedback` — save helpful/correction feedback.
- `POST /api/demo/reset` — restore the authenticated user’s seeded fixture records; never reset other users’ data.
- `GET /api/auth/me` — return the authenticated user’s minimal profile.

Validate inputs, cap request sizes and time windows, use request contexts/timeouts, and return consistent JSON errors. Avoid storing credentials in incident records.

### Minimal data model

- `Incident`: ID, owner Auth0 subject (`auth0_sub`), title, description, service, severity, region, start/end time, status, source mode, created/updated timestamps.
- `Evidence`: ID, owner Auth0 subject, incident ID, source type, source name, timestamp, bounded excerpt, source reference/labels, retrieved timestamp.
- `Analysis`: ID, owner Auth0 subject, incident ID, provider/model or fixture label, structured result, evidence IDs, status, latency/token metadata if available, created timestamp.
- `Feedback`: ID, owner Auth0 subject, analysis ID, rating, optional note, created timestamp.

Use MongoDB Atlas for persistence. Store an Auth0 subject (`sub`) on user-owned records and enforce owner filtering in every query and mutation. Bundle deterministic fixtures as JSON; seed or copy them into the authenticated user’s scope. Add indexes for owner + created time and foreign/reference IDs as needed. Keep repositories behind interfaces. Use Atlas M0 for the learning/demo deployment; its free tier currently has limited shared resources and 512 MB storage, so keep evidence excerpts bounded and avoid treating it as production storage.

## 8. Frontend requirements

- Incident queue and selected incident detail.
- Incident creation form with service, severity, symptoms, and time range.
- **Collect evidence** and **Analyze incident** actions with visible loading and error states.
- Source mode badge: Fixture / Loki; analysis badge: Sample / AI plus provider/model when available.
- Finding summary and hypothesis cards with qualitative confidence.
- Evidence list with timestamps and expandable excerpts; citations in each hypothesis jump to/open matching evidence.
- Unknowns and safe next checks.
- Helpful / Needs correction feedback.
- Demo reset control.
- Responsive layout and accessible labels/focus states.

## 9. Demo package and setup

The repository should include:

- Go backend and lightweight frontend served by the backend or built as static assets.
- `docker-compose.yml` for an optional local Loki stack only if time permits; otherwise document connecting an existing Loki.
- `fixtures/incidents.json` plus log evidence for at least two scenarios: (A) deployment-related latency with clear corroborating clues; (B) queue backlog with ambiguous evidence.
- `.env.example` with names and dummy values only; `.gitignore` excludes `.env`, local logs, and generated secrets.
- README with prerequisites, local startup, Auth0 setup, Atlas setup, Gemini key setup, optional Loki setup, demo walkthrough, reset instructions, and known limitations.
- A short demo script (3–5 minutes) that shows one well-supported hypothesis and one uncertain case.

The demo must work with fixture evidence and deterministic sample analysis without Gemini or Loki credentials. Never imply sample output was generated by a live model. Auth0 is required for user accounts in the deployed MVP; local development can use a documented Auth0 development tenant.

## 10. Non-functional requirements

- **Safety:** read-only evidence integrations; no remediation tools or production writes.
- **Privacy:** send only selected incident context and capped log excerpts to the model; redact common secrets/tokens before model submission; show the user that AI analysis sends evidence to the configured provider.
- **Reliability:** timeouts and clear errors for Loki/model calls; preserve retrieved evidence on analysis failure.
- **Security baseline:** secrets only on server; restrict Loki host to configuration; bound evidence size and query duration; avoid logging sensitive content.
- **Transparency:** every claim should link to evidence or be explicitly marked as an inference/unknown.
- **Portability:** local demo can run on a laptop; deployable as one small Go service connected to MongoDB Atlas.

## 11. Acceptance checklist

- [ ] App runs locally using the documented command and seeded fixtures are available after sign-in.
- [ ] Auth0 Google sign-in works; protected API calls reject missing/invalid tokens.
- [ ] Every user-owned incident/evidence/analysis/feedback query is scoped to the authenticated Auth0 subject.
- [ ] User can create an incident and inspect its details.
- [ ] Evidence collection works in fixture mode without network credentials.
- [ ] Optional Loki query returns bounded records for a selected service/time window or reports a clear error.
- [ ] Analysis works deterministically without a Gemini key and is labeled as sample output.
- [ ] Gemini success is labeled AI analysis; quota/rate exhaustion produces a specific visible error and leaves fixture analysis available. Other provider errors are distinguishable.
- [ ] With a configured model key, analysis returns schema-valid output or a clear failure state.
- [ ] Every displayed citation points to a real evidence record.
- [ ] The ambiguous fixture causes the assistant to describe uncertainty and ask for a useful next check.
- [ ] Feedback and demo reset work.
- [ ] No API secret is present in frontend assets, repository, or client-visible API responses.

## 12. Phase-wise implementation plan

We will implement one phase at a time. At the start of each phase, agree on its goal and concepts; you make the code changes, and I help with task breakdowns, explanations, code review, and debugging. Move forward when the phase checkpoint is met. No phase requires handing implementation over.

### Phase 0 — Project setup and decisions

- Confirm repository layout, Go version, local run command, and configuration conventions.
- Create Atlas project and M0 cluster; configure database user, network access, and connection string locally.
- Create Auth0 tenant and application/API; enable Google sign-in and set localhost callback/logout/origin URLs.
- Create Gemini API key, select a currently free-tier eligible model, review free-tier data-use terms, and store the key locally outside source control.
- Write `.env.example` with names only; add `.env`, local logs, and secrets to `.gitignore`.

**Learn:** environment variables, secrets, Atlas connection/network allowlists, Auth0 application/API concepts, provider limits.  
**Checkpoint:** the Go app can be configured locally without any credentials committed.

### Phase 1 — Go service foundation

- Create Go module and one HTTP server.
- Add config loading/validation, health endpoint, JSON response/error format, request logging without sensitive payloads, and graceful shutdown.
- Serve a simple frontend from the Go app or establish the frontend development origin/CORS policy.

**Learn:** `net/http`, handlers, middleware, JSON, context cancellation, config, package boundaries.  
**Checkpoint:** server starts and health endpoint responds; configuration errors are readable.

### Phase 2 — MongoDB data layer and ownership model

- Connect to Atlas using the official Go driver and ping on startup/readiness.
- Define Incident, Evidence, Analysis, Feedback, and minimal UserProfile records.
- Add owner `auth0_sub` to user data; decide whether fixture records are copied per user or exposed as read-only shared fixtures.
- Implement repositories, indexes, validation, and CRUD operations first for incidents.

**Learn:** BSON, collections/documents, indexes, context-aware DB calls, connection pooling, repository pattern, document modeling and owner scoping.  
**Checkpoint:** create/list/read/update incidents in Atlas; each query is scoped by owner in repository design.

### Phase 3 — Auth0 Google sign-in and protected API

- Use the static frontend as an SPA with Auth0 Universal Login and Authorization Code Flow with PKCE; request an access token for the Go API. Keep API tokens in memory where feasible and follow the Auth0 SPA SDK guidance.
- Configure Auth0 API audience and JWT validation middleware for the Go API. Enable and configure the Google social connection in Auth0; keep provider client credentials in Auth0 configuration.
- Add `/api/auth/me`; protect incident APIs and derive `auth0_sub` only from validated claims.
- Verify unauthorized requests fail and signed-in users cannot access another user’s records.

**Learn:** OIDC, OAuth authorization-code flow with PKCE, JWT issuer/audience/signature/expiry, middleware, identity vs authorization.  
**Checkpoint:** sign in with Google; protected endpoints reject missing/invalid tokens and return only that user’s data.

### Phase 4 — Fixture evidence and deterministic analysis

- Add at least two reusable fixture scenarios: clear deployment-related latency and ambiguous queue backlog.
- Implement fixture evidence retrieval with bounded time window, stable evidence IDs, and source excerpts.
- Implement deterministic sample analyses and feedback persistence.

**Learn:** interfaces/adapters, domain types, deterministic behavior, data seeding, API contracts.  
**Checkpoint:** complete one investigation end to end without Loki or model credentials; citations resolve to fixture records.

### Phase 5 — Frontend connected to the backend

- Replace hardcoded prototype data with authenticated API calls.
- Add sign-in/sign-out state, incident list/create/detail, fixture selection, collect evidence, analyze, citations, feedback, and reset.
- Add loading, empty, unauthorized/session-expired, and API error states.

**Learn:** token handling, fetch/API integration, same-origin vs CORS, accessible interaction and state modeling.  
**Checkpoint:** signed-in user can complete the fixture flow from the browser and sees correct owner-specific data.

### Phase 6 — Gemini free-tier provider

- Add a provider interface and Gemini adapter on the Go server.
- Send only user-requested, bounded, redacted incident context and evidence; disclose provider/data handling.
- Request schema-constrained output, validate it in Go, and ensure all evidence IDs exist in the submitted evidence set.
- Map quota/rate limit to `MODEL_QUOTA_EXCEEDED`; distinguish invalid credentials, timeout, outage, refusal, malformed output, and quota. Preserve evidence and offer a separate button for sample analysis.
- Record provider/model, latency, and usage metadata when available; add request-size and per-user rate limits to protect the shared free quota.

**Learn:** HTTP clients, external API errors, structured output, prompt boundaries, redaction, quotas and cost controls.  
**Checkpoint:** live model answer is clearly labeled, citations validate, and simulated/provider quota errors show the correct UI message while fixture analysis still works.

### Phase 7 — Live Loki integration

- Configure one Loki base URL and read-only credentials on the backend; never accept arbitrary endpoints from a user.
- Build a bounded `query_range` adapter, with selected service/time range, result limit, timeout, and normalized evidence IDs.
- Present fixture vs live source clearly; handle no logs and connection/auth errors.

**Learn:** HTTP integration, LogQL selector basics, timestamp normalization, secret handling, query limits.  
**Implementation status:** adapter, server configuration, bounded read-only query, and source selection UI are implemented. The end-to-end checkpoint still requires a configured Loki endpoint and a real query.

**Checkpoint:** trigger a known event in your own app, retrieve its logs from Loki, and analyze them with source citations.

### Phase 8 — Deploy and portfolio demo

- Deploy the Go service and frontend; keep Atlas as managed persistence.
- Configure production callback/logout/origin URLs and secrets in host environment settings; use HTTPS.
- Document fixture demo (no model key required), live Gemini demo, optional Loki setup, data retention/reset, and known limitations.
- Walk through a supported case and an ambiguous case; show the quota error state without implying analysis succeeded.

**Learn:** deployment, TLS, environment secrets, database network policy, logs/health, demo storytelling.  
**Implementation status:** Docker packaging, Render Blueprint, platform `PORT` support, health check configuration, deployment notes, and a fixture-first demo walkthrough are implemented. The Blueprint prompts only for MongoDB/Auth0 values required at startup; Gemini and Loki remain optional. Go build and whitespace checks pass. The Docker image build could not be run because the local Docker daemon is not running. A live deployment, Auth0 callback update, and hosted end-to-end verification remain pending account-owner setup.

**Checkpoint:** pending. Deploy the Blueprint, configure Atlas network access and Auth0's exact HTTPS callback/logout/origin URLs, then verify sign-in, fixture evidence, sample analysis, and feedback at the public URL. Optional Gemini/Loki flows can be verified when those integrations are configured.

Render is the selected host for the learning/demo deployment because it supports this Go service, managed HTTPS, and a free web-service option with sleep-on-idle limitations. Recheck current limits before deploying. Do not use GitHub Pages for the app backend; it only hosts static files and cannot run the Go API.

## 13. Explicit MVP trade-offs

- Logs alone are enough to demonstrate evidence-grounded investigation; metrics, traces, and deployment APIs can follow.
- Fixture mode is essential for a reliable portfolio demo and remains available when Gemini quota is unavailable. Live Gemini and Loki integrations are explicit, optional runtime modes.
- The AI proposes and cites hypotheses, while an engineer verifies them.
- Do not promise production-grade root cause analysis. Present this as a learning/portfolio MVP with transparent limitations.
