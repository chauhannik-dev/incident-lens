# Incident Lens demo walkthrough

## Before the demo

- Confirm the app is deployed over HTTPS and `/api/health` returns `200`.
- Confirm the deployed Auth0 SPA allows the app's exact HTTPS URL in callback, logout, and web-origin settings.
- Confirm MongoDB Atlas network access allows the hosting service to connect. Keep database credentials in the host's environment settings.
- AI analysis and Loki are optional. Fixture evidence and sample analysis work without either integration.
- Use synthetic incident descriptions and logs. AI analysis sends the selected incident context and bounded evidence to the configured analysis service.

## 3–5 minute walkthrough

1. Open the app and sign in.
2. Choose **Load demo incidents**. Open the deployment latency incident and point out its service, time window, and Fixture source.
3. Choose **Collect evidence**, then **Run sample analysis**. Open a cited evidence record and show how its ID matches a hypothesis citation.
4. Explain the hypothesis as a lead for an engineer to verify, not a confirmed root cause. Show a safe next check and submit feedback.
5. Open the ambiguous queue incident, collect its evidence, and run sample analysis. Highlight the unknowns and the need for another check.
6. If AI analysis is configured, optionally run it and review the cited evidence. If Loki is configured, create a Loki incident only for a service and time range known to exist in that Loki instance.
7. Use **Reset demo incidents** to restore the signed-in user's fixtures.

## Known demo limitations

- Free hosting can sleep while idle, so the first request may take longer.
- Auth0, MongoDB Atlas, the AI service, and Loki each have separate availability and quota limits.
- Loki collection assumes a `service_name` label and currently returns at most 50 log records for a maximum 24-hour window.
- This is a learning/demo tool. AI hypotheses require human verification, and the app does not perform remediation.
