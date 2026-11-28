// Package cfbuilds wraps the Cloudflare Workers Builds API (Git build configuration,
// build tokens) and the deploy queue / event subscription pull mode relies on.
package cfbuilds

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const apiBase = "https://api.cloudflare.com/client/v4"

// Client calls Workers Builds endpoints.
type Client struct {
	AccountID string
	Token     string
	HTTP      *http.Client
	BaseURL   string // defaults to the Cloudflare v4 API
}

// APIError is a non-success Cloudflare API response.
type APIError struct {
	Method, Path string
	Status       int
	Codes        []int
	Body         string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("cloudflare api %s %s: %s", e.Method, e.Path, e.Body)
}

func (e *APIError) hasCode(code int) bool {
	for _, c := range e.Codes {
		if c == code {
			return true
		}
	}
	return false
}

func (c *Client) do(method, path string, body any) ([]byte, error) {
	if c.HTTP == nil {
		c.HTTP = http.DefaultClient
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	base := c.BaseURL
	if base == "" {
		base = apiBase
	}
	reqURL := base + path
	req, err := http.NewRequest(method, reqURL, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	var wrap struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code int `json:"code"`
		} `json:"errors"`
		Result json.RawMessage `json:"result"`
	}
	_ = json.Unmarshal(out, &wrap)
	if !wrap.Success {
		e := &APIError{Method: method, Path: path, Status: resp.StatusCode, Body: string(out)}
		for _, x := range wrap.Errors {
			e.Codes = append(e.Codes, x.Code)
		}
		return nil, e
	}
	return wrap.Result, nil
}

// WorkerScriptTag resolves the Workers Builds script tag (script id) for API paths.
func (c *Client) WorkerScriptTag(workerName string) (string, error) {
	path := fmt.Sprintf("/accounts/%s/workers/scripts", c.AccountID)
	b, err := c.do(http.MethodGet, path, nil)
	if err != nil {
		return workerName, err
	}
	var scripts []struct {
		ID  string `json:"id"`
		Tag string `json:"tag"`
	}
	if err := json.Unmarshal(b, &scripts); err != nil {
		return "", err
	}
	for _, s := range scripts {
		if s.ID != workerName && !strings.EqualFold(s.ID, workerName) {
			continue
		}
		if strings.TrimSpace(s.Tag) == "" {
			return "", fmt.Errorf("worker %q listed but tag missing in scripts API", workerName)
		}
		return s.Tag, nil
	}
	return "", fmt.Errorf("worker script %q not found — deploy the Worker once", workerName)
}

// EnsureDeployQueue returns queue id, creating by name when missing.
func (c *Client) EnsureDeployQueue(name string) (string, error) {
	listPath := fmt.Sprintf("/accounts/%s/queues", c.AccountID)
	b, err := c.do(http.MethodGet, listPath, nil)
	if err == nil {
		var queues []struct {
			QueueID string `json:"queue_id"`
			Name    string `json:"queue_name"`
		}
		_ = json.Unmarshal(b, &queues)
		for _, q := range queues {
			if q.Name == name && q.QueueID != "" {
				return q.QueueID, nil
			}
		}
	}
	createPath := fmt.Sprintf("/accounts/%s/queues", c.AccountID)
	b, err = c.do(http.MethodPost, createPath, map[string]string{"queue_name": name})
	if err != nil {
		return "", err
	}
	var created struct {
		QueueID string `json:"queue_id"`
	}
	_ = json.Unmarshal(b, &created)
	if created.QueueID == "" {
		return "", fmt.Errorf("queue create: empty queue_id in %s", string(b))
	}
	return created.QueueID, nil
}

// EnsureHTTPPullConsumer registers an HTTP pull consumer on the queue (once).
func (c *Client) EnsureHTTPPullConsumer(queueID string) error {
	path := fmt.Sprintf("/accounts/%s/queues/%s/consumers", c.AccountID, queueID)
	if b, err := c.do(http.MethodGet, path, nil); err == nil {
		var consumers []struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(b, &consumers)
		for _, x := range consumers {
			if x.Type == "http_pull" {
				return nil
			}
		}
	}
	_, err := c.do(http.MethodPost, path, map[string]string{"type": "http_pull"})
	if err != nil && strings.Contains(err.Error(), "already") {
		return nil
	}
	return err
}

// EnsureBuildEventSubscription sends Workers Builds events for one worker to the queue.
// An existing subscription for the same worker and queue (whatever its name) is reused.
func (c *Client) EnsureBuildEventSubscription(queueID, workerName string) error {
	path := fmt.Sprintf("/accounts/%s/event_subscriptions/subscriptions", c.AccountID)
	if b, err := c.do(http.MethodGet, path, nil); err == nil {
		var subs []struct {
			Source struct {
				Type       string `json:"type"`
				WorkerName string `json:"worker_name"`
			} `json:"source"`
			Destination struct {
				QueueID string `json:"queue_id"`
			} `json:"destination"`
		}
		_ = json.Unmarshal(b, &subs)
		for _, s := range subs {
			if s.Source.Type == "workersBuilds.worker" && s.Source.WorkerName == workerName && s.Destination.QueueID == queueID {
				return nil
			}
		}
	}
	body := map[string]any{
		"name":    "cogs-workers-builds-" + workerName,
		"enabled": true,
		"destination": map[string]any{
			"type":     "queues.queue",
			"queue_id": queueID,
		},
		"source": map[string]any{
			"type":        "workersBuilds.worker",
			"worker_name": workerName,
		},
		"events": []string{
			"build.succeeded",
			"build.failed",
		},
	}
	_, err := c.do(http.MethodPost, path, body)
	if err != nil && (strings.Contains(err.Error(), "already") || strings.Contains(err.Error(), "duplicate")) {
		return nil
	}
	return err
}

// WorkerRepo returns linked repo from triggers lookup.
func (c *Client) WorkerRepo(workerTag string) (repoName string, err error) {
	path := fmt.Sprintf("/accounts/%s/builds/workers/%s/triggers", c.AccountID, workerTag)
	b, err := c.do(http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	var triggers []struct {
		RepoConnection struct {
			RepoName string `json:"repo_name"`
		} `json:"repo_connection"`
	}
	if err := json.Unmarshal(b, &triggers); err != nil {
		return "", err
	}
	for _, t := range triggers {
		if t.RepoConnection.RepoName != "" {
			return t.RepoConnection.RepoName, nil
		}
	}
	return "", nil
}

const GitHubAppMissingHint = "Install the Cloudflare GitHub App: https://dash.cloudflare.com/?to=/:account/workers-and-pages/builds/connect"

func IsGitHubAppError(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "github") && (strings.Contains(s, "install") || strings.Contains(s, "connection"))
}

// StartBuild asks Workers Builds to build branch now, through the Worker's trigger
// for that branch, so a freshly connected Worker does not wait for the next push.
func (c *Client) StartBuild(workerTag, branch string) error {
	b, err := c.do(http.MethodGet, fmt.Sprintf("/accounts/%s/builds/workers/%s/triggers", c.AccountID, workerTag), nil)
	if err != nil {
		return err
	}
	var triggers []struct {
		UUID           string   `json:"trigger_uuid"`
		BranchIncludes []string `json:"branch_includes"`
	}
	if err := json.Unmarshal(b, &triggers); err != nil {
		return err
	}
	for _, t := range triggers {
		for _, br := range t.BranchIncludes {
			if br == branch {
				_, err := c.do(http.MethodPost, fmt.Sprintf("/accounts/%s/builds/triggers/%s/builds", c.AccountID, t.UUID), map[string]any{"branch": branch})
				return err
			}
		}
	}
	return fmt.Errorf("no Workers Builds trigger for branch %s", branch)
}
