package catentio

import (
	"context"
	"encoding/json"
)

// Body is the alias for arbitrary JSON request bodies — sugar so call
// sites don't have to spell out `map[string]any{...}` every time.
type Body = map[string]any

// Query is the alias for `?k=v` query maps. Values are stringified
// before being attached. nil values are dropped.
type Query = map[string]any

// withToken builds a RequestOptions carrying the resolved per-call
// Bearer (per-call override beats client-level APIKey).
func (c *Client) opts(token string, body any, query Query) *RequestOptions {
	return &RequestOptions{
		AuthToken: c.resolveToken(token),
		Body:      body,
		Query:     query,
	}
}

// ─── Workspaces (tenants) ────────────────────────────────────────────────

type WorkspacesResource struct{ c *Client }

func (r *WorkspacesResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/workspaces", r.c.opts(token, nil, nil))
}
func (r *WorkspacesResource) Show(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/workspaces/"+id, r.c.opts(token, nil, nil))
}
func (r *WorkspacesResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/workspaces", r.c.opts(token, input, nil))
}
func (r *WorkspacesResource) Destroy(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/workspaces/"+id, r.c.opts(token, nil, nil))
}
func (r *WorkspacesResource) SetState(ctx context.Context, id string, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/workspaces/"+id+"/state", r.c.opts(token, input, nil))
}

// ─── Agents ──────────────────────────────────────────────────────────────

type AgentsResource struct{ c *Client }

func (r *AgentsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/agents", r.c.opts(token, nil, nil))
}
func (r *AgentsResource) Get(ctx context.Context, slug, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/agents/"+slug, r.c.opts(token, nil, nil))
}
func (r *AgentsResource) Invoke(ctx context.Context, slug string, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/agents/"+slug+"/invoke", r.c.opts(token, input, nil))
}

// ─── Runs ────────────────────────────────────────────────────────────────

type RunsResource struct{ c *Client }

func (r *RunsResource) List(ctx context.Context, query Query, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/runs", r.c.opts(token, nil, query))
}
func (r *RunsResource) Get(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/runs/"+id, r.c.opts(token, nil, nil))
}
func (r *RunsResource) Cancel(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/runs/"+id+"/cancel", r.c.opts(token, nil, nil))
}

// ─── Projects + templates ────────────────────────────────────────────────

type ProjectsResource struct{ c *Client }

func (r *ProjectsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Get(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id, r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects", r.c.opts(token, input, nil))
}
func (r *ProjectsResource) ListAttachments(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/attachments", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) AddAttachment(ctx context.Context, id string, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/attachments", r.c.opts(token, input, nil))
}
func (r *ProjectsResource) ListTasks(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/tasks", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) GetTask(ctx context.Context, id, taskID, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/tasks/"+taskID, r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) ListSubtasks(ctx context.Context, id, taskID, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/tasks/"+taskID+"/subtasks", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) GetSubtask(ctx context.Context, id, taskID, subtaskID, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/tasks/"+taskID+"/subtasks/"+subtaskID, r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) ListAttempts(ctx context.Context, id, subtaskID, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/subtasks/"+subtaskID+"/attempts", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) ListArtifacts(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/artifacts", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) ListEvents(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/events", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Cost(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/projects/"+id+"/cost", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Pause(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/pause", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Resume(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/resume", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) Abandon(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/abandon", r.c.opts(token, nil, nil))
}
func (r *ProjectsResource) RunStep(ctx context.Context, id string, input Body, token string) (json.RawMessage, error) {
	if input == nil {
		input = Body{}
	}
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/run-step", r.c.opts(token, input, nil))
}
func (r *ProjectsResource) RetrySubtask(ctx context.Context, id, subtaskID, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/projects/"+id+"/subtasks/"+subtaskID+"/retry", r.c.opts(token, nil, nil))
}

type TemplatesResource struct{ c *Client }

func (r *TemplatesResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/templates", r.c.opts(token, nil, nil))
}

// ─── Tools ───────────────────────────────────────────────────────────────

type ToolsResource struct{ c *Client }

func (r *ToolsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/tools", r.c.opts(token, nil, nil))
}
func (r *ToolsResource) Get(ctx context.Context, slug, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/tools/"+slug, r.c.opts(token, nil, nil))
}
func (r *ToolsResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/tools", r.c.opts(token, input, nil))
}
func (r *ToolsResource) Update(ctx context.Context, slug string, patch Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/tools/"+slug, r.c.opts(token, patch, nil))
}
func (r *ToolsResource) Delete(ctx context.Context, slug, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/tools/"+slug, r.c.opts(token, nil, nil))
}

// ─── Skills ──────────────────────────────────────────────────────────────

type SkillsResource struct{ c *Client }

func (r *SkillsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/skills", r.c.opts(token, nil, nil))
}
func (r *SkillsResource) Get(ctx context.Context, slug, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/skills/"+slug, r.c.opts(token, nil, nil))
}

// ─── Memory ──────────────────────────────────────────────────────────────

type MemoryResource struct{ c *Client }

func (r *MemoryResource) Stats(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/memory/stats", r.c.opts(token, nil, nil))
}
func (r *MemoryResource) ListEntries(ctx context.Context, query Query, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/memory/entries", r.c.opts(token, nil, query))
}
func (r *MemoryResource) GetEntry(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/memory/entries/"+id, r.c.opts(token, nil, nil))
}
func (r *MemoryResource) CreateEntry(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/memory/entries", r.c.opts(token, input, nil))
}
func (r *MemoryResource) UpdateEntry(ctx context.Context, id string, patch Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/memory/entries/"+id, r.c.opts(token, patch, nil))
}

// ─── API keys ────────────────────────────────────────────────────────────

type APIKeysResource struct{ c *Client }

func (r *APIKeysResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/api-keys", r.c.opts(token, nil, nil))
}
func (r *APIKeysResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	if input == nil {
		input = Body{}
	}
	return r.c.API.Post(ctx, "/v1/api-keys", r.c.opts(token, input, nil))
}
func (r *APIKeysResource) Delete(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/api-keys/"+id, r.c.opts(token, nil, nil))
}

// ─── Billing ─────────────────────────────────────────────────────────────

type BillingResource struct{ c *Client }

func (r *BillingResource) Catalog(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/billing/catalog", r.c.opts(token, nil, nil))
}
func (r *BillingResource) Summary(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/billing/summary", r.c.opts(token, nil, nil))
}
func (r *BillingResource) Subscribe(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/billing/subscribe", r.c.opts(token, input, nil))
}

// ─── Cost ────────────────────────────────────────────────────────────────

type CostResource struct{ c *Client }

func (r *CostResource) Summary(ctx context.Context, query Query, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/cost/summary", r.c.opts(token, nil, query))
}

// ─── Integrations ────────────────────────────────────────────────────────

type IntegrationsResource struct{ c *Client }

func (r *IntegrationsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/integrations", r.c.opts(token, nil, nil))
}
func (r *IntegrationsResource) Configure(ctx context.Context, kind string, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Put(ctx, "/v1/integrations/"+kind, r.c.opts(token, input, nil))
}
func (r *IntegrationsResource) Delete(ctx context.Context, kind, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/integrations/"+kind, r.c.opts(token, nil, nil))
}

// ─── Webhooks (INBOUND gates; list-only — create/delete have no route) ───

type WebhooksResource struct{ c *Client }

func (r *WebhooksResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/webhooks", r.c.opts(token, nil, nil))
}
func (r *WebhooksResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/webhooks", r.c.opts(token, input, nil))
}
func (r *WebhooksResource) Delete(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/webhooks/"+id, r.c.opts(token, nil, nil))
}

// ─── Scheduled jobs ──────────────────────────────────────────────────────

type ScheduledJobsResource struct{ c *Client }

func (r *ScheduledJobsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/scheduled-jobs", r.c.opts(token, nil, nil))
}
func (r *ScheduledJobsResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/scheduled-jobs", r.c.opts(token, input, nil))
}
func (r *ScheduledJobsResource) Update(ctx context.Context, id string, patch Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/scheduled-jobs/"+id, r.c.opts(token, patch, nil))
}
func (r *ScheduledJobsResource) Delete(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/scheduled-jobs/"+id, r.c.opts(token, nil, nil))
}

// ─── Feature flags ───────────────────────────────────────────────────────

type FeatureFlagsResource struct{ c *Client }

func (r *FeatureFlagsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/feature-flags", r.c.opts(token, nil, nil))
}
func (r *FeatureFlagsResource) Set(ctx context.Context, flag string, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Put(ctx, "/v1/feature-flags/"+flag, r.c.opts(token, input, nil))
}

// ─── Files ───────────────────────────────────────────────────────────────

type FilesResource struct{ c *Client }

func (r *FilesResource) List(ctx context.Context, query Query, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/files", r.c.opts(token, nil, query))
}
func (r *FilesResource) Upload(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/files", r.c.opts(token, input, nil))
}
func (r *FilesResource) Delete(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/files/"+id, r.c.opts(token, nil, nil))
}

// ─── Output destinations ─────────────────────────────────────────────────

type OutputDestinationsResource struct{ c *Client }

func (r *OutputDestinationsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/output-destinations", r.c.opts(token, nil, nil))
}
func (r *OutputDestinationsResource) Get(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/output-destinations/"+id, r.c.opts(token, nil, nil))
}
func (r *OutputDestinationsResource) Create(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/output-destinations", r.c.opts(token, input, nil))
}
func (r *OutputDestinationsResource) Update(ctx context.Context, id string, patch Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/output-destinations/"+id, r.c.opts(token, patch, nil))
}
func (r *OutputDestinationsResource) Delete(ctx context.Context, id, token string) (json.RawMessage, error) {
	return r.c.API.Delete(ctx, "/v1/output-destinations/"+id, r.c.opts(token, nil, nil))
}

// ─── Discord ─────────────────────────────────────────────────────────────

type DiscordResource struct{ c *Client }

func (r *DiscordResource) Status(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/discord/status", r.c.opts(token, nil, nil))
}
func (r *DiscordResource) SendMessage(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/discord/send", r.c.opts(token, input, nil))
}

// ─── Gojo (sessions monitoring) ──────────────────────────────────────────

type GojoResource struct{ c *Client }

func (r *GojoResource) Sessions(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/gojo/sessions", r.c.opts(token, nil, nil))
}

// ─── Heartbeats ──────────────────────────────────────────────────────────

type HeartbeatsResource struct{ c *Client }

func (r *HeartbeatsResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/heartbeats", r.c.opts(token, nil, nil))
}
func (r *HeartbeatsResource) Config(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/heartbeats/config", r.c.opts(token, nil, nil))
}
func (r *HeartbeatsResource) UpdateConfig(ctx context.Context, patch Body, token string) (json.RawMessage, error) {
	return r.c.API.Patch(ctx, "/v1/heartbeats/config", r.c.opts(token, patch, nil))
}

// ─── System ──────────────────────────────────────────────────────────────

type SystemResource struct{ c *Client }

func (r *SystemResource) Info(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/system/info", r.c.opts(token, nil, nil))
}

// Health does not require auth — token is intentionally not threaded
// through. Mirrors the Node + Python SDK behaviour.
func (r *SystemResource) Health(ctx context.Context) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/system/health", &RequestOptions{})
}

// ─── Chat (live, REST-mode) ──────────────────────────────────────────────

type ChatResource struct{ c *Client }

func (r *ChatResource) Send(ctx context.Context, input Body, token string) (json.RawMessage, error) {
	return r.c.API.Post(ctx, "/v1/chat/send", r.c.opts(token, input, nil))
}
func (r *ChatResource) History(ctx context.Context, sessionID, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/chat/sessions/"+sessionID, r.c.opts(token, nil, nil))
}

// ─── Events (polled HTTP archive — there is no SSE/WS stream) ────────────

type EventsResource struct{ c *Client }

func (r *EventsResource) List(ctx context.Context, query Query, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/events", r.c.opts(token, nil, query))
}

// ─── Inbound webhooks (billing webhooks, read-only listing) ──────────────

type InboundWebhooksResource struct{ c *Client }

func (r *InboundWebhooksResource) List(ctx context.Context, token string) (json.RawMessage, error) {
	return r.c.API.Get(ctx, "/v1/billing/webhooks", r.c.opts(token, nil, nil))
}
