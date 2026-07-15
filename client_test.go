package catentio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func nowPlusSec(s int64) int64 { return time.Now().Unix() + s }

// captured holds the last (or all) requests the test server saw.
type captured struct {
	Method  string
	Path    string
	Query   string
	Headers http.Header
	Body    string
}

// newServer spins up an httptest.Server that records every request
// into `seen` and replies with a Forjio API envelope containing
// `{ok: true}`. Pass a non-nil `responder` to take over the response.
func newServer(t *testing.T, responder func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *[]captured) {
	t.Helper()
	seen := make([]captured, 0, 4)
	mu := &seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*mu = append(*mu, captured{
			Method:  r.Method,
			Path:    r.URL.Path,
			Query:   r.URL.RawQuery,
			Headers: r.Header.Clone(),
			Body:    string(body),
		})
		if responder != nil {
			responder(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"ok":true},"error":null,"meta":{"requestId":"req_test"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, mu
}

func newClient(t *testing.T, srv *httptest.Server, apiKey string) *Client {
	t.Helper()
	return NewClient(ClientOptions{
		BaseURL: srv.URL,
		APIKey:  apiKey,
	})
}

// ─── Construction ────────────────────────────────────────────────────────

func TestConstructionDefaultBaseURL(t *testing.T) {
	c := NewClient(ClientOptions{})
	if c.API.BaseURL != "https://catentio.com" {
		t.Fatalf("expected default base url, got %q", c.API.BaseURL)
	}
}

func TestConstructionWithSession(t *testing.T) {
	s := NewSession(SessionOptions{AccessToken: "s_tok"})
	c := NewClient(ClientOptions{BaseURL: "https://x.test", Session: s})
	if c.API.Session != s {
		t.Fatalf("session not wired in")
	}
}

func TestEnvBaseURLOverride(t *testing.T) {
	t.Setenv("CATENTIO_BASE_URL", "https://env.test")
	c := NewClient(ClientOptions{})
	if c.API.BaseURL != "https://env.test" {
		t.Fatalf("expected env base url, got %q", c.API.BaseURL)
	}
}

func TestEnvAPIKeyOverride(t *testing.T) {
	t.Setenv("CATENTIO_API_KEY", "env_tok")
	srv, seen := newServer(t, nil)
	c := NewClient(ClientOptions{BaseURL: srv.URL})
	if _, err := c.Workspaces.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "Bearer env_tok" {
		t.Fatalf("expected env API key, got %q", got)
	}
}

// ─── Bearer auth ─────────────────────────────────────────────────────────

func TestBearerFromAPIKey(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Workspaces.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "Bearer tok" {
		t.Fatalf("expected `Bearer tok`, got %q", got)
	}
}

func TestPerCallTokenOverridesAPIKey(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Workspaces.List(context.Background(), "override"); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "Bearer override" {
		t.Fatalf("expected per-call override, got %q", got)
	}
}

func TestSessionTokenUsedWhenNoAPIKey(t *testing.T) {
	srv, seen := newServer(t, nil)
	s := NewSession(SessionOptions{AccessToken: "s_tok"})
	c := NewClient(ClientOptions{BaseURL: srv.URL, Session: s})
	if _, err := c.Workspaces.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "Bearer s_tok" {
		t.Fatalf("expected session token, got %q", got)
	}
}

func TestNoAuthHeaderWhenNoToken(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := NewClient(ClientOptions{BaseURL: srv.URL})
	if _, err := c.System.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "" {
		t.Fatalf("expected no Authorization header, got %q", got)
	}
}

// ─── Round-trips for representative resource groups ──────────────────────

func TestWorkspacesCreatePosts(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Workspaces.Create(context.Background(), Body{"tier": "starter"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodPost {
		t.Fatalf("expected POST, got %s", (*seen)[0].Method)
	}
	if (*seen)[0].Path != "/v1/workspaces" {
		t.Fatalf("unexpected path %q", (*seen)[0].Path)
	}
	var got map[string]any
	_ = json.Unmarshal([]byte((*seen)[0].Body), &got)
	if got["tier"] != "starter" {
		t.Fatalf("body not posted: %s", (*seen)[0].Body)
	}
}

func TestWorkspacesDestroyDeletes(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Workspaces.Destroy(context.Background(), "ws_1", ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodDelete {
		t.Fatalf("expected DELETE")
	}
	if (*seen)[0].Path != "/v1/workspaces/ws_1" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestWorkspacesSetStatePatches(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Workspaces.SetState(context.Background(), "ws_1", Body{"state": "paused"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodPatch {
		t.Fatalf("expected PATCH")
	}
	if (*seen)[0].Path != "/v1/workspaces/ws_1/state" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestAgentsInvokePostsNested(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Agents.Invoke(context.Background(), "cimi", Body{"message": "hi"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/agents/cimi/invoke" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestRunsListWithQuery(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Runs.List(context.Background(), Query{"status": "running"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/runs" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
	if !strings.Contains((*seen)[0].Query, "status=running") {
		t.Fatalf("query: %q", (*seen)[0].Query)
	}
}

func TestProjectsRunStepPostsEmptyBody(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Projects.RunStep(context.Background(), "p_1", nil, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/projects/p_1/run-step" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
	if (*seen)[0].Method != http.MethodPost {
		t.Fatalf("expected POST")
	}
}

func TestProjectsRetrySubtaskPostsNested(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Projects.RetrySubtask(context.Background(), "p_1", "s_1", ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/projects/p_1/subtasks/s_1/retry" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestProjectsGetSubtaskPath(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Projects.GetSubtask(context.Background(), "p_1", "t_1", "s_1", ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/projects/p_1/tasks/t_1/subtasks/s_1" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestMemoryCreateEntryPosts(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Memory.CreateEntry(context.Background(), Body{"text": "note"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/memory/entries" || (*seen)[0].Method != http.MethodPost {
		t.Fatalf("unexpected: %s %s", (*seen)[0].Method, (*seen)[0].Path)
	}
}

func TestAPIKeysDeleteByID(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.APIKeys.Delete(context.Background(), "ak_1", ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodDelete || (*seen)[0].Path != "/v1/api-keys/ak_1" {
		t.Fatalf("unexpected: %s %s", (*seen)[0].Method, (*seen)[0].Path)
	}
}

func TestBillingSubscribePostsWithBody(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Billing.Subscribe(context.Background(), Body{"tier": "pro"}, ""); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal([]byte((*seen)[0].Body), &got)
	if got["tier"] != "pro" {
		t.Fatalf("body: %s", (*seen)[0].Body)
	}
}

func TestCostSummaryGetsWithQuery(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Cost.Summary(context.Background(), Query{"days": 30}, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains((*seen)[0].Query, "days=30") {
		t.Fatalf("query: %q", (*seen)[0].Query)
	}
}

func TestIntegrationsConfigurePutsKind(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Integrations.Configure(context.Background(), "slack", Body{"token": "xoxb-..."}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodPut || (*seen)[0].Path != "/v1/integrations/slack" {
		t.Fatalf("unexpected: %s %s", (*seen)[0].Method, (*seen)[0].Path)
	}
}

func TestScheduledJobsUpdatePatches(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.ScheduledJobs.Update(context.Background(), "sj_1", Body{"active": false}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodPatch || (*seen)[0].Path != "/v1/scheduled-jobs/sj_1" {
		t.Fatalf("unexpected: %s %s", (*seen)[0].Method, (*seen)[0].Path)
	}
}

func TestFeatureFlagsSetPuts(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.FeatureFlags.Set(context.Background(), "beta_chat", Body{"enabled": true}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Method != http.MethodPut || (*seen)[0].Path != "/v1/feature-flags/beta_chat" {
		t.Fatalf("unexpected: %s %s", (*seen)[0].Method, (*seen)[0].Path)
	}
}

func TestDiscordSendMessagePosts(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Discord.SendMessage(context.Background(), Body{"channelId": "C123", "content": "hi"}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/discord/send" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestSystemHealthNeedsNoAuth(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.System.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "" {
		t.Fatalf("expected no auth header on health, got %q", got)
	}
}

func TestChatHistoryPath(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Chat.History(context.Background(), "sess_1", ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/chat/sessions/sess_1" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

func TestInboundWebhooksListPath(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.InboundWebhooks.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Path != "/v1/billing/webhooks" {
		t.Fatalf("path: %q", (*seen)[0].Path)
	}
}

// ─── Envelope + error handling ───────────────────────────────────────────

func TestEnvelopeErrorBecomesTypedError(t *testing.T) {
	srv, _ := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"data":null,"error":{"code":"NOT_FOUND","message":"workspace not found"},"meta":{"requestId":"req_x"}}`))
	})
	c := newClient(t, srv, "tok")
	_, err := c.Workspaces.Show(context.Background(), "ws_404", "")
	if err == nil {
		t.Fatal("expected error")
	}
	te, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected *catentio.Error, got %T: %v", err, err)
	}
	if te.Code != "NOT_FOUND" || te.Status != 404 || te.RequestID != "req_x" {
		t.Fatalf("error fields: %+v", te)
	}
}

func TestEnvelopeDataUnwrap(t *testing.T) {
	srv, _ := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[{"id":"ws_1"}],"error":null,"meta":{"requestId":"req_y"}}`))
	})
	c := newClient(t, srv, "tok")
	raw, err := c.Workspaces.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"id":"ws_1"`) {
		t.Fatalf("envelope did not unwrap data: %s", raw)
	}
}

// ─── Refresh on 401 ──────────────────────────────────────────────────────

func TestRefreshOn401(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		auth := r.Header.Get("Authorization")
		// First call sees old token → 401; second call sees refreshed
		// token → 200 (the SDK should retry after refresh).
		if n == 1 || auth != "Bearer new_tok" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"data":null,"error":{"code":"UNAUTHENTICATED","message":"expired"},"meta":{"requestId":"req_a"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"ok":true},"error":null,"meta":{"requestId":"req_b"}}`))
	}))
	t.Cleanup(srv.Close)

	refreshed := int32(0)
	s := NewSession(SessionOptions{
		AccessToken: "old_tok",
		RefreshFn: func(_ ProfileData) (ProfileData, error) {
			atomic.AddInt32(&refreshed, 1)
			return ProfileData{AccessToken: "new_tok"}, nil
		},
	})
	c := NewClient(ClientOptions{BaseURL: srv.URL, Session: s})
	if _, err := c.Workspaces.List(context.Background(), ""); err != nil {
		t.Fatalf("expected success after refresh, got %v", err)
	}
	if atomic.LoadInt32(&refreshed) == 0 {
		t.Fatal("RefreshFn was never invoked")
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("expected at least 2 server calls, got %d", calls)
	}
}

// ─── Proactive refresh on near-expiry ────────────────────────────────────

func TestProactiveRefreshOnNearExpiry(t *testing.T) {
	srv, seen := newServer(t, nil)
	refreshed := int32(0)
	// Token expiring 10s from now — well inside the 300s default buffer.
	s := NewSession(SessionOptions{
		AccessToken: "stale",
		ExpiresAt:   nowPlusSec(10),
		RefreshFn: func(_ ProfileData) (ProfileData, error) {
			atomic.AddInt32(&refreshed, 1)
			return ProfileData{AccessToken: "fresh", ExpiresAt: nowPlusSec(3600)}, nil
		},
	})
	c := NewClient(ClientOptions{BaseURL: srv.URL, Session: s})
	if _, err := c.Workspaces.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&refreshed) == 0 {
		t.Fatal("expected proactive refresh")
	}
	if got := (*seen)[0].Headers.Get("Authorization"); got != "Bearer fresh" {
		t.Fatalf("expected refreshed token on the wire, got %q", got)
	}
}

// ─── Body marshalling ────────────────────────────────────────────────────

func TestBodyMarshalledAsJSON(t *testing.T) {
	srv, seen := newServer(t, nil)
	c := newClient(t, srv, "tok")
	if _, err := c.Webhooks.Create(context.Background(), Body{"url": "https://x.test/hook", "events": []string{"a", "b"}}, ""); err != nil {
		t.Fatal(err)
	}
	if (*seen)[0].Headers.Get("Content-Type") != "application/json" {
		t.Fatalf("missing JSON content-type: %v", (*seen)[0].Headers)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte((*seen)[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body["url"] != "https://x.test/hook" {
		t.Fatalf("body: %s", (*seen)[0].Body)
	}
}
