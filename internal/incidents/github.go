package incidents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

var githubRepoName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$")
var errInvalidGitHubRepo = errors.New("use a public GitHub repository in owner/repo form")

var githubDeploymentsClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

// githubDeployments lists GitHub deployment records around the incident.
func githubDeployments(ctx context.Context, repository string, incident Incident) ([]Change, error) {
	if !githubRepoName.MatchString(repository) {
		return nil, errInvalidGitHubRepo
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+repository+"/deployments?per_page=30", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := githubDeploymentsClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub deployment lookup returned HTTP %d", resp.StatusCode)
	}
	var deployments []struct {
		ID          int64     `json:"id"`
		Ref         string    `json:"ref"`
		Environment string    `json:"environment"`
		CreatedAt   time.Time `json:"created_at"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&deployments); err != nil {
		return nil, err
	}
	changes := []Change{}
	for _, deployment := range deployments {
		if deployment.CreatedAt.Before(incident.StartsAt.Add(-24*time.Hour)) || deployment.CreatedAt.After(incident.EndsAt) {
			continue
		}
		title := []rune("GitHub deployment requested: " + deployment.Ref + " · " + deployment.Environment)
		changes = append(changes, Change{
			At:    deployment.CreatedAt,
			Title: string(title[:min(40, len(title))]),
			URL:   fmt.Sprintf("https://api.github.com/repos/%s/deployments/%d", repository, deployment.ID),
		})
	}
	return changes, nil
}
