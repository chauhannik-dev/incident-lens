# Incident Lens demo walkthrough

## Before the demo

- Confirm the app is deployed over HTTPS and `/api/health` returns `200`.
- Confirm the deployed Auth0 SPA allows the app's exact HTTPS URL in callback, logout, and web-origin settings.
- Confirm MongoDB Atlas network access allows the hosting service to connect. Keep database credentials in the host's environment settings.
- AI analysis and Loki are optional. Fixture evidence and sample analysis work without either integration.
- Use synthetic incident descriptions and logs. AI analysis sends the selected incident context and bounded evidence to the configured analysis service.

## 3–5 minute walkthrough

1. Open the app and sign in.
2. Choose **Load demo incidents**. Open the deployment latency incident and read **Investigate this demo** in Overview to explain what the audience should look for.
3. Open **Evidence** and choose **Collect evidence**. Then open **Analysis** and choose **Run sample analysis**. Open a cited evidence record and show how its ID matches a hypothesis citation.
4. Explain the hypothesis as a lead for an engineer to verify, not a confirmed root cause. Show a safe next check and submit feedback.
5. Open the ambiguous queue incident, collect its evidence, and run sample analysis. Highlight the unknowns and the need for another check.
6. If AI analysis is configured, optionally run it and review the cited evidence. If Loki is configured, create a Loki incident only for a service and time range known to exist in that Loki instance.
7. Use **Reset demo incidents** to restore the signed-in user's fixtures.

## Demo evidence by incident

Choose **Load demo incidents** after updating the app to add any missing scenarios. Existing incidents and their saved evidence stay in place. Select a scenario, collect logs in **Evidence**, and run the sample in **Analysis**. The same scenarios are available at `/playground/`.

Each scenario includes 18 timestamped events spanning roughly two hours. The logs show normal operation, the onset and impact of the incident, healthy controls or competing signals, mitigation, and recovery checks. If you already collected the shorter demo logs, use **Collect evidence** again before running AI analysis. This creates a new snapshot and preserves previous analyses and their citations. In the playground, you can step through the events or choose **Reveal remaining events**.

All entries below are synthetic. The catalog, warehouse, routing, ledger, and webhook scenarios adapt the archived ecommerce, fintech, and SaaS fixtures from the [Incident Lens logs generator](https://github.com/chauhannik-dev/incident-lens/tree/96ffe2f/log-generator/fixtures).

| Incident | Evidence to open | What to check next |
| --- | --- | --- |
| Checkout latency after deployment | Release 2.4.1, p95 rising from 220 ms to 3.8 s, and requests waiting over 2 s for a database connection | Compare the pool configuration and utilization across the release. |
| Orders queue backlog | 1,200 messages queued, 110 published per minute, 40 processed per minute, and a worker restart | Compare publishing rate with healthy worker count. |
| Catalog search returns stale products | 132 s of index lag, a stale-product response, and p95 search latency of 1.28 s | Compare write volume with indexer throughput and check latency by cache hit or miss. |
| Warehouse sync delays fulfillment | 230 s of stock sync lag, 17 reservation conflicts, and a separate carrier-label HTTP 504 | Trace the stock update delay and check carrier latency independently. |
| Risk engine timeouts block order routing | 2 s risk-decision timeout, routing HTTP 503, and queue depth reaching 156 | Inspect risk-engine traces and resource usage around the first slow decision. |
| Ledger posting stalls on row locks | 920 ms row-lock wait, five exhausted write retries, a reconciliation mismatch, and a later zero delta | Identify the blocking transaction and compare reconciliation before and after the backlog drains. |
| Webhook retries overwhelm the delivery queue | Endpoint HTTP 429, retry queue depth of 7,200, and 83 dead-lettered deliveries | Check rate limits and retry behavior by endpoint. |
| Public API writes fail after key rotation | The rotated key gets HTTP 200 on `GET /v1/products` and `GET /v1/orders`, then HTTP 403 on `POST /v1/orders` and `POST /v1/refunds`. A key with the expected scopes still succeeds. | Compare the replacement key’s grants with the failing routes’ documented scopes. |
| Transactional emails stall after SMTP key rotation | SMTP `535 5.7.8` for a receipt and a verification email, 184 messages pending, then SMTP `235` and relay acceptance `250` after the worker reloads its key | Check key versions on each worker and follow the queued message IDs through delivery. |
| Login and signup fail during a DDoS incident | Edge DDoS alert, saturated auth capacity, login HTTP 503, signup HTTP 503, and recovery after edge mitigation | Compare edge and origin metrics by route, including successful requests and false positives. |

## Known demo limitations

- Free hosting can sleep while idle, so the first request may take longer.
- Auth0, MongoDB Atlas, the AI service, and Loki each have separate availability and quota limits.
- Loki collection assumes a `service_name` label and currently returns at most 50 log records for a maximum 24-hour window.
- This is a learning/demo tool. AI hypotheses require human verification, and the app does not perform remediation.
