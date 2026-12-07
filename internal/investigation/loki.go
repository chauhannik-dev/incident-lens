package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"incident-lens/internal/evidence"
	"incident-lens/internal/incidents"
)

var (
	ErrLokiNotConfigured = errors.New("Loki is not configured")
	ErrLokiQueryFailed   = errors.New("Loki query failed")
)

const (
	lokiMaxResults = 50
	lokiMaxExcerpt = 1000
	maxLokiWindow  = 24 * time.Hour
)

type LokiSource struct {
	baseURL string
	user    string
	apiKey  string
	client  *http.Client
}

func NewLokiSource(baseURL, user, apiKey string) (*LokiSource, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, nil
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("LOKI_URL must be an http(s) base URL without user info, query, or fragment")
	}
	if (user == "") != (apiKey == "") {
		return nil, errors.New("LOKI_USER and LOKI_API_KEY must either both be set or both be empty")
	}
	return &LokiSource{
		baseURL: baseURL,
		user:    user,
		apiKey:  apiKey,
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (l *LokiSource) Collect(ctx context.Context, incident incidents.Incident) ([]evidence.Evidence, error) {
	if l == nil {
		return nil, ErrLokiNotConfigured
	}
	if !validLogQLLabelValue(incident.Service) {
		return nil, fmt.Errorf("%w: service name contains characters unsupported by the Loki selector", ErrLokiQueryFailed)
	}
	if incident.EndsAt.Sub(incident.StartsAt) > maxLokiWindow {
		return nil, fmt.Errorf("%w: Loki query window cannot exceed 24 hours", ErrLokiQueryFailed)
	}
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	query := fmt.Sprintf(`{service_name=%q}`, incident.Service)
	endpoint := l.baseURL + "/loki/api/v1/query_range"
	requestURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid configured endpoint", ErrLokiQueryFailed)
	}
	params := requestURL.Query()
	params.Set("query", query)
	params.Set("start", strconv.FormatInt(incident.StartsAt.UnixNano(), 10))
	params.Set("end", strconv.FormatInt(incident.EndsAt.UnixNano(), 10))
	params.Set("limit", strconv.Itoa(lokiMaxResults))
	params.Set("direction", "forward")
	requestURL.RawQuery = params.Encode()
	request, err := http.NewRequestWithContext(queryCtx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: unable to create request", ErrLokiQueryFailed)
	}
	request.Header.Set("Accept", "application/json")
	if l.apiKey != "" {
		request.SetBasicAuth(l.user, l.apiKey)
	}
	response, err := l.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: request could not reach the configured Loki service", ErrLokiQueryFailed)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: Loki returned HTTP %d", ErrLokiQueryFailed, response.StatusCode)
	}
	var result lokiResponse
	decoder := json.NewDecoder(io.LimitReader(response.Body, 2<<20))
	if err := decoder.Decode(&result); err != nil {
		return nil, fmt.Errorf("%w: Loki response was not valid JSON", ErrLokiQueryFailed)
	}
	if result.Status != "success" || result.Data.ResultType != "streams" {
		return nil, fmt.Errorf("%w: Loki returned an unsupported result", ErrLokiQueryFailed)
	}
	records := make([]evidence.Evidence, 0, lokiMaxResults)
	for _, stream := range result.Data.Result {
		for _, entry := range stream.Values {
			nanos, err := strconv.ParseInt(entry[0], 10, 64)
			if err != nil || !utf8.ValidString(entry[1]) {
				continue
			}
			timestamp := time.Unix(0, nanos).UTC()
			if timestamp.Before(incident.StartsAt) || timestamp.After(incident.EndsAt) {
				continue
			}
			labels := make(map[string]string, len(stream.Stream))
			for key, value := range stream.Stream {
				if len(labels) < 20 && len(key) <= 100 && len(value) <= 200 {
					labels[key] = value
				}
			}
			records = append(records, evidence.Evidence{
				SourceType: "loki", SourceName: "Loki", Timestamp: timestamp,
				Excerpt: truncateRunes(entry[1], lokiMaxExcerpt), Labels: labels,
			})
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Timestamp.Before(records[j].Timestamp) })
	if len(records) > lokiMaxResults {
		records = records[:lokiMaxResults]
	}
	return records, nil
}

type lokiResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Values [][2]string       `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func validLogQLLabelValue(value string) bool {
	if strings.TrimSpace(value) != value || value == "" || len(value) > 100 {
		return false
	}
	for _, r := range value {
		if !(r == '_' || r == '-' || r == '.' || r == '/' || r == ':' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
