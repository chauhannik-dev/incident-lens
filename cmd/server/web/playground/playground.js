"use strict";

const scenarioSelect = document.querySelector("#scenario");
const logs = document.querySelector("#logs");
const next = document.querySelector("#next");
const replay = document.querySelector("#replay");
const reveal = document.querySelector("#reveal");
const answer = document.querySelector("#answer");
const description = document.querySelector("#description");
const hypothesis = document.querySelector("#hypothesis");
let scenarios = [];
let step = 0;

function currentScenario() {
  return scenarios[Number(scenarioSelect.value)];
}

function resetScenario() {
  step = 0;
  logs.replaceChildren();
  answer.hidden = true;
  hypothesis.value = "";
  description.textContent = currentScenario().description;
  next.disabled = false;
  reveal.disabled = true;
}

scenarioSelect.addEventListener("change", resetScenario);
replay.addEventListener("click", resetScenario);
next.addEventListener("click", () => {
  const scenario = currentScenario();
  if (step >= scenario.logs.length) return;
  const entry = document.createElement("li");
  entry.textContent = "Event " + (step + 1) + " · " + scenario.logs[step++];
  logs.append(entry);
  next.disabled = step === scenario.logs.length;
  reveal.disabled = !next.disabled;
});

reveal.addEventListener("click", () => {
  const scenario = currentScenario();
  answer.replaceChildren();
  const heading = document.createElement("h3");
  heading.textContent = "Sample hypothesis";
  answer.append(heading);
  for (const text of [
    scenario.hypothesis,
    "Supporting events: " + scenario.supporting_logs.map(i => i + 1).join(", "),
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
