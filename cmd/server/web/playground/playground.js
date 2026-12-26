"use strict";

const scenarioSelect = document.querySelector("#scenario");
const logs = document.querySelector("#logs");
const next = document.querySelector("#next");
const remaining = document.querySelector("#remaining");
const replay = document.querySelector("#replay");
const reveal = document.querySelector("#reveal");
const answer = document.querySelector("#answer");
const description = document.querySelector("#description");
const guide = document.querySelector("#guide");
const hypothesis = document.querySelector("#hypothesis");
let scenarios = [];
let events = [];
let step = 0;

function currentScenario() {
  return scenarios[Number(scenarioSelect.value)];
}

function resetScenario() {
  const scenario = currentScenario();
  events = scenario.logs
    .map((excerpt, index) => ({ excerpt, index, minute: scenario.log_minutes[index] }))
    .sort((a, b) => a.minute - b.minute);
  step = 0;
  logs.replaceChildren();
  answer.hidden = true;
  hypothesis.value = "";
  description.textContent = scenario.description + ` ${events.length} events over ${events.at(-1).minute} minutes.`;
  guide.textContent = scenario.guide || "";
  guide.hidden = !scenario.guide;
  next.disabled = false;
  remaining.disabled = false;
  reveal.disabled = true;
}

scenarioSelect.addEventListener("change", resetScenario);
replay.addEventListener("click", resetScenario);
function revealEvents(count) {
  const entries = document.createDocumentFragment();
  for (const event of events.slice(step, step + count)) {
    const entry = document.createElement("li");
    entry.textContent = `Event ${++step} · +${event.minute} min · ${event.excerpt}`;
    entries.append(entry);
  }
  logs.append(entries);
  next.disabled = step === events.length;
  remaining.disabled = next.disabled;
  reveal.disabled = !next.disabled;
}

next.addEventListener("click", () => revealEvents(1));
remaining.addEventListener("click", () => revealEvents(events.length - step));

reveal.addEventListener("click", () => {
  const scenario = currentScenario();
  answer.replaceChildren();
  const heading = document.createElement("h3");
  heading.textContent = "Sample hypothesis";
  answer.append(heading);
  for (const text of [
    scenario.hypothesis,
    "Supporting events: " + events.flatMap((event, position) =>
      scenario.supporting_logs.includes(event.index) ? [position + 1] : []
    ).join(", "),
    "Unknown: " + scenario.unknown,
    "Next check: " + scenario.next_check,
  ]) {
    const paragraph = document.createElement("p");
    paragraph.textContent = text;
    answer.append(paragraph);
  }
  answer.hidden = false;
});

async function loadScenarios() {
  try {
    const response = await fetch("/playground/scenarios");
    if (!response.ok) throw new Error();
    scenarios = await response.json();
    scenarios.forEach((scenario, index) => scenarioSelect.add(new Option(scenario.title, index)));
    scenarioSelect.disabled = false;
    replay.disabled = false;
    resetScenario();
  } catch {
    description.textContent = "Scenarios could not be loaded. Reload the page to retry.";
  }
}

loadScenarios();
