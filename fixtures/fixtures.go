package fixtures

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

//go:embed incidents.json
var files embed.FS

type Scenario struct {
	Key             string   `json:"key"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	Guide           string   `json:"guide"`
	Service         string   `json:"service"`
	Severity        string   `json:"severity"`
	Logs            []string `json:"logs"`
	LogMinutes      []int    `json:"log_minutes"`
	Summary         string   `json:"summary"`
	Hypothesis      string   `json:"hypothesis"`
	Confidence      string   `json:"confidence"`
	SupportingLogs  []int    `json:"supporting_logs"`
	CounterEvidence []string `json:"counter_evidence"`
	Unknown         string   `json:"unknown"`
	NextCheck       string   `json:"next_check"`
}

func (s Scenario) Duration() time.Duration {
	return time.Duration(slices.Max(s.LogMinutes)) * time.Minute
}

func Load() ([]Scenario, error) {
	data, err := files.ReadFile("incidents.json")
	if err != nil {
		return nil, fmt.Errorf("read bundled scenarios: %w", err)
	}
	var scenarios []Scenario
	if err := json.Unmarshal(data, &scenarios); err != nil {
		return nil, fmt.Errorf("decode bundled scenarios: %w", err)
	}
	if len(scenarios) < 2 {
		return nil, fmt.Errorf("need at least two bundled scenarios")
	}
	for _, scenario := range scenarios {
		if len(scenario.LogMinutes) == 0 || len(scenario.LogMinutes) != len(scenario.Logs) ||
			slices.Min(scenario.LogMinutes) != 0 || slices.Max(scenario.LogMinutes) == 0 {
			return nil, fmt.Errorf("invalid fixture timeline for %q", scenario.Key)
		}
	}
	return scenarios, nil
}
