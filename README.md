# catentio-saas (Go)

Official Go SDK for the [catentio-saas-go](https://catentio.com) control
plane. 1:1 parity with [`@forjio/catentio-saas-node`](../node) and
[`catentio_saas` (Python)](../python) — same 25 resource namespaces,
same Bearer auth via Huudis OIDC, same `{data, error, meta}` envelope.

## Install

```bash
go get github.com/hachimi-cat/catentio-saas-go
```

## Quickstart

### Static API key (server-to-server)

```go
package main

import (
    "context"
    "fmt"

    catentio "github.com/hachimi-cat/catentio-saas-go"
)

func main() {
    c := catentio.NewClient(catentio.ClientOptions{
        APIKey: "cat_pk_...",
    })
    raw, err := c.Workspaces.List(context.Background(), "")
    if err != nil { panic(err) }
    fmt.Println(string(raw))
}
```

### Bearer session (CLI / device-flow)

```go
import (
    catentio "github.com/hachimi-cat/catentio-saas-go"
    huudis "github.com/hachimi-cat/huudis-go"
)

// huudisClient performs the Huudis device-flow login elsewhere in your app.
session := catentio.NewSession(catentio.SessionOptions{
    AccessToken:  "...",
    RefreshToken: "...",
    ExpiresAt:    1_800_000_000,
    Issuer:       "https://huudis.com",
    ClientID:     "catentio-cli",
    // Single-flight refresh hook — wire huudis-go's RefreshAccessToken.
    RefreshFn: func(cur catentio.ProfileData) (catentio.ProfileData, error) {
        tok, err := huudisClient.RefreshAccessToken(context.Background(), cur.RefreshToken)
        if err != nil { return cur, err }
        return catentio.ProfileData{
            AccessToken:  tok.AccessToken,
            RefreshToken: tok.RefreshToken,
            ExpiresAt:    time.Now().Unix() + int64(tok.ExpiresIn),
            Issuer:       cur.Issuer,
            ClientID:     cur.ClientID,
            Scope:        tok.Scope,
        }, nil
    },
})

c := catentio.NewClient(catentio.ClientOptions{Session: session})
projects, err := c.Projects.List(context.Background(), "")
```

The Session keeps refresh single-flight so concurrent calls don't burn
the Huudis refresh-token family (Huudis revokes the entire family on
reuse).

## Resource namespaces

| Namespace | Routes |
|---|---|
| `c.Workspaces` | `List`, `Show`, `Create`, `Destroy`, `SetState` |
| `c.Agents` | `List`, `Get`, `Invoke` |
| `c.Runs` | `List`, `Get`, `Cancel` |
| `c.Projects` | `List`, `Get`, `Create`, `ListAttachments`, `AddAttachment`, `ListTasks`, `GetTask`, `ListSubtasks`, `GetSubtask`, `ListAttempts`, `ListArtifacts`, `ListEvents`, `Cost`, `Pause`, `Resume`, `Abandon`, `RunStep`, `RetrySubtask` |
| `c.Templates` | `List` |
| `c.Tools` | `List`, `Get`, `Create`, `Update`, `Delete` |
| `c.Skills` | `List`, `Get` |
| `c.Memory` | `Stats`, `ListEntries`, `GetEntry`, `CreateEntry`, `UpdateEntry` |
| `c.APIKeys` | `List`, `Create`, `Delete` |
| `c.Billing` | `Catalog`, `Summary`, `Subscribe` |
| `c.Cost` | `Summary` |
| `c.Integrations` | `List`, `Configure`, `Delete` |
| `c.Webhooks` | `List`, `Create`, `Delete` |
| `c.ScheduledJobs` | `List`, `Create`, `Update`, `Delete` |
| `c.FeatureFlags` | `List`, `Set` |
| `c.Files` | `List`, `Upload`, `Delete` |
| `c.OutputDestinations` | `List`, `Get`, `Create`, `Update`, `Delete` |
| `c.Discord` | `Status`, `SendMessage` |
| `c.Gojo` | `Sessions` |
| `c.Heartbeats` | `List`, `Config`, `UpdateConfig` |
| `c.System` | `Info`, `Health` (unauth) |
| `c.Chat` | `Send`, `History` |
| `c.Events` | `List` |
| `c.InboundWebhooks` | `List` |

Every method takes a trailing `token string` to override the
client-level Bearer for a single call (pass `""` to use the default).
Methods return `json.RawMessage` plus an `error` — caller decides how
to decode each route's specific payload.

## Errors

```go
import "errors"

_, err := c.Workspaces.Show(ctx, "ws_404", "")
var apiErr *catentio.Error
if errors.As(err, &apiErr) {
    fmt.Println(apiErr.Code, apiErr.Message, apiErr.Status, apiErr.RequestID)
}
var netErr *catentio.NetworkError
if errors.As(err, &netErr) {
    fmt.Println("transport failure:", netErr.Message)
}
```

## Source

<https://github.com/hachimi-cat/catentio-saas-go>

## License

MIT
