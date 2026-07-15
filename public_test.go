package catentio

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// stub spins up a real HTTP server that replays a queue of responses and
// records every request it saw.
type recorded struct {
	Method string
	Path   string
	Auth   string
	Body   string
}

type stubResponse struct {
	status int
	body   string
}

func stub(t *testing.T, responses ...stubResponse) (*PublicClient, *[]recorded) {
	t.Helper()
	var calls []recorded
	i := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, recorded{
			Method: r.Method,
			Path:   r.URL.Path,
			Auth:   r.Header.Get("Authorization"),
			Body:   string(b),
		})
		res := responses[min(i, len(responses)-1)]
		i++
		if res.status == 0 {
			res.status = 200
		}
		w.WriteHeader(res.status)
		_, _ = w.Write([]byte(res.body))
	}))
	t.Cleanup(srv.Close)

	c, err := NewPublicClient("cat_pk_test123", WithPublicBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewPublicClient: %v", err)
	}
	return c, &calls
}

func TestNewPublicClientRejectsNonKey(t *testing.T) {
	for _, bad := range []string{"", "nope", "Bearer cat_pk_x"} {
		if _, err := NewPublicClient(bad); err == nil {
			t.Fatalf("expected error for apiKey %q", bad)
		}
	}
}

func TestNewPublicClientDefaultsToCatentIO(t *testing.T) {
	// catentio.com 301s, and a redirect on a POST loses the auth header.
	c, err := NewPublicClient("cat_pk_x")
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://catent.io" {
		t.Fatalf("BaseURL = %q, want https://catent.io", c.BaseURL)
	}
}

func TestAgentsListSendsBearerKey(t *testing.T) {
	c, calls := stub(t, stubResponse{body: `{"data":[{"slug":"fumi","description":"writer"}]}`})

	agents, err := c.Agents.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 || agents[0].Slug != "fumi" {
		t.Fatalf("agents = %+v", agents)
	}
	got := (*calls)[0]
	if got.Path != "/v1/agents" || got.Method != http.MethodGet {
		t.Fatalf("got %s %s", got.Method, got.Path)
	}
	if got.Auth != "Bearer cat_pk_test123" {
		t.Fatalf("Authorization = %q", got.Auth)
	}
}

func TestTemplatesListParsesParams(t *testing.T) {
	c, _ := stub(t, stubResponse{body: `{"data":[{"slug":"content-slideshow","version":3,
		"description":"d","params":[{"key":"source_url","type":"url","required":true,"enum_values":[]}]}]}`})

	tpls, err := c.Templates.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tpls) != 1 || tpls[0].Version != 3 {
		t.Fatalf("templates = %+v", tpls)
	}
	if len(tpls[0].Params) != 1 || !tpls[0].Params[0].Required {
		t.Fatalf("params = %+v", tpls[0].Params)
	}
}

func TestRunsCreateNestsMessageContent(t *testing.T) {
	c, calls := stub(t, stubResponse{status: 201, body: `{"run_id":"run_1","status":"queued"}`})

	ref, err := c.Runs.Create(context.Background(), CreateRunParams{Agent: "fumi", Message: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if ref.RunID != "run_1" {
		t.Fatalf("ref = %+v", ref)
	}

	var body map[string]any
	if err := json.Unmarshal([]byte((*calls)[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	msg, ok := body["message"].(map[string]any)
	if !ok || msg["content"] != "hi" {
		t.Fatalf("body = %v", body)
	}
	// thread_id was not set, so it must not be sent at all.
	if _, present := msg["thread_id"]; present {
		t.Fatalf("thread_id leaked into body: %v", msg)
	}
}

func TestProjectsCreateOmitsUnsetFields(t *testing.T) {
	c, calls := stub(t, stubResponse{status: 201, body: `{"id":"proj_1"}`})

	budget := 5.0
	if _, err := c.Projects.Create(context.Background(), CreateProjectParams{
		TemplateSlug:  "blog-post",
		Title:         "t",
		Params:        map[string]any{"topic": "x"},
		CostBudgetUSD: &budget,
	}); err != nil {
		t.Fatal(err)
	}

	var body map[string]any
	if err := json.Unmarshal([]byte((*calls)[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body["template_slug"] != "blog-post" || body["cost_budget_usd"] != 5.0 {
		t.Fatalf("body = %v", body)
	}
	for _, k := range []string{"brief", "template_version"} {
		if _, present := body[k]; present {
			t.Fatalf("unset field %q was sent: %v", k, body)
		}
	}
}

func TestWebhooksLifecycle(t *testing.T) {
	c, calls := stub(t,
		stubResponse{status: 201, body: `{"id":7,"url":"https://x.test/h","events":["*"],"active":true,"secret":"whsec"}`},
		stubResponse{body: `{"data":[{"id":7,"url":"https://x.test/h","events":["*"],"active":true}]}`},
		stubResponse{body: `{"ok":true}`},
	)
	ctx := context.Background()

	created, err := c.Webhooks.Create(ctx, CreateWebhookParams{URL: "https://x.test/h"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Secret != "whsec" || created.ID != 7 {
		t.Fatalf("created = %+v", created)
	}

	list, err := c.Webhooks.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != 7 {
		t.Fatalf("list = %+v", list)
	}

	if err := c.Webhooks.Delete(ctx, 7); err != nil {
		t.Fatal(err)
	}
	del := (*calls)[2]
	if del.Method != http.MethodDelete || del.Path != "/v1/webhooks/7" {
		t.Fatalf("delete hit %s %s", del.Method, del.Path)
	}
}

func TestAPIErrorCarriesDetail(t *testing.T) {
	c, _ := stub(t, stubResponse{status: 404, body: `{"detail":"run not found"}`})

	_, err := c.Runs.Get(context.Background(), "run_x")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != 404 || apiErr.Detail != "run not found" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
}

func TestAPIErrorFallsBackToRawBody(t *testing.T) {
	// An nginx 502 is not JSON; the body must still survive into Detail.
	c, _ := stub(t, stubResponse{status: 502, body: `<html>bad gateway</html>`})

	_, err := c.Agents.List(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *APIError, got %T", err)
	}
	if apiErr.StatusCode != 502 || apiErr.Detail != "<html>bad gateway</html>" {
		t.Fatalf("apiErr = %+v", apiErr)
	}
}

func TestRunsWaitPollsUntilTerminal(t *testing.T) {
	c, calls := stub(t,
		stubResponse{body: `{"run_id":"r","status":"running"}`},
		stubResponse{body: `{"run_id":"r","status":"running"}`},
		stubResponse{body: `{"run_id":"r","status":"succeeded","output":"done"}`},
	)

	run, err := c.Runs.Wait(context.Background(), "r", &WaitOptions{PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "succeeded" || run.Output != "done" {
		t.Fatalf("run = %+v", run)
	}
	if len(*calls) != 3 {
		t.Fatalf("polled %d times, want 3", len(*calls))
	}
}

func TestRunsWaitStopsOnTerminalFailure(t *testing.T) {
	c, calls := stub(t, stubResponse{body: `{"run_id":"r","status":"failed","error":"boom"}`})

	run, err := c.Runs.Wait(context.Background(), "r", &WaitOptions{PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "failed" {
		t.Fatalf("run = %+v", run)
	}
	if len(*calls) != 1 {
		t.Fatalf("polled %d times, want 1 — failed is terminal", len(*calls))
	}
}

func TestRunsWaitTimesOut(t *testing.T) {
	c, _ := stub(t, stubResponse{body: `{"run_id":"r","status":"running"}`})

	_, err := c.Runs.Wait(context.Background(), "r", &WaitOptions{
		Timeout:      time.Nanosecond,
		PollInterval: time.Millisecond,
	})
	if !errors.Is(err, ErrRunTimeout) {
		t.Fatalf("want ErrRunTimeout, got %v", err)
	}
	var te *TimeoutError
	if !errors.As(err, &te) || te.RunID != "r" || te.LastStatus != "running" {
		t.Fatalf("TimeoutError = %+v", te)
	}
}

func TestRunsWaitHonoursContextCancellation(t *testing.T) {
	c, _ := stub(t, stubResponse{body: `{"run_id":"r","status":"running"}`})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	// A long poll interval must not hold the caller's ctx hostage.
	_, err := c.Runs.Wait(ctx, "r", &WaitOptions{Timeout: time.Hour, PollInterval: time.Hour})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want context.DeadlineExceeded, got %v", err)
	}
}
