// Client for Catentio's PUBLIC API — https://catent.io/v1/.
//
// This is the surface you want if you are calling Catentio from your own code.
//
// It is NOT the same thing as catentio.Client. That one speaks the internal
// control-plane protocol, which is authenticated by a browser session cookie
// and is not reachable with an API key — most of its methods cannot work from
// outside the portal. This file speaks the public API: nine endpoints, one
// credential.
//
//	cat, err := catentio.NewPublicClient("cat_pk_...")
//	if err != nil {
//	    return err
//	}
//	ref, err := cat.Runs.Create(ctx, catentio.CreateRunParams{
//	    Agent:   "fumi",
//	    Message: "Write me a headline.",
//	})
//	run, err := cat.Runs.Wait(ctx, ref.RunID, nil)
//	fmt.Println(run.Output)
//
// Get a key from the Catentio portal under "API keys". It is shown once.
//
// Scope, so there are no surprises: a key is bound to the workspace that
// created it. Runs and projects you create belong to that workspace, and a run
// id you do not own answers 404 rather than 403 — the API will not confirm that
// another tenant's object exists. The key reaches these nine endpoints and
// nothing else; it is not an admin credential.
package catentio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultPublicBaseURL is catent.io, NOT catentio.com — catentio.com 301s here,
// and a redirect on a POST is a good way to lose a body or a header depending on
// the client. Point at the real host.
const DefaultPublicBaseURL = "https://catent.io"

// TerminalRunStates are the states that stop a Wait. "succeeded" is the happy
// one; the others are terminal failures.
var TerminalRunStates = []string{"succeeded", "failed", "cancelled", "error"}

// WebhookEventTypes is the closed set of webhook events. A typo is a 400 from
// the API, not a silent no-op — pass one of these, or "*" for all.
var WebhookEventTypes = []string{"run.succeeded", "run.failed", "project.completed"}

func isTerminal(status string) bool {
	for _, s := range TerminalRunStates {
		if s == status {
			return true
		}
	}
	return false
}

// ── errors ──────────────────────────────────────────────────────────────────

// APIError is a non-2xx from the public API. Mirrors the Python SDK's
// CatentioAPIError. Use errors.As to reach it:
//
//	var apiErr *catentio.APIError
//	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 { ... }
type APIError struct {
	StatusCode int
	Detail     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("catentio api error %d: %s", e.StatusCode, e.Detail)
}

// ErrRunTimeout is returned by Runs.Wait when a run has not settled in time.
// The run itself keeps going — call Runs.Get again later.
var ErrRunTimeout = errors.New("catentio: run did not reach a terminal state in time")

// TimeoutError wraps ErrRunTimeout with the run it gave up on. errors.Is(err,
// catentio.ErrRunTimeout) matches it.
type TimeoutError struct {
	RunID      string
	LastStatus string
	Timeout    time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf(
		"catentio: run %s still %q after %s (it is still running — poll Runs.Get(%q) later)",
		e.RunID, e.LastStatus, e.Timeout, e.RunID,
	)
}

func (e *TimeoutError) Unwrap() error { return ErrRunTimeout }

// ── wire types ──────────────────────────────────────────────────────────────

// PublicAgent is an agent you can invoke. Trimmed on purpose — the prompt, the
// tool allowlist and the model pin are not echoed.
type PublicAgent struct {
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

// TemplateParam is one input a template DECLARES. Read these before creating a
// project — the API validates them and 400s with per-field errors.
type TemplateParam struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	Required    bool            `json:"required"`
	Default     json.RawMessage `json:"default"`
	Validation  json.RawMessage `json:"validation"`
	EnumValues  []any           `json:"enum_values"`
}

// PublicTemplate is a pipeline template a project can be started from.
type PublicTemplate struct {
	Slug        string          `json:"slug"`
	Version     int             `json:"version"`
	Description string          `json:"description"`
	Params      []TemplateParam `json:"params"`
}

// RunRef is what Runs.Create hands back.
type RunRef struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

// Run is the status and output of a run you own.
type Run struct {
	RunID       string `json:"run_id"`
	Status      string `json:"status"`
	Agent       string `json:"agent"`
	Output      string `json:"output"`
	Error       string `json:"error"`
	StartedAt   string `json:"started_at"`
	CompletedAt string `json:"completed_at"`
}

// Project is returned as-is by the API; its shape depends on the template, so
// it stays raw rather than pretending to a schema it does not have.
type Project = json.RawMessage

// WebhookEndpoint is a registered delivery endpoint. The signing secret is NOT
// echoed on a list — it is shown once, at creation.
type WebhookEndpoint struct {
	ID          int      `json:"id"`
	URL         string   `json:"url"`
	Events      []string `json:"events"`
	Description string   `json:"description"`
	Active      bool     `json:"active"`
}

// WebhookEndpointCreated additionally carries the signing Secret, returned ONCE.
type WebhookEndpointCreated struct {
	WebhookEndpoint
	Secret string `json:"secret"`
}

// ── params ──────────────────────────────────────────────────────────────────

// CreateRunParams dispatches an agent run. ThreadID is optional.
type CreateRunParams struct {
	Agent    string
	Message  string
	ThreadID string
}

// CreateProjectParams starts a pipeline project. Params must satisfy the
// template's declared spec — see Templates.List.
type CreateProjectParams struct {
	TemplateSlug string
	Title        string
	Brief        string
	Params       map[string]any
	// CostBudgetUSD and TemplateVersion are pointers so that "unset" and "zero"
	// are distinguishable — a 0 budget is a real (if unhappy) value.
	CostBudgetUSD   *float64
	TemplateVersion *int
}

// CreateWebhookParams registers an endpoint. URL must be https:// — deliveries
// carry your run output. Events defaults to ["*"].
type CreateWebhookParams struct {
	URL         string
	Events      []string
	Description string
}

// WaitOptions tunes Runs.Wait. A nil *WaitOptions means the defaults.
type WaitOptions struct {
	// Timeout defaults to 10 minutes.
	Timeout time.Duration
	// PollInterval defaults to 3s, same as the Python SDK.
	PollInterval time.Duration
}

// ── client ──────────────────────────────────────────────────────────────────

// PublicClient is the Catentio public API client. Safe for concurrent use.
type PublicClient struct {
	BaseURL    string
	HTTPClient *http.Client

	apiKey string

	Agents    *PublicAgentsResource
	Templates *PublicTemplatesResource
	Runs      *PublicRunsResource
	Projects  *PublicProjectsResource
	Webhooks  *PublicWebhooksResource
}

// PublicOption configures a PublicClient.
type PublicOption func(*PublicClient)

// WithPublicBaseURL overrides the base URL. Only for testing against a
// non-production instance.
func WithPublicBaseURL(baseURL string) PublicOption {
	return func(c *PublicClient) { c.BaseURL = strings.TrimRight(baseURL, "/") }
}

// WithPublicHTTPClient supplies your own *http.Client (proxies, timeouts, test
// transports).
func WithPublicHTTPClient(hc *http.Client) PublicOption {
	return func(c *PublicClient) { c.HTTPClient = hc }
}

// NewPublicClient builds a client for the public API. apiKey is your cat_pk_
// key, from the portal under "API keys".
func NewPublicClient(apiKey string, opts ...PublicOption) (*PublicClient, error) {
	if !strings.HasPrefix(apiKey, "cat_pk_") {
		return nil, errors.New(
			"catentio: apiKey must be a Catentio API key (starts with 'cat_pk_'). " +
				"Create one in the portal under API keys",
		)
	}
	c := &PublicClient{
		BaseURL:    DefaultPublicBaseURL,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		apiKey:     apiKey,
	}
	for _, o := range opts {
		o(c)
	}
	c.Agents = &PublicAgentsResource{c: c}
	c.Templates = &PublicTemplatesResource{c: c}
	c.Runs = &PublicRunsResource{c: c}
	c.Projects = &PublicProjectsResource{c: c}
	c.Webhooks = &PublicWebhooksResource{c: c}
	return c, nil
}

// do issues one request and returns the raw body, or an *APIError on non-2xx.
func (c *PublicClient) do(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("catentio: encoding request body: %w", err)
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("catentio: building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("catentio: %s %s: %w", method, path, err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("catentio: reading response body: %w", err)
	}

	if res.StatusCode >= 400 {
		return nil, &APIError{StatusCode: res.StatusCode, Detail: errorDetail(raw, res.Status)}
	}
	return raw, nil
}

// errorDetail pulls FastAPI's `detail` out of an error body. The body is read
// once, as bytes, then parsed — `detail` may be a string OR a list of
// validation errors, and a non-JSON body (an nginx 502 page) has to survive too.
func errorDetail(raw []byte, fallback string) string {
	var env struct {
		Detail json.RawMessage `json:"detail"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && len(env.Detail) > 0 {
		var s string
		if err := json.Unmarshal(env.Detail, &s); err == nil {
			return s
		}
		return string(env.Detail) // list/object of per-field errors
	}
	if len(raw) > 0 {
		return string(raw)
	}
	return fallback
}

func (c *PublicClient) getInto(ctx context.Context, path string, out any) error {
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return decode(raw, out)
}

func (c *PublicClient) postInto(ctx context.Context, path string, body, out any) error {
	raw, err := c.do(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	return decode(raw, out)
}

func decode(raw json.RawMessage, out any) error {
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("catentio: decoding response: %w", err)
	}
	return nil
}

// ── agents ──────────────────────────────────────────────────────────────────

type PublicAgentsResource struct{ c *PublicClient }

// List returns the agents you can invoke: slug and description.
func (r *PublicAgentsResource) List(ctx context.Context) ([]PublicAgent, error) {
	var env struct {
		Data []PublicAgent `json:"data"`
	}
	if err := r.c.getInto(ctx, "/v1/agents", &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// ── templates ───────────────────────────────────────────────────────────────

type PublicTemplatesResource struct{ c *PublicClient }

// List returns the pipeline templates, each with the params it DECLARES as
// required. Read Params before calling Projects.Create — the API validates them
// and returns a 400 with per-field errors, so you get a real contract rather
// than a pipeline that misfires an hour in.
func (r *PublicTemplatesResource) List(ctx context.Context) ([]PublicTemplate, error) {
	var env struct {
		Data []PublicTemplate `json:"data"`
	}
	if err := r.c.getInto(ctx, "/v1/templates", &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// ── runs ────────────────────────────────────────────────────────────────────

type PublicRunsResource struct{ c *PublicClient }

// Create dispatches an agent run.
func (r *PublicRunsResource) Create(ctx context.Context, p CreateRunParams) (*RunRef, error) {
	message := map[string]any{"content": p.Message}
	if p.ThreadID != "" {
		message["thread_id"] = p.ThreadID
	}
	body := map[string]any{"agent": p.Agent, "message": message}

	var out RunRef
	if err := r.c.postInto(ctx, "/v1/runs", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get returns the status and output of a run you own.
func (r *PublicRunsResource) Get(ctx context.Context, runID string) (*Run, error) {
	var out Run
	if err := r.c.getInto(ctx, "/v1/runs/"+url.PathEscape(runID), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Wait polls until the run reaches a terminal state, then returns it.
//
// Agent runs are asynchronous and routinely take tens of seconds, so polling is
// the normal path, not a workaround. Returns a *TimeoutError (matching
// errors.Is(err, ErrRunTimeout)) if the run has not settled within the timeout;
// the run itself keeps going — you can always call Get again later. A cancelled
// ctx aborts the wait and returns ctx.Err().
func (r *PublicRunsResource) Wait(ctx context.Context, runID string, opts *WaitOptions) (*Run, error) {
	timeout := 10 * time.Minute
	pollInterval := 3 * time.Second
	if opts != nil {
		if opts.Timeout > 0 {
			timeout = opts.Timeout
		}
		if opts.PollInterval > 0 {
			pollInterval = opts.PollInterval
		}
	}
	deadline := time.Now().Add(timeout)

	for {
		run, err := r.Get(ctx, runID)
		if err != nil {
			return nil, err
		}
		if isTerminal(run.Status) {
			return run, nil
		}
		if !time.Now().Before(deadline) {
			return nil, &TimeoutError{RunID: runID, LastStatus: run.Status, Timeout: timeout}
		}

		// Sleep, but stay cancellable — a caller's ctx must not be held hostage
		// by the poll interval.
		timer := time.NewTimer(pollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// ── projects ────────────────────────────────────────────────────────────────

type PublicProjectsResource struct{ c *PublicClient }

// Create starts a pipeline project from a template. Params must satisfy the
// template's declared spec — see Templates.List. A bad value comes back as a
// 400 with per-field errors, before anything runs.
func (r *PublicProjectsResource) Create(ctx context.Context, p CreateProjectParams) (Project, error) {
	body := map[string]any{"template_slug": p.TemplateSlug}
	if p.Title != "" {
		body["title"] = p.Title
	}
	if p.Brief != "" {
		body["brief"] = p.Brief
	}
	if p.Params != nil {
		body["params"] = p.Params
	}
	if p.CostBudgetUSD != nil {
		body["cost_budget_usd"] = *p.CostBudgetUSD
	}
	if p.TemplateVersion != nil {
		body["template_version"] = *p.TemplateVersion
	}
	return r.c.do(ctx, http.MethodPost, "/v1/projects", body)
}

// Get returns the status of a project you own.
func (r *PublicProjectsResource) Get(ctx context.Context, projectID string) (Project, error) {
	return r.c.do(ctx, http.MethodGet, "/v1/projects/"+url.PathEscape(projectID), nil)
}

// ── webhooks ────────────────────────────────────────────────────────────────

type PublicWebhooksResource struct{ c *PublicClient }

// Create registers an endpoint. The signing Secret is returned ONCE — store it.
//
// Events defaults to ["*"]. An unknown event type is a 400, not a silent no-op:
// a typo that matches nothing is a webhook that never fires and takes a day to
// diagnose.
//
// Verify a delivery:
//
//	X-Catentio-Signature: t=<unix>,v1=<hex>
//	hex = HMAC-SHA256(secret, "<t>.<raw body>")
//
// Reject a t older than a few minutes — that is what stops a replay.
func (r *PublicWebhooksResource) Create(ctx context.Context, p CreateWebhookParams) (*WebhookEndpointCreated, error) {
	body := map[string]any{"url": p.URL}
	if len(p.Events) > 0 {
		body["events"] = p.Events
	}
	if p.Description != "" {
		body["description"] = p.Description
	}
	var out WebhookEndpointCreated
	if err := r.c.postInto(ctx, "/v1/webhooks", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// List returns your endpoints. The signing secret is NOT echoed back — it is
// shown once at creation, and listing it would turn any read into a credential
// leak.
func (r *PublicWebhooksResource) List(ctx context.Context) ([]WebhookEndpoint, error) {
	var env struct {
		Data []WebhookEndpoint `json:"data"`
	}
	if err := r.c.getInto(ctx, "/v1/webhooks", &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// Delete removes an endpoint you own. Queued deliveries for it are dropped.
func (r *PublicWebhooksResource) Delete(ctx context.Context, endpointID int) error {
	_, err := r.c.do(ctx, http.MethodDelete, "/v1/webhooks/"+strconv.Itoa(endpointID), nil)
	return err
}
