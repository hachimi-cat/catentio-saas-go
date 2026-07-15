// Package catentio is the official Go SDK for saas-catentio.
//
// 1:1 parity with @forjio/catentio-saas-node v0.1.0:
//
//   - 25 resource namespaces wrapping every CP route module.
//   - Bearer auth via the Huudis OIDC device flow (carry an access_token
//     in a Session, or hand a static API key to the client constructor).
//   - Forjio API envelope unwrap (`{data, error, meta}`) with `*Error`
//     carrying status, request_id, and details.
//   - Single-flight refresh hook (caller-supplied) so concurrent calls
//     don't burn the Huudis refresh-token family.
//
// Mirrors the Node + Python SDK shape. The Session is intentionally
// slim — there is no Go @forjio/sdk equivalent yet, so we inline the
// pattern same as the Python SDK does.
package catentio

import (
	"net/http"
	"os"
)

// Client is the high-level SDK surface — instantiate once, hold for
// the lifetime of your process.
type Client struct {
	API    *ApiClient
	APIKey string

	Workspaces         *WorkspacesResource
	Agents             *AgentsResource
	Runs               *RunsResource
	Projects           *ProjectsResource
	Templates          *TemplatesResource
	Tools              *ToolsResource
	Skills             *SkillsResource
	Memory             *MemoryResource
	APIKeys            *APIKeysResource
	Billing            *BillingResource
	Cost               *CostResource
	Integrations       *IntegrationsResource
	Webhooks           *WebhooksResource
	ScheduledJobs      *ScheduledJobsResource
	FeatureFlags       *FeatureFlagsResource
	Files              *FilesResource
	OutputDestinations *OutputDestinationsResource
	Discord            *DiscordResource
	Gojo               *GojoResource
	Heartbeats         *HeartbeatsResource
	System             *SystemResource
	Chat               *ChatResource
	Events             *EventsResource
	InboundWebhooks    *InboundWebhooksResource
}

// ClientOptions configures NewClient.
type ClientOptions struct {
	// BaseURL — defaults to env `CATENTIO_BASE_URL`, then DefaultBaseURL.
	BaseURL string
	// Session — Bearer session with optional refresh hook. Mutually
	// orthogonal with APIKey: when both are set, APIKey wins per call.
	Session *Session
	// APIKey — static `cat_pk_...` key. Falls back to env `CATENTIO_API_KEY`.
	// NOTE: API keys are verified by the catentio RUNTIME, not by the control
	// plane — the CP only accepts the portal session header (and a Huudis JWT
	// on billing/chat/workspaces).
	APIKey string
	// HTTP — supply your own *http.Client for custom timeouts / transports.
	HTTP *http.Client
}

// NewClient builds a Client. Reads CATENTIO_BASE_URL + CATENTIO_API_KEY
// from env when ClientOptions leaves them empty.
func NewClient(opts ClientOptions) *Client {
	apiKey := opts.APIKey
	if apiKey == "" {
		apiKey = os.Getenv("CATENTIO_API_KEY")
	}
	api := NewApiClient(ApiClientOptions{
		BaseURL: opts.BaseURL,
		Session: opts.Session,
		HTTP:    opts.HTTP,
	})
	c := &Client{API: api, APIKey: apiKey}
	c.Workspaces = &WorkspacesResource{c: c}
	c.Agents = &AgentsResource{c: c}
	c.Runs = &RunsResource{c: c}
	c.Projects = &ProjectsResource{c: c}
	c.Templates = &TemplatesResource{c: c}
	c.Tools = &ToolsResource{c: c}
	c.Skills = &SkillsResource{c: c}
	c.Memory = &MemoryResource{c: c}
	c.APIKeys = &APIKeysResource{c: c}
	c.Billing = &BillingResource{c: c}
	c.Cost = &CostResource{c: c}
	c.Integrations = &IntegrationsResource{c: c}
	c.Webhooks = &WebhooksResource{c: c}
	c.ScheduledJobs = &ScheduledJobsResource{c: c}
	c.FeatureFlags = &FeatureFlagsResource{c: c}
	c.Files = &FilesResource{c: c}
	c.OutputDestinations = &OutputDestinationsResource{c: c}
	c.Discord = &DiscordResource{c: c}
	c.Gojo = &GojoResource{c: c}
	c.Heartbeats = &HeartbeatsResource{c: c}
	c.System = &SystemResource{c: c}
	c.Chat = &ChatResource{c: c}
	c.Events = &EventsResource{c: c}
	c.InboundWebhooks = &InboundWebhooksResource{c: c}
	return c
}

// resolveToken returns the Bearer to use for a single call. Per-call
// override beats client-level APIKey. When both are empty we leave it
// to ApiClient to pull from Session.
func (c *Client) resolveToken(token string) string {
	if token != "" {
		return token
	}
	return c.APIKey
}
