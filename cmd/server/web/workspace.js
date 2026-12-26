let authClient;
let configuredLokiPublicUrl = "";
let sessionReady = false;

const message = document.querySelector("#message");
const signedOut = document.querySelector("#signed-out");
const signedIn = document.querySelector("#signed-in");
const activity = document.querySelector("#activity");
const pendingActivities = new Map();

function renderActivity() {
  activity.textContent = [...new Set(pendingActivities.values())].join(" · ");
  activity.hidden = pendingActivities.size === 0;
}

function beginActivity(label, button, ...relatedButtons) {
  const id = Symbol();
  pendingActivities.set(id, label);
  const buttons = button ? [button, ...relatedButtons] : [];
  const previousStates = buttons.map(control => control.disabled);
  buttons.forEach(control => { control.disabled = true; });
  button?.setAttribute("data-pending", "");
  renderActivity();
  return () => {
    pendingActivities.delete(id);
    buttons.forEach((control, index) => { control.disabled = previousStates[index]; });
    button?.removeAttribute("data-pending");
    renderActivity();
  };
}

function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  const button = document.querySelector("#theme-toggle");
  const nextTheme = theme === "dark" ? "light" : "dark";
  button.setAttribute("aria-label", `Switch to ${nextTheme} mode`);
  button.title = `Switch to ${nextTheme} mode`;
  button.textContent = theme === "dark" ? "☼" : "◐";
}

applyTheme(localStorage.getItem("incident-lens-theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"));
document.querySelector("#theme-toggle").addEventListener("click", () => {
  const theme = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
  localStorage.setItem("incident-lens-theme", theme);
  applyTheme(theme);
});

function showError(error) {
  message.textContent = error instanceof Error ? error.message : "Something went wrong.";
}

const confirmation = document.querySelector("#confirmation");

function confirmAction(title, description, action, destructive = false) {
  if (confirmation.open) return Promise.resolve(false);
  document.querySelector("#confirmation-title").textContent = title;
  document.querySelector("#confirmation-description").textContent = description;
  const button = document.querySelector("#confirmation-action");
  button.textContent = action;
  button.toggleAttribute("data-destructive", destructive);
  confirmation.returnValue = "";
  confirmation.showModal();
  return new Promise(resolve => {
    confirmation.addEventListener("close", () => resolve(confirmation.returnValue === "confirm"), { once: true });
  });
}

function setDefaultIncidentWindow(form) {
  const end = new Date();
  const start = new Date(end.getTime() - 30 * 60 * 1000);
  const toLocalInput = (date) => {
    const local = new Date(date.getTime() - date.getTimezoneOffset() * 60 * 1000);
    return local.toISOString().slice(0, 16);
  };
  form.elements.endsAt.value = toLocalInput(end);
  form.elements.startsAt.value = toLocalInput(start);
}

async function api(path, options = {}) {
  const token = await authClient.getTokenSilently();
  const response = await fetch(path, {
    ...options,
    headers: { Authorization: `Bearer ${token}`, ...(options.headers || {}) }
  });
  if (!response.ok) {
    const problem = await response.json().catch(() => ({}));
    throw new Error(problem.message || problem.error || `API request failed (${response.status}).`);
  }
  return response.status === 204 ? null : response.json();
}

let incidents = [];
let selectedIncident = null;
let selectedAnalysis = null;

function addTextItems(target, values) {
  target.replaceChildren();
  for (const value of values || []) {
    const item = document.createElement("li");
    item.textContent = value;
    target.append(item);
  }
}

let timelineEvidence = [];

function renderTimeline() {
  const list = document.querySelector("#timeline-events");
  list.replaceChildren();
  if (!selectedIncident) return;
  const events = [
    { kind: "window", time: selectedIncident.starts_at, text: "Incident window started" },
    { kind: "window", time: selectedIncident.ends_at, text: "Incident window ended" },
    ...(selectedIncident.changes || []).map(change => ({ kind: "deployment", time: change.at, text: change.title, url: change.url })),
    ...timelineEvidence.map(record => ({ kind: /^deploy\b/i.test(record.excerpt) ? "deployment" : ["metric", "trace"].includes(record.source_type) ? record.source_type : "log", time: record.timestamp, text: record.excerpt, id: record.id }))
  ];
  const firstLog = events.filter(event => event.kind === "log").sort((a, b) => Date.parse(a.time) - Date.parse(b.time))[0];
  const anchor = Date.parse(firstLog?.time || selectedIncident.starts_at);
  const recent = events.filter(event => event.kind === "deployment" && Date.parse(event.time) <= anchor)
    .sort((a, b) => Date.parse(b.time) - Date.parse(a.time))[0];
  document.querySelector("#change-correlation").textContent = recent
    ? recent.text + " · " + Math.round((anchor - Date.parse(recent.time)) / 60000) +
      " min before " + (firstLog ? "the first collected log" : "the incident window") + ". Timing alone cannot establish cause."
    : "";
  const filter = document.querySelector("#timeline-filter").value;
  for (const event of events.sort((a, b) => Date.parse(a.time) - Date.parse(b.time))) {
    if (filter && event.kind !== filter) continue;
    const row = document.createElement("li");
    const time = document.createElement("time");
    time.dateTime = event.time;
    time.textContent = new Date(event.time).toLocaleString() + " · " + event.kind;
    const title = document.createElement(event.id || event.url ? "a" : "span");
    if (event.url) { title.href = event.url; title.target = "_blank"; title.rel = "noopener noreferrer"; }
    title.textContent = event.text;
    if (event.id) {
      title.href = "#evidence-" + event.id;
      title.addEventListener("click", event => {
        event.preventDefault();
        renderEvidence(timelineEvidence);
        openEvidence(title.hash.slice(1));
      });
    }
    row.append(time, title);
    list.append(row);
  }
  if (!list.children.length) list.textContent = "No events match this filter.";
}

document.querySelector("#timeline-filter").addEventListener("change", renderTimeline);
document.querySelector("#github-deployments").addEventListener("submit", async event => {
  event.preventDefault();
  const incident = selectedIncident;
  const repository = event.currentTarget.elements.repository.value.trim();
  const button = event.submitter;
  const list = document.querySelector("#github-deployment-results");
  const finish = beginActivity("Finding GitHub deployments…", button);
  try {
    const deployments = await api("/api/incidents/" + incident.id + "/github-deployments?repository=" + encodeURIComponent(repository));
    if (selectedIncident !== incident) return;
    list.replaceChildren();
    for (const deployment of deployments) {
      const row = document.createElement("li");
      const use = document.createElement("button");
      use.type = "button";
      use.className = "secondary";
      use.textContent = "Use " + deployment.title + " · " + new Date(deployment.at).toLocaleString();
      use.addEventListener("click", () => {
        const form = document.querySelector("#add-change");
        const at = new Date(deployment.at);
        form.elements.title.value = deployment.title;
        form.elements.at.value = new Date(at.getTime() - at.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
        form.elements.url.value = deployment.url;
      });
      row.append(use);
      list.append(row);
    }
    if (!deployments.length) list.textContent = "No recent deployment records near this incident.";
  } catch (error) { if (selectedIncident === incident) list.textContent = error.message; }
  finally { finish(); }
});

document.querySelector("#add-change").addEventListener("submit", async event => {
  event.preventDefault();
  const form = event.currentTarget;
  const incident = selectedIncident;
  const data = new FormData(form);
  const payload = { title: data.get("title"), at: new Date(data.get("at")).toISOString(), url: data.get("url") };
  const button = form.querySelector("button");
  const finish = beginActivity("Saving deployment…", button);
  try {
    const change = await api("/api/incidents/" + incident.id + "/changes", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload)
    });
    if (selectedIncident === incident) {
      incident.changes = [...(incident.changes || []), change].slice(-100);
      form.reset();
      renderTimeline();
    }
  } catch (error) { showError(error); }
  finally { finish(); }
});

document.querySelector("#telemetry-import").addEventListener("submit", async event => {
  event.preventDefault();
  const incident = selectedIncident;
  const form = event.currentTarget;
  const button = event.submitter;
  const finish = beginActivity("Importing telemetry…", button);
  try {
    const observations = JSON.parse(form.elements.observations.value);
    const data = await api("/api/incidents/" + incident.id + "/telemetry", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(observations)
    });
    if (selectedIncident !== incident) return;
    renderEvidence(data.evidence);
    message.textContent = "Telemetry saved in a new evidence snapshot.";
  } catch (error) { showError(error); }
  finally { finish(); }
});

function renderDependencies(records) {
  const output = document.querySelector("#dependency-map");
  const summary = document.querySelector("#blast-radius");
  output.replaceChildren();
  const edges = new Map();
  for (const record of records) {
    if (record.source_type !== "trace" || !record.labels?.from || !record.labels?.to) continue;
    const { from, to, outcome } = record.labels;
    const key = from + " → " + to;
    if (!edges.has(key)) edges.set(key, { from, to, failed: [], healthy: [] });
    const edge = edges.get(key);
    (outcome === "error" ? edge.failed : edge.healthy).push(record);
  }
  const affected = new Set();
  const root = selectedIncident?.service;
  if (root) {
    // Follow observed failing calls upstream to callers and downstream to dependencies.
    for (const direction of ["from", "to"]) {
      const visited = new Set([root]);
      const queue = [root];
      for (const service of queue) {
        for (const edge of edges.values()) {
          if (!edge.failed.length || edge[direction] !== service) continue;
          const neighbor = direction === "from" ? edge.to : edge.from;
          if (visited.has(neighbor)) continue;
          visited.add(neighbor);
          affected.add(neighbor);
          queue.push(neighbor);
        }
      }
    }
  }
  summary.textContent = edges.size === 0 ? "Import traces to see observed calls." :
    affected.size > 0 ? "Services connected by failing calls to " + root + ": " + [...affected].sort().join(", ") :
    "No failing paths from or to " + root + " in this snapshot.";
  for (const [label, edge] of edges) {
    const row = document.createElement("li");
    const title = document.createElement("strong");
    title.textContent = label + " · " + edge.failed.length + " failed / " + (edge.failed.length + edge.healthy.length) + " observed";
    row.append(title);
    for (const record of [...edge.failed, ...edge.healthy]) {
      const link = document.createElement("a");
      link.href = "#evidence-" + record.id;
      link.textContent = record.labels.outcome === "error" ? " Failed trace" : " Successful trace";
      link.addEventListener("click", event => { event.preventDefault(); openEvidence(event.currentTarget.hash.slice(1)); });
      row.append(link);
    }
    output.append(row);
  }
}

function renderEvidence(values, snapshot = "") {
  if (!snapshot) {
    timelineEvidence = values || [];
    renderTimeline();
    document.querySelector("#overview-evidence").textContent = timelineEvidence.length + " records";
  }
  renderDependencies(values || []);
  document.querySelector("#latest-evidence").hidden = !snapshot;
  document.querySelector("#evidence-context").textContent = snapshot || (timelineEvidence.length + " records in the latest collection");
  const list = document.querySelector("#evidence");
  list.replaceChildren();
  for (const record of values || []) {
    const item = document.createElement("li");
    item.id = `evidence-${record.id}`;
    item.tabIndex = -1;
    const time = document.createElement("time");
    time.dateTime = record.timestamp;
    time.textContent = new Date(record.timestamp).toLocaleString() + " · " + record.source_type;
    const excerpt = document.createElement("pre");
    excerpt.textContent = record.excerpt;
    item.append(time, excerpt);
    list.append(item);
  }
  if (!values || values.length === 0) list.textContent = "No evidence collected yet.";
}

function renderAnalysis(item) {
  selectedAnalysis = item;
  document.querySelector("#draft-postmortem").disabled = !item;
  const section = document.querySelector("#analysis");
  section.hidden = !item;
  document.querySelector("#analysis-empty").hidden = Boolean(item);
  document.querySelector("#overview-analysis").textContent = item ? (item.provider === "fixture" ? "Sample analysis" : "AI analysis") : "No analysis yet";
  if (!item) return;
  document.querySelector("#analysis-heading").textContent = item.provider === "fixture" ? "SAMPLE ANALYSIS" : "AI ANALYSIS";
  document.querySelector("#analysis-summary").textContent = item.result.summary;
  const hypotheses = document.querySelector("#hypotheses");
  hypotheses.replaceChildren();
  for (const [index, hypothesis] of item.result.hypotheses.entries()) {
    const card = document.createElement("section");
    card.className = "finding-card";
    const title = document.createElement("h4");
    title.textContent = `${hypothesis.title} (${hypothesis.confidence} confidence)`;
    const explanation = document.createElement("p");
    explanation.textContent = hypothesis.explanation;
    const citations = document.createElement("p");
    citations.textContent = "Evidence: ";
    for (const [citationIndex, id] of hypothesis.evidence_ids.entries()) {
      const link = document.createElement("a");
      link.href = `#evidence-${id}`;
      link.textContent = "Record " + (citationIndex + 1);
      link.className = "citation";
      link.title = id;
      link.addEventListener("click", async (event) => {
        event.preventDefault();
        const incident = selectedIncident;
        const finish = beginActivity("Loading cited evidence…");
        try {
          const data = await api(`/api/incidents/${incident.id}/analyses/${item.id}/evidence`);
          if (selectedIncident !== incident) return;
          renderEvidence(data.evidence, "Snapshot from " + new Date(item.created_at).toLocaleString());
          openEvidence("evidence-" + id);
        } catch (error) { if (selectedIncident === incident) showError(error); }
        finally { finish(); }
      });
      citations.append(link);
    }
    card.append(title, explanation, citations);
    addTextItemsToCard(card, "Counter-evidence", hypothesis.counter_evidence);
    const reviewForm = document.createElement("form");
    const status = document.createElement("select");
    status.setAttribute("aria-label", "Hypothesis review status");
    for (const value of ["investigating", "supported", "rejected", "confirmed", "inconclusive"]) {
      status.add(new Option(value, value));
    }
    status.value = hypothesis.review?.status || "investigating";
    const note = document.createElement("textarea");
    note.setAttribute("aria-label", "Verification notes");
    note.placeholder = "What did you check and find?";
    note.maxLength = 1000;
    note.value = hypothesis.review?.note || "";
    const counter = document.createElement("select");
    counter.setAttribute("aria-label", "Contradicting evidence citation");
    counter.add(new Option("No contradicting citation", ""));
    for (const id of item.evidence_ids) counter.add(new Option("Counter-evidence " + id, id));
    const existing = hypothesis.review?.counter_evidence_id;
    if (existing && existing !== "000000000000000000000000") counter.value = existing;
    const save = document.createElement("button");
    save.className = "secondary";
    save.textContent = "Save verification";
    reviewForm.append(status, note, counter, save);
    reviewForm.addEventListener("submit", async event => {
      event.preventDefault();
      const finish = beginActivity("Saving verification…", save);
      try {
        const review = { status: status.value, note: note.value };
        if (counter.value) review.counter_evidence_id = counter.value;
        hypothesis.review = await api("/api/analyses/" + item.id + "/hypotheses/" + index + "/review", {
          method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(review)
        });
        message.textContent = "Hypothesis verification saved.";
      } catch (error) { showError(error); }
      finally { finish(); }
    });
    card.append(reviewForm);
    hypotheses.append(card);
  }
  addTextItems(document.querySelector("#unknowns"), item.result.unknowns);
  addTextItems(document.querySelector("#next-checks"), item.result.next_checks);
}

function addTextItemsToCard(card, headingText, values) {
  if (!values || values.length === 0) return;
  const heading = document.createElement("h5");
  heading.textContent = headingText;
  const list = document.createElement("ul");
  for (const value of values) {
    const item = document.createElement("li");
    item.textContent = value;
    list.append(item);
  }
  card.append(heading, list);
}

let queueRequest = 0;

async function loadIncidents() {
  const request = ++queueRequest;
  const finish = beginActivity("Fetching incidents…");
  const list = document.querySelector("#incidents");
  const loading = document.querySelector("#queue-loading");
  list.setAttribute("aria-busy", "true");
  loading.hidden = incidents.length > 0;
  try {
    const items = await api("/api/incidents");
    if (request === queueRequest) {
      incidents = items;
      loading.hidden = true;
      renderQueue();
    }
  } finally {
    if (request === queueRequest) {
      loading.hidden = true;
      list.removeAttribute("aria-busy");
    }
    finish();
  }
}

function renderQueue() {
  const query = document.querySelector("#incident-search").value.toLowerCase().trim();
  const severity = document.querySelector("#severity-filter").value;
  const matching = incidents.filter(incident =>
    (!severity || incident.severity === severity) &&
    (incident.title + " " + incident.service).toLowerCase().includes(query)
  );
  const list = document.querySelector("#incidents");
  list.replaceChildren();
  document.querySelector("#incident-count").textContent = matching.length + " of " + incidents.length + (incidents.length === 1 ? " incident" : " incidents");
  for (const incident of matching) {
    const item = document.createElement("li");
    const row = document.createElement("a");
    row.className = "incident-row";
    row.href = incidentRoute(incident.id, "overview");
    const titleCell = document.createElement("span");
    const title = document.createElement("strong");
    title.textContent = incident.title;
    const service = document.createElement("small");
    service.textContent = incident.service;
    titleCell.append(title, service);
    const severity = document.createElement("span");
    severity.className = "pill severity";
    severity.dataset.severity = incident.severity;
    severity.textContent = incident.severity;
    const status = document.createElement("span");
    status.className = "pill";
    status.textContent = incident.status;
    const source = document.createElement("span");
    source.className = "row-source";
    source.textContent = incident.source_mode === "loki" ? "Live Loki" : "Fixture";
    const arrow = document.createElement("span");
    arrow.className = "row-arrow";
    arrow.textContent = "→";
    arrow.setAttribute("aria-hidden", "true");
    row.append(titleCell, severity, status, source, arrow);
    item.append(row);
    list.append(item);
  }
  if (!matching.length && document.querySelector("#queue-loading").hidden) {
    const item = document.createElement("li");
    item.className = "empty-state";
    item.textContent = incidents.length ? "No incidents match these filters." : "No incidents yet. Load demo incidents or create one.";
    list.append(item);
  }
}

document.querySelector("#incident-search").addEventListener("input", renderQueue);
document.querySelector("#severity-filter").addEventListener("change", renderQueue);

let analysisRuns = [];

async function loadRuns(incident) {
  const runs = await api("/api/incidents/" + incident.id + "/analyses");
  if (selectedIncident !== incident) return;
  analysisRuns = runs;
  for (const selector of ["#history-first", "#history-second"]) {
    const select = document.querySelector(selector);
    select.replaceChildren(...runs.map(run => new Option(
      new Date(run.created_at).toLocaleString() + " · " + run.provider, run.id
    )));
  }
  document.querySelector("#history-second").selectedIndex = runs.length > 1 ? 1 : -1;
  document.querySelector("#compare-runs").disabled = runs.length < 2;
  document.querySelector("#run-comparison").textContent = runs.length < 2 ? "Run two analyses to compare them." : "";
}

document.querySelector("#compare-runs").addEventListener("click", () => {
  const output = document.querySelector("#run-comparison");
  output.replaceChildren();
  for (const selector of ["#history-first", "#history-second"]) {
    const run = analysisRuns.find(item => item.id === document.querySelector(selector).value);
    if (!run) continue;
    const card = document.createElement("section");
    const time = document.createElement("h4");
    time.textContent = new Date(run.created_at).toLocaleString() + " · " + run.provider;
    const summary = document.createElement("p");
    summary.textContent = run.result.summary;
    card.append(time, summary);
    addTextItemsToCard(card, "Hypotheses", run.result.hypotheses.map(h => h.title + " (" + h.confidence + ")"));
    addTextItemsToCard(card, "Unknowns", run.result.unknowns);
    output.append(card);
  }
});

document.querySelector("#refresh-evidence").addEventListener("click", async (event) => {
  const incident = selectedIncident;
  const button = event.currentTarget;
  const finish = beginActivity("Refreshing evidence…", button);
  try {
    const data = await api("/api/incidents/" + incident.id + "/evidence?refresh=true", { method: "POST" });
    if (selectedIncident !== incident) return;
    renderEvidence(data.evidence);
    openEvidence();
    message.textContent = "Collected " + data.count + " records in a new snapshot.";
  } catch (error) { showError(error); }
  finally { finish(); }
});

const postmortem = document.querySelector("#postmortem-text");
const approvedPostmortem = document.querySelector("#postmortem-approved");
document.querySelector("#draft-postmortem").addEventListener("click", async () => {
  const incident = selectedIncident;
  const run = selectedAnalysis;
  if (!run) return;
  if (postmortem.value.trim() && !await confirmAction(
    "Replace postmortem draft?",
    "The editor contents will be replaced with a new draft from the selected analysis.",
    "Replace draft",
    true
  )) return;
  if (selectedIncident !== incident || selectedAnalysis !== run) return;
  const confirmed = run.result.hypotheses.filter(hypothesis => hypothesis.review?.status === "confirmed");
  const list = values => values.map(value => "- " + value).join("\n");
  postmortem.value = [
    "# " + selectedIncident.title,
    "## Summary\n" + run.result.summary + "\n\nAnalysis source: " + run.provider + " (" + run.id + ")",
    "## Customer impact\n[Add affected users and impact.]",
    "## Timeline\n" + list([
      selectedIncident.starts_at + " · Window start",
      ...(selectedIncident.changes || []).map(change => change.at + " · " + change.title),
      selectedIncident.ends_at + " · Window end"
    ].sort()),
    "## Engineer-confirmed findings\n" + (list(confirmed.map(h => h.title + " — " + h.review.note)) || "[No findings confirmed.]"),
    "## Hypotheses and unknowns\n" + list([
      ...run.result.hypotheses.filter(h => h.review?.status !== "confirmed").map(h => h.title + " (" + (h.review?.status || "unverified") + ")"),
      ...run.result.unknowns
    ]),
    "## Resolution\n[Describe the recovery steps and how recovery was verified.]",
    "## Follow-up checks\n" + list(run.result.next_checks),
    "## Evidence IDs\n" + list(run.evidence_ids)
  ].join("\n\n");
  approvedPostmortem.checked = false;
});

document.querySelector("#postmortem-form").addEventListener("submit", async event => {
  event.preventDefault();
  const incident = selectedIncident;
  const markdown = postmortem.value;
  if (!approvedPostmortem.checked) return;
  const button = event.submitter;
  const finish = beginActivity("Saving postmortem…", button);
  try {
    await api("/api/incidents/" + incident.id + "/postmortem", {
      method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ markdown })
    });
    if (selectedIncident === incident) {
      incident.postmortem = markdown;
      incident.status = "completed";
      const status = [...document.querySelectorAll("#incident-meta .pill")][2];
      status.textContent = "completed";
      renderQueue();
      message.textContent = "Postmortem saved and incident marked completed.";
    }
  } catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#export-postmortem").addEventListener("click", () => {
  if (!postmortem.value.trim()) return;
  const url = URL.createObjectURL(new Blob([postmortem.value], { type: "text/markdown" }));
  const download = document.createElement("a");
  download.href = url;
  download.download = "postmortem-" + selectedIncident.id + ".md";
  download.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
});

function renderEvaluation(report) {
  if (!Array.isArray(report)) throw new Error("Expected an evaluation report array.");
  const list = document.querySelector("#evaluation-results");
  list.replaceChildren();
  for (const row of report) {
    const item = document.createElement("li");
    item.textContent = row.scenario + " · " + (row.error ||
      "Top 1 / top 3 match: " + (row.top_one ? "yes" : "no") + " / " + (row.top_three ? "yes" : "no") +
      " · Valid citations: " + row.valid_citations + "/" + row.total_citations +
      " · Expected citations: " + row.expected_citations + "/" + row.total_citations +
      " · " + row.latency_ms + " ms · " + row.input_tokens + " input / " + row.output_tokens + " output tokens");
    list.append(item);
  }
}

document.querySelector("#run-evaluation").addEventListener("click", async event => {
  const finish = beginActivity("Running sample evaluation…", event.currentTarget);
  try { renderEvaluation(await api("/api/evaluation/sample")); }
  catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#evaluation-file").addEventListener("change", async event => {
  const file = event.currentTarget.files[0];
  if (!file) return;
  const finish = beginActivity("Reading evaluation report…");
  try {
    if (file.size > 65536) throw new Error("Evaluation report must be smaller than 64 KiB.");
    renderEvaluation(JSON.parse(await file.text()));
  } catch (error) { showError(error); }
  finally { finish(); }
});

async function loadMemory(incident) {
  const list = document.querySelector("#memory-results");
  list.textContent = "Searching resolved incidents…";
  try {
    const matches = await api("/api/incidents/" + incident.id + "/similar");
    if (selectedIncident !== incident) return;
    list.replaceChildren();
    for (const match of matches) {
      const row = document.createElement("li");
      const open = document.createElement("button");
      open.type = "button";
      open.className = "secondary";
      open.textContent = match.incident.title;
      open.addEventListener("click", () => { window.location.hash = incidentRoute(match.incident.id, "overview"); });
      const reason = document.createElement("p");
      reason.textContent = [match.same_service ? "Same service" : "", ...match.matched_terms].filter(Boolean).join(" · ");
      row.append(open, reason);
      list.append(row);
    }
    if (!matches.length) list.textContent = "No matching resolved incidents with saved postmortems.";
  } catch (error) { if (selectedIncident === incident) list.textContent = error.message; }
}

let pendingEvidenceFocus = "";
const views = new Set(["overview", "timeline", "evidence", "analysis", "postmortem"]);

function incidentRoute(id, view) {
  return "#incident/" + id + "/" + view;
}

function showPage(page) {
  document.querySelector("#queue-page").hidden = page !== "incidents";
  document.querySelector("#evaluation-page").hidden = page !== "evaluation";
  document.querySelector("#workspace").hidden = page !== "incident" && page !== "new";
  document.querySelector("#details").hidden = page !== "incident";
  document.querySelector("#create-incident").hidden = page !== "new";
  for (const link of document.querySelectorAll("[data-area]")) {
    if (link.dataset.area === (page === "evaluation" ? "evaluation" : "incidents")) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
}

function showIncidentView(view) {
  for (const panel of document.querySelectorAll("[data-panel]")) {
    panel.hidden = panel.dataset.panel !== view;
  }
  for (const link of document.querySelectorAll("#incident-nav [data-view]")) {
    if (link.dataset.view === view) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  if (view === "evidence" && pendingEvidenceFocus) {
    const record = document.getElementById(pendingEvidenceFocus);
    pendingEvidenceFocus = "";
    record?.focus({ preventScroll: true });
    record?.scrollIntoView({ block: "center" });
    return;
  }
  window.scrollTo(0, 0);
}

function openEvidence(recordID = "") {
  pendingEvidenceFocus = recordID;
  const route = incidentRoute(selectedIncident.id, "evidence");
  if (window.location.hash === route) showIncidentView("evidence");
  else window.location.hash = route;
}

document.querySelector("#latest-evidence").addEventListener("click", () => renderEvidence(timelineEvidence));

async function selectIncident(incident) {
  selectedIncident = incident;
  for (const link of document.querySelectorAll("#details [data-view]")) {
    link.href = incidentRoute(incident.id, link.dataset.view);
  }
  for (const disclosure of document.querySelectorAll("#details details")) disclosure.open = false;
  for (const selector of ["#telemetry-import", "#add-change", "#github-deployments"]) document.querySelector(selector).reset();
  document.querySelector("#github-deployment-results").replaceChildren();
  document.querySelector("#run-comparison").replaceChildren();
  for (const selector of ["#history-first", "#history-second"]) document.querySelector(selector).replaceChildren();
  document.querySelector("#compare-runs").disabled = true;
  document.querySelector("#timeline-filter").value = "";
  document.querySelector("#telemetry-import").elements.observations.placeholder = JSON.stringify([
    { kind: "metric", at: incident.starts_at, observation: "Checkout p95 latency reached 3800 ms" },
    { kind: "trace", at: incident.starts_at, observation: "Connection acquisition timed out", from: incident.service, to: "database", outcome: "error" }
  ], null, 2);
  postmortem.value = incident.postmortem || "";
  approvedPostmortem.checked = false;
  renderAnalysis(null);
  renderEvidence([]);
  document.querySelector("#incident-title").textContent = incident.title;
  document.querySelector("#incident-description").textContent = incident.description;
  document.querySelector("#demo-guide-context").textContent = incident.demo_guide || "";
  document.querySelector("#demo-guide").hidden = !incident.demo_guide;
  document.querySelector("#incident-window").textContent =
    new Date(incident.starts_at).toLocaleString() + " – " + new Date(incident.ends_at).toLocaleTimeString();
  const meta = document.querySelector("#incident-meta");
  meta.replaceChildren();
  for (const value of [incident.service, incident.severity, incident.status, incident.source_mode === "loki" ? "Live Loki" : "Fixture"]) {
    const pill = document.createElement("span");
    pill.className = "pill";
    pill.textContent = value;
    if (value === incident.severity) pill.dataset.severity = value;
    meta.append(pill);
  }
  const evidenceRequest = api("/api/incidents/" + incident.id + "/evidence").then(data => {
    if (selectedIncident === incident) renderEvidence(data.evidence);
  });
  const historyRequest = loadRuns(incident).then(() => {
    if (selectedIncident === incident) renderAnalysis(analysisRuns[0] || null);
  });
  const results = await Promise.allSettled([evidenceRequest, historyRequest, loadMemory(incident)]);
  const failed = results.find(result => result.status === "rejected");
  if (failed) throw failed.reason;
}

async function renderRoute() {
  if (!sessionReady) return;
  const route = window.location.hash.slice(1);
  const match = /^incident\/([a-f0-9]{24})\/([a-z]+)$/.exec(route);
  message.textContent = "";
  if (match && views.has(match[2])) {
    const incident = incidents.find(item => item.id === match[1]);
    if (!incident) {
      showPage("incidents");
      showError(new Error("This incident is unavailable."));
      return;
    }
    showPage("incident");
    const changed = selectedIncident !== incident;
    const finish = changed ? beginActivity("Loading incident details…") : null;
    const loading = changed ? selectIncident(incident) : Promise.resolve();
    showIncidentView(match[2]);
    if (changed) document.querySelector("#incident-title").focus({ preventScroll: true });
    try { await loading; } catch (error) { if (selectedIncident === incident) showError(error); }
    finally { finish?.(); }
    return;
  }
  selectedIncident = null;
  pendingEvidenceFocus = "";
  showPage(route === "evaluation" ? "evaluation" : route === "new" ? "new" : "incidents");
  window.scrollTo(0, 0);
  if (route === "new") {
    const form = document.querySelector("#create-incident");
    form.elements.loki_url.value = configuredLokiPublicUrl;
    document.querySelector("#loki-url-field").hidden = form.elements.source_mode.value !== "loki";
    document.querySelector("#loki-time-help").hidden = form.elements.source_mode.value !== "loki";
    setDefaultIncidentWindow(form);
    form.elements.title.focus();
  }
}

window.addEventListener("hashchange", () => {
  if (confirmation.open) confirmation.close("cancel");
  renderRoute();
});

async function renderSession() {
  const authenticated = await authClient.isAuthenticated();
  signedOut.hidden = authenticated;
  signedIn.hidden = !authenticated;
  document.querySelector("#logout").hidden = !authenticated;
  if (!authenticated) {
    message.textContent = "Sign in to view your incidents.";
    return;
  }
  const user = await authClient.getUser();
  document.querySelector("#user").textContent = `Signed in as ${user.name || user.email || "user"}`;
  await loadIncidents();
  sessionReady = true;
  await renderRoute();
}

async function start() {
  const finish = beginActivity("Loading workspace…");
  try {
    const response = await fetch("/api/auth/config");
    if (!response.ok) throw new Error("Could not load sign-in configuration.");
    const config = await response.json();
    const lokiOption = document.querySelector("#loki-option");
    lokiOption.disabled = !config.lokiEnabled;
    lokiOption.textContent = config.lokiEnabled ? "Live Loki" : "Live Loki (not configured)";
    configuredLokiPublicUrl = config.lokiPublicUrl || "";
    document.querySelector('#loki-url-field input').value = configuredLokiPublicUrl;
    authClient = await auth0.createAuth0Client({
      domain: config.domain,
      clientId: config.clientId,
      authorizationParams: {
        redirect_uri: window.location.origin,
        audience: config.audience,
        scope: "openid profile email offline_access"
      },
      cacheLocation: "localstorage",
      useRefreshTokens: true
    });
    document.querySelector("#analyze-ai").hidden = !config.aiEnabled;
    if (window.location.search.includes("code=") && window.location.search.includes("state=")) {
      await authClient.handleRedirectCallback();
      window.history.replaceState({}, document.title, window.location.pathname);
    }
    await renderSession();
  } catch (error) {
    showError(error);
  } finally { finish(); }
}

document.querySelector("#login").addEventListener("click", async event => {
  const finish = beginActivity("Opening sign-in…", event.currentTarget);
  try { await authClient.loginWithRedirect(); } catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#signup").addEventListener("click", async (event) => {
  event.preventDefault();
  const finish = beginActivity("Opening sign-up…");
  try { await authClient.loginWithRedirect({ authorizationParams: { screen_hint: "signup" } }); } catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#logout").addEventListener("click", async event => {
  const finish = beginActivity("Signing out…", event.currentTarget);
  try { await authClient.logout({ logoutParams: { returnTo: window.location.origin } }); } catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#seed").addEventListener("click", async event => {
  const finish = beginActivity("Loading demo incidents…", event.currentTarget, document.querySelector("#reset"));
  try {
    await api("/api/demo/seed", { method: "POST" });
    await loadIncidents();
    message.textContent = "Demo incidents are ready.";
  } catch (error) { showError(error); }
  finally { finish(); }
});
document.querySelector("#reset").addEventListener("click", async event => {
  const button = event.currentTarget;
  if (!await confirmAction(
    "Reset demo data?",
    "This recreates the demo incidents and clears their saved evidence and analyses.",
    "Reset demo data",
    true
  )) return;
  const finish = beginActivity("Resetting demo data…", button, document.querySelector("#seed"));
  try {
    await api("/api/demo/reset", { method: "POST" });
    await loadIncidents();
    button.closest("details").open = false;
    message.textContent = "Your demo incidents were reset.";
  } catch (error) { showError(error); }
  finally { finish(); }
});

document.querySelector("#collect").addEventListener("click", async event => {
  const incident = selectedIncident;
  const button = event.currentTarget;
  const finish = beginActivity("Collecting evidence…", button);
  try {
    const data = await api("/api/incidents/" + incident.id + "/evidence", { method: "POST" });
    if (selectedIncident !== incident) return;
    renderEvidence(data.evidence);
    message.textContent = "Collected " + data.count + " records.";
  } catch (error) { if (selectedIncident === incident) showError(error); }
  finally { finish(); }
});

async function runAnalysis(mode) {
  const incident = selectedIncident;
  const sample = document.querySelector("#analyze");
  const ai = document.querySelector("#analyze-ai");
  if (!incident || sample.disabled || ai.disabled) return;
  const finish = mode === "ai"
    ? beginActivity("Running AI analysis…", ai, sample)
    : beginActivity("Running sample analysis…", sample, ai);
  message.textContent = "";
  try {
    const item = await api("/api/incidents/" + incident.id + "/analyze", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ mode })
    });
    if (selectedIncident !== incident) return;
    renderAnalysis(item);
    await loadRuns(incident);
    if (selectedIncident === incident) message.textContent = "Analysis complete. Review the cited records.";
  } catch (error) { if (selectedIncident === incident) showError(error); }
  finally { finish(); }
}

document.querySelector("#analyze").addEventListener("click", () => runAnalysis("sample"));
document.querySelector("#analyze-ai").addEventListener("click", async () => {
  const incident = selectedIncident;
  const confirmed = await confirmAction(
    "Run AI analysis?",
    "The incident description and selected evidence excerpts are sent to the configured AI service. Use synthetic or redacted logs. This uses one of your daily AI attempts.",
    "Run AI analysis"
  );
  if (confirmed && selectedIncident === incident) await runAnalysis("ai");
});
document.querySelector("#helpful").addEventListener("click", () => saveFeedback("helpful"));
document.querySelector("#correction").addEventListener("click", () => saveFeedback("needs_correction"));
document.querySelector("#create-incident").addEventListener("submit", async (event) => {
  event.preventDefault();
  const formElement = event.currentTarget;
  const form = new FormData(formElement);
  const payload = {
    title: form.get("title"), description: form.get("description"), service: form.get("service"),
    source_mode: form.get("source_mode"),
    loki_url: form.get("source_mode") === "loki" ? form.get("loki_url") : "",
    severity: form.get("severity"), starts_at: new Date(form.get("startsAt")).toISOString(),
    ends_at: new Date(form.get("endsAt")).toISOString()
  };
  const finish = beginActivity("Creating incident…", event.submitter);
  try {
    const incident = await api("/api/incidents", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
    formElement.reset();
    formElement.hidden = true;
    await loadIncidents();
    window.location.hash = incidentRoute(incident.id, "overview");
  } catch (error) { showError(error); }
  finally { finish(); }
});

document.querySelector("#new-incident").addEventListener("click", () => { window.location.hash = "#new"; });
document.querySelector("#source-mode").addEventListener("change", (event) => {
  document.querySelector("#loki-url-field").hidden = event.target.value !== "loki";
  document.querySelector("#loki-time-help").hidden = event.target.value !== "loki";
  if (event.target.value === "loki") setDefaultIncidentWindow(document.querySelector("#create-incident"));
});
document.querySelector("#cancel-create").addEventListener("click", () => { window.location.hash = "#incidents"; });

async function saveFeedback(rating) {
  if (!selectedAnalysis) return;
  const helpful = document.querySelector("#helpful");
  const correction = document.querySelector("#correction");
  const [button, other] = rating === "helpful" ? [helpful, correction] : [correction, helpful];
  const finish = beginActivity("Saving feedback…", button, other);
  try {
    await api(`/api/analyses/${selectedAnalysis.id}/feedback`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ rating }) });
    message.textContent = "Thanks, your feedback was saved.";
  } catch (error) { showError(error); }
  finally { finish(); }
}

start();
