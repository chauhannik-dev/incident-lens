package investigation

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"incident-lens/internal/incidents"
)

type incidentMatch struct {
	Incident    incidents.Incident `json:"incident"`
	Terms       []string           `json:"matched_terms"`
	SameService bool               `json:"same_service"`
}

func incidentTerms(text string) []string {
	terms := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	terms = slices.DeleteFunc(terms, func(term string) bool {
		return len(term) < 4 || slices.Contains([]string{"after", "before", "with", "from", "that", "this", "were", "have", "became", "while"}, term)
	})
	slices.Sort(terms)
	return slices.Compact(terms)
}

func matchIncidents(current incidents.Incident, candidates []incidents.Incident) []incidentMatch {
	query := incidentTerms(current.Title + " " + current.Description)
	matches := []incidentMatch{}
	for _, candidate := range candidates {
		if candidate.ID == current.ID || candidate.Status != "completed" || candidate.Postmortem == "" {
			continue
		}
		terms := incidentTerms(candidate.Title + " " + candidate.Description)
		match := incidentMatch{Incident: candidate, Terms: []string{}, SameService: strings.EqualFold(candidate.Service, current.Service)}
		for _, term := range query {
			if _, found := slices.BinarySearch(terms, term); found {
				match.Terms = append(match.Terms, term)
			}
		}
		if len(match.Terms) > 0 || match.SameService {
			matches = append(matches, match)
		}
	}
	score := func(match incidentMatch) int {
		if match.SameService {
			return len(match.Terms) + 2
		}
		return len(match.Terms)
	}
	slices.SortStableFunc(matches, func(a, b incidentMatch) int { return cmp.Compare(score(b), score(a)) })
	return matches[:min(5, len(matches))]
}
