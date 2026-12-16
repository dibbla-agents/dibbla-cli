# Dibbla Go SDK (`sdk-go`)

The Go SDK at `github.com/dibbla-agents/sdk-go` is how Go workers register **functions** and **jobs** with the Dibbla workflow runtime. A worker is a long-lived process that opens a gRPC connection to the platform, declares what it can do, and handles incoming events. The platform's workflow registry is the single source of truth — once your worker is connected, its functions become callable from any workflow YAML by `(server, function)` pair, and its jobs run as **pipeline jobs** — a pipeline (on a cron schedule, or via a pipeline webhook) makes the platform dispatch a `job_trigger` gRPC event to the worker. There is no `job_trigger` workflow-YAML node type. Pipelines — the schedule, the concurrency policy and the `pipeline.run.*` alerts that make a scheduled batch worth trusting — are their own subject: see [pipelines.md](pipelines.md).

This doc covers building workers. For the workflow side (calling registered functions from YAML, validator errors, the agent+tools pattern), see [workflows.md](workflows.md). For deploying the worker as a Dibbla app, see [platform.md](platform.md).

## 1. When to use the SDK

| Goal | Use |
|---|---|
| Add a new function to the workflow function registry | **SDK** — `sdk.NewSimpleFunction` (this is the one for your own module; `sdk.NewFunction` is in-repo-only — see §5.2) |
| Run a long-running background job that reports progress to the dashboard | **SDK** — `jobs.JobHandler` + `server.RegisterJob` |
| Run that job every night, and be told when it breaks or stops running | **SDK** for the job + a **pipeline** for the schedule and the alerts — see [pipelines.md](pipelines.md) |
| Call third-party APIs using a workflow user's OAuth tokens (Google/Microsoft/GitHub) | **SDK** — advanced `Function[In, Out]` with `gs.OAuth` (in-repo workers only — see §5.2) |
| Offer your functions as MCP tools at an address of their own, to the people an app's access list admits | **SDK** worker deployed as an app with `mcp: <name>` in `dibbla.yaml`; see [manifest.md](manifest.md) § 13.5 |
| Deploy a regular HTTP app (web server, frontend, REST API) | `dibbla deploy` with a `Dockerfile`, **no SDK needed** |
| Build / iterate / call a workflow without writing Go | `dibbla wf` commands — see [workflows.md](workflows.md) |

The SDK is for **extending** the platform with custom Go logic. If you just want to run a Go HTTP server on Dibbla, you don't need the SDK at all.

## 2. Install

```bash
go get github.com/dibbla-agents/sdk-go@latest
```

- **Go ≥ 1.23.1** required.
- Single import: `import "github.com/dibbla-agents/sdk-go"` (the package name is `sdk`, not `sdkgo`).
- If you're migrating from a pre-1.0 internal SDK path, swap the import; the public API surface is the same.

## 3. Mental model

A worker process:

1. Calls `sdk.New(...Option)` to build a `*sdk.Server`.
2. Calls `server.RegisterFunction(...)` and `server.RegisterJob(...)` for everything it exposes.
3. Calls `server.Start()` — opens a gRPC connection, sends a registration broadcast (server name + function list + job schemas), then **blocks forever** dispatching incoming events.

The platform sees a worker as a `(server_name, [functions], [jobs])` triple. Workflow YAML references a function by **server + function name**, so renaming `WithServerName` is a breaking change for every workflow that references your functions. Pick a name early and keep it.

## 4. Server bootstrap

```go
package main

import (
    "log"
    "os"

    "github.com/dibbla-agents/sdk-go"
)

func main() {
    server, err := sdk.New(
        sdk.WithServerName("my-worker"),
        sdk.WithServerApiToken(os.Getenv("SERVER_API_TOKEN")),
    )
    if err != nil {
        log.Fatal(err)
    }

    // Register functions and jobs here, before Start().

    if err := server.Start(); err != nil {
        log.Fatal(err)
    }
}
```

`Start()` does its own `select {}` at the end — control never returns. Register everything first.

### Options (`sdk.Option`)

All options are functional; pass any subset to `sdk.New`. Each option also has an env var fallback so a Docker image can be configured without code changes.

| Option | Env var | Default | Notes |
|---|---|---|---|
| `WithServerName(name)` | `SERVER_NAME` | `codex-go-worker` | Unique per worker. Functions are keyed by `(server_name, function_name)`. |
| `WithServerApiToken(t)` | `SERVER_API_TOKEN` | _(empty)_ | A **personal API token (`ak_…`)** from the Dibbla console — **not** the internal `WORKFLOW_SERVER_API_TOKEN`. Required against production. See §8. |
| `WithOrgID(id)` | `SERVER_ORG_ID` | _(token's default org)_ | Pin registration to a specific org when the token owner belongs to several. The owner must be a member. |
| `WithGrpcServerAddress(a)` | `GRPC_SERVER_ADDRESS` | `DIBBLA_GRPC_SERVER_ADDRESS` (set by the platform), else `grpc.dibbla.com:443` | **Leave unset in a deployed worker** (§8). For a worker you run yourself: `grpc.<domain>:443` for a self-hosted install, `localhost:50051` for a local workflow server. |
| `WithGrpcTLS(bool)` | `GRPC_USE_TLS` (`true`/`false`/`1`) | _auto-detect_ | Auto-on for `*.dibbla.com`, auto-off for `localhost`/`127.0.0.1`/`[::1]`. |
| `WithCodexEnvPath(path)` | `CODEX_ENV_PATH` | _(none)_ | Loads an additional `.env` after the default `.env`. |
| `WithPingInterval(sec)` | — | `30` | gRPC ping cadence (`0` disables). |

`sdk.New(...)` calls `godotenv.Load()` itself, so a `.env` next to your binary is picked up automatically.

## 5. Functions

Two builders. Pick `SimpleFunction` unless you specifically need event/state context — see §8 for why.

### 5.1 `SimpleFunction[In, Out]` — the default

For pure input → output transformations. This is the only builder that compiles cleanly from a project outside the `sdk-go` module.

```go
type GreetingInput  struct{ Name string `json:"name"` }
type GreetingOutput struct{ Message string `json:"message"` }

server.RegisterFunction(
    sdk.NewSimpleFunction[GreetingInput, GreetingOutput](
        "greeting", "1.0.0", "Greet a user by name",
    ).
        WithHandler(func(in GreetingInput) (GreetingOutput, error) {
            return GreetingOutput{Message: "Hello, " + in.Name + "!"}, nil
        }).
        WithTags("utility", "greeting"),
)
```

The generic `In` and `Out` types drive automatic JSON schema generation — the platform uses these schemas to render input forms in the dashboard, so add `json:"..."` tags on every field that should appear.

`SimpleFunction` does **not** expose `WithCacheTTL`; if you need caching, upgrade to `Function`.

### 5.1a Function annotations — mark reads so clients can run them without asking (≥ v0.0.29)

Declare what a call does, on either builder. Connector MCP marks each tool with it; a client that uses the marking can run a read-only function without asking, and a destructive one stays marked as such. Whether a client asks at all is its own setting (Claude Code runs marked reads without asking in plan mode and asks for every tool in its default mode), so never promise the person that no dialog appears.

```go
sdk.NewSimpleFunction[In, Out]("find_customer", "1.0.0", "Find a customer").
    WithReadOnly(true).  // changes nothing
    WithOrgOnly(true).   // reaches only the organization's own data (no third-party service, no internet)
    WithHandler(find)

sdk.NewSimpleFunction[In, Out]("save_customer", "1.0.0", "Save a customer").
    WithIdempotent(true).WithDestructive(false).WithOrgOnly(true).
    WithHandler(save)

sdk.NewSimpleFunction[In, Out]("delete_customer", "1.0.0", "Delete a customer").
    WithDestructive(true).
    WithHandler(del)
```

Undeclared means cautious: not read-only, destructive, not idempotent, reaching outside the organization — exactly how a function with no annotations (or built with sdk-go < v0.0.29) is marked, so every call asks. Declare `WithReadOnly(true)` only when the function really changes nothing; it is a promise, not checked by the platform, and not access control. When writing a Connector, set these on every function: reads → `WithReadOnly(true)`, writes that only add/save → `WithDestructive(false)`, deletes/overwrites → `WithDestructive(true)`; add `WithOrgOnly(true)` when the function touches only the organization's own data.

### 5.2 `Function[In, Out]` — with event + global state

**In-repo only.** `Function[In, Out]` / `sdk.NewFunction` can only be built from **inside the `sdk-go` module** — its `WithHandler` takes `*types.EventMessage` and `*state.GlobalState` from `sdk-go/internal/…`, which Go's `internal/` rule makes unimportable from any other module. **Off-repo user code must use `NewSimpleFunction`** (§5.1); reach for `NewFunction` only when your worker lives inside `sdk-go` (see the footgun below).

The handler signature exposes `*types.EventMessage` (workflow/run/node ids) and `*state.GlobalState` (RPC client, gRPC cache, OAuth client). This is what you need for OAuth, cross-function calls via RPC, or per-function cache control.

```go
import (
    "github.com/dibbla-agents/sdk-go"
    "github.com/dibbla-agents/sdk-go/internal/state"
    "github.com/dibbla-agents/sdk-go/internal/types"
)

server.RegisterFunction(
    sdk.NewFunction[Input, Output]("fancy_fn", "1.0.0", "...").
        WithHandler(func(in Input, event *types.EventMessage, gs *state.GlobalState) (Output, error) {
            // event.Workflow, event.Node, event.Run available
            // gs.RpcClient, gs.GrpcCache, gs.OAuth available
            return out, nil
        }).
        WithCacheTTL(5 * time.Minute). // per-function result cache; 0 disables
        WithTags("advanced"),
)
```

**Footgun: `Function[In, Out]` requires importing `internal/state` and `internal/types`.** Go's `internal/` rule blocks those imports from any module other than `sdk-go` itself. In practice this means `Function[In, Out]` is only usable when your worker code lives **inside** the `sdk-go` repo (e.g. as a file under `cmd/worker/examples/`), or in a fork/vendor of it. External modules are restricted to `SimpleFunction` — if you need OAuth or RPC from outside the SDK module, contribute the function to sdk-go's `cmd/worker/examples/` directory instead of trying to add it from your own module.

## 6. Jobs

Long-running work that needs progress reporting, structured task tracking, and dashboard visibility. Registered with `server.RegisterJob` and invoked as a **pipeline job** — a pipeline (typically on a cron schedule) makes the platform send the worker a `job_trigger` gRPC event; there is no workflow-YAML node named `job_trigger`. Return an error to make the run fail: that is what raises `pipeline.run.failed`. The consumer side — binding the job to a cron and a concurrency policy, and the alerts — is in [pipelines.md](pipelines.md). Each trigger runs asynchronously: it spawns a goroutine on the worker and streams events back over gRPC.

The `JobHost` abstraction was **removed** (see commit `0f2b190`). Register jobs directly on the server. Any tutorial or snippet that calls `server.NewJobHost(...)` or `jobs.NewJobHost(...)` is for an older SDK and will not compile.

### 6.1 The `JobHandler` interface

Implement four methods:

```go
import "github.com/dibbla-agents/sdk-go/jobs"

type DataProcessingJob struct{}

func (j *DataProcessingJob) GetJobID() string   { return "data_processing" }
func (j *DataProcessingJob) GetJobName() string { return "Data Processing Pipeline" }

func (j *DataProcessingJob) GetParameters() []jobs.JobParameter {
    return []jobs.JobParameter{
        {Name: "source",      Type: "string",  Required: true},
        {Name: "destination", Type: "string",  Required: true},
        {Name: "batch_size",  Type: "integer", Required: false, Default: 100},
        {Name: "dry_run",     Type: "boolean", Required: false, Default: false},
    }
}

func (j *DataProcessingJob) Execute(ctx *jobs.JobContext) error {
    src := ctx.GetStringArg("source", "")
    dst := ctx.GetStringArg("destination", "")
    batch := ctx.GetIntArg("batch_size", 100)
    dry := ctx.GetBoolArg("dry_run", false)

    ctx.Logger.Info(fmt.Sprintf("processing %s -> %s (batch=%d, dry=%v)", src, dst, batch, dry))

    ctx.Logger.TaskStarted("fetch")
    for i := 1; i <= 5; i++ {
        ctx.Logger.Progress(i, 5, fmt.Sprintf("file %d/5", i))
    }
    ctx.Logger.CompleteProgress()
    ctx.Logger.TaskCompleted()

    return nil // returning an error sends job_failed automatically
}
```

`GetParameters()` is what makes the dashboard render an input form — declare every argument up front, with `Type` as one of `string` / `integer` / `boolean` / `number`.

Two optional pieces (sdk-go **v0.0.27+**) that the console's Pipelines tab shows — see [pipelines.md](pipelines.md) § 4–5:

- **Writes to:** implement `jobs.DatabaseWriter` — `func (j *DataProcessingJob) WritesToDatabase() string { return "analytics" }` — and every pipeline running the job shows that database and the app that owns it.
- **Stop:** `*jobs.JobContext` is a `context.Context` that is cancelled when someone presses **Stop run**. Pass `ctx` to I/O, check `ctx.IsCancelled()` before each write and `return ctx.Err()`; the run then ends *Stopped*, not failed.

### 6.2 Registration

```go
server.RegisterJob(&DataProcessingJob{})
// ...register others...
server.Start() // blocks; jobs are advertised in the registration broadcast
```

### 6.3 `JobContext`

| Field / method | Purpose |
|---|---|
| `RunID, JobID, JobName` | Identifiers for this run. `RunID` is also the workflow run id. |
| `Args map[string]interface{}` | Raw arguments from the trigger payload. |
| `GetStringArg(name, default)` | Type-safe accessor; falls back to `default` on missing/wrong type. |
| `GetIntArg`, `GetBoolArg`, `GetFloat64Arg` | Same shape, other types. JSON numbers arrive as `float64`; the int helper converts. |
| `Logger` | See §7. |

Returning `nil` from `Execute` sends a `job_completed` event. Returning an error sends `job_failed` with the error string in `meta.error` — wrap with `fmt.Errorf("phase failed: %w", err)` so the dashboard message is useful.

## 7. Logger API

Every job has a `*jobs.Logger` on its context. Each call sends a gRPC event (visible in the dashboard) **and** writes a timestamped line to stdout (visible in `dibbla logs <app>`).

```go
// Levels
ctx.Logger.Info("loaded config")
ctx.Logger.Warn("rate limit at 80%")
ctx.Logger.Error("retry budget exhausted") // does NOT fail the job — return an error for that

// Task lifecycle (a task is a labelled phase within a job)
ctx.Logger.TaskStarted("fetch")
ctx.Logger.TaskCompleted()           // pairs with the most-recent TaskStarted
ctx.Logger.TaskFailed(err)
ctx.Logger.TaskSkipped("validation disabled")

// Progress (within a task)
ctx.Logger.Progress(current, total, "msg")  // determinate; renders a bar in console
ctx.Logger.ProgressIndeterminate(seen, "scanning")
ctx.Logger.CompleteProgress()               // always call before next TaskStarted

// Scoped logger
taskLog := ctx.Logger.WithTask("export")
taskLog.Info("...")
ctx.Logger.WithWriter(myBuf) // redirect console output (gRPC stream is unaffected)
```

`Error("...")` is a log line, not a job failure. To fail the job, **return** an error from `Execute`.

## 8. Authentication, endpoint & TLS

The gRPC endpoint is **auth-proxied**: on connect, your `SERVER_API_TOKEN` is validated against the central auth service, and the functions you register are **scoped to that token's organization**.

**The token must be a personal API token (`ak_…`) created in the Dibbla console.** Do **not** use the platform-internal `WORKFLOW_SERVER_API_TOKEN` — that's a shared service token for in-cluster system workers; it won't scope your functions to your org and is not for user-built workers.

```go
server, _ := sdk.New(
    sdk.WithServerName("my-worker"),
    sdk.WithServerApiToken(os.Getenv("SERVER_API_TOKEN")), // ak_… from the console
)
```

**Endpoint** (`GRPC_SERVER_ADDRESS`):

- **Deployed on Dibbla: leave it unset.** The platform gives every app the gRPC address of the installation it runs on (`DIBBLA_GRPC_SERVER_ADDRESS`), and the SDK uses it when `GRPC_SERVER_ADDRESS` is unset — the same worker connects to the right server on Dibbla cloud and on a self-hosted install. Set it only to reach a different server on purpose, and know that a value in `dibbla.yaml` `environment:` outranks everything set later with `apps update -e` or a secret.
- **A worker you run yourself** (laptop, CI, another host) — set it in that process's environment or its local `.env`:
  - Dibbla cloud: `grpc.dibbla.com:443` (the default, TLS).
  - Self-hosted install: `grpc.<your-domain>:443` (whatever hostname your install exposes the workflow server on).
  - Local workflow server on your laptop: `localhost:50051` (auto-detected as no-TLS).

An option passed in code outranks its env var and the platform's address, so keep the address out of the code of a worker you deploy:

```go
sdk.WithGrpcServerAddress("localhost:50051") // local runs only; TLS auto-off for localhost
sdk.WithGrpcTLS(true)                          // force TLS on a non-standard host
// GRPC_USE_TLS=false ./my-worker               // env wins over auto-detect
```

**Organization scoping.** Your functions are visible **only to users in the same org as the token** — in `dibbla functions list` and the dashboard. If a function "doesn't show up", a token/org mismatch is the first thing to check. If the token owner belongs to several orgs, pin one with `WithOrgID("org_…")` / `SERVER_ORG_ID` (the owner must be a member); otherwise the token's default org is used.

`CODEX_DEBUG=true` enables verbose gRPC logging.

### 8.1 Connection troubleshooting

These cost real debugging time — check them before suspecting your handler code:

- **Worker hangs at `Connecting with TLS to …` with no error and no `✅ … successfully connected`.** This is almost always grpc-go's **client-side DNS resolver**, not the platform. Its `dns` resolver issues an extra `TXT _grpc_config.<host>` service-config lookup that silently stalls (~20s/attempt) on split-DNS / VPN / Tailscale networks where that record isn't answered. Current `sdk-go` disables that lookup — make sure you're on a recent version (`go get github.com/dibbla-agents/sdk-go@latest`). To confirm it's *your* DNS and not the server, point a local run at a numeric IP (`GRPC_SERVER_ADDRESS=<ip>:443`): if that connects, it's your resolver. (`grpcurl` uses a different resolver, so "grpcurl works" does **not** rule this out.)
- **A deployed worker dials a server other than its own installation's** (e.g. `grpc.dibbla.com` on a self-hosted install — the `Connecting … to <address>` log line names it). Something pinned the address: a `GRPC_SERVER_ADDRESS` line in `dibbla.yaml` `environment:` (it outranks `apps update -e` and secrets — remove the line and deploy), a `WithGrpcServerAddress(...)` in the code, or an `sdk-go` too old to read the platform's address (`go get github.com/dibbla-agents/sdk-go@latest`).
- **`Registered N functions` is logged, but the function isn't in `dibbla functions list` / the dashboard.** That log means the worker *sent* its list, not that the engine accepted it. Usual causes: (1) **org mismatch** — you're viewing a different org than the token's (see scoping above); (2) the stream connects, then **drops every ~30s with a `502` and reconnects** — that's an ingress/proxy not doing full-duplex gRPC streaming, a **platform-side infra** issue (not your worker). 
- **Registration is ephemeral.** Functions exist only while the worker's gRPC stream is open; they vanish the instant it disconnects and reappear on reconnect. A flapping connection means a function that blinks in and out of the registry.

## 9. OAuth on behalf of the workflow user

Available via `gs.OAuth` on advanced `Function[In, Out]` handlers — which, per the §5.2 footgun, only compile **inside the `sdk-go` module** (off-repo workers cannot import `internal/oauth`, `internal/state`, `internal/types`). This pattern is in-repo-only; external user code built with `NewSimpleFunction` cannot obtain `gs.OAuth`.

```go
import (
    "github.com/dibbla-agents/sdk-go/internal/oauth"
    "github.com/dibbla-agents/sdk-go/internal/state"
    "github.com/dibbla-agents/sdk-go/internal/types"
)

func GetGoogleTokenFunction() sdk.FunctionBuilder {
    return sdk.NewFunction[Input, Output]("get_google_token", "1.0.0", "...").
        WithHandler(func(in Input, event *types.EventMessage, gs *state.GlobalState) (Output, error) {
            if gs.OAuth == nil {
                return Output{}, fmt.Errorf("OAuth client not available")
            }
            ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
            defer cancel()

            tok, err := gs.OAuth.GetAccessToken(ctx, oauth.ProviderGoogle, event.Run)
            if err != nil {
                return Output{}, fmt.Errorf("get token: %w", err)
            }
            // tok.AccessToken / tok.TokenType / tok.ExpiresAt / tok.Provider
            return Output{Token: tok.AccessToken}, nil
        })
}
```

- Providers: `oauth.ProviderGoogle`, `oauth.ProviderMicrosoft`, `oauth.ProviderGitHub`.
- `event.Run` is required — OAuth is scoped to the workflow run's authenticated user. This is why OAuth is impossible from `SimpleFunction` (no event handle).
- Capability discovery: `gs.OAuth.GetConnectedProviders(ctx, event.Run)` returns `map[string]*ProviderStatus` with `Email`, `LastUsed`, `Scopes`.
- Errors: assert `*oauth.OAuthError` with `Code` `"not_connected"` or `"token_expired"` to surface a useful dashboard message.

To request additional Google scopes (Drive, Calendar, Sheets, Gmail) at deploy time, see the `--google-scopes` flag in [reference.md](reference.md) and the auth-header / scope brokering section of [platform.md](platform.md).

## 10. Capability providers — replacing a platform built-in (rare, ≥ v0.0.20)

A **capability provider** lets a worker replace the platform's built-in implementation behind one agent capability seat — today `tool_search` (the relevance scorer) and `memory` (history selection). *Not to be confused with OAuth connected providers (§9).* This is an org-level extension mechanism, not something a normal workflow needs: agents get built-in tool search and memory without any provider, and a workflow only uses yours when it explicitly binds it via `capability_providers:` on an agent node (see [workflows.md](workflows.md) §6 → Capability providers, including the decision gate for when this is and isn't the right tool).

A provider is a struct literal with one closure — no interface to implement — registered alongside functions and jobs, announced automatically on startup and reconnect:

```go
// tool_search seat: the engine offers tool stubs, you return an ordered subset.
server.RegisterCapabilityProvider(sdk.ToolSearchProvider{
    Name:        "org-ranker",
    Description: "Ranks offered tools with our own heuristic.",
    Version:     "1.0.0",
    Select: func(query string, stubs []sdk.ProviderStub, topN int) ([]string, error) {
        // rank/filter stubs (name + description); return tool names, truncated to topN
    },
})

// memory seat: the engine hands you the stored turns, you return what gets injected.
server.RegisterCapabilityProvider(sdk.MemoryProvider{
    Name:               "org-memory-ranker",
    Version:            "1.0.0",
    MaxHistoryFraction: 0.5, // token ceiling as a fraction of context; 0 = platform default
    Transform: func(ctx context.Context, currentMessage string, turns []sdk.Turn, tokenBudget int, meta sdk.ThreadMeta) ([]sdk.Turn, error) {
        // summarize / rank / trim; return the turns to inject.
        // ctx cancels when the engine abandons the call (hard ~15 s per-call
        // budget, or the run terminated): stop work and abort store writes.
        // meta carries engine-asserted identity (OrgID, nullable UserID,
        // RunID/WorkflowID/NodeID) — partition a persistent store on those,
        // never on the caller-supplied ThreadID alone. (sdk-go >= v0.0.21;
        // on v0.0.20 Transform has no ctx and meta has only ThreadID/TurnCount.)
    },
})
```

Key facts:

- **Data boundary (memory seat):** the engine sends the thread's **full conversation history** to your worker on every agent turn. Treat the worker as holding user conversation data.
- **Binding implies `custom`:** a workflow that binds your memory provider must leave `history_policy` unset — it resolves to `custom` automatically; an explicit non-custom policy alongside the binding fails the node at run time.
- **The slim YAML key is `capability_providers:`** — the underscore-prefixed `_capability_providers` you may see in verbose/internal JSON is engine-injected and not authorable.
- **Discoverability:** `dibbla fn providers` lists the providers currently registered by connected workers.
- Working examples: `cmd/worker/examples/tool_search_provider.go` and `cmd/worker/examples/memory_provider.go` are marker-style — their effect is unmistakable in a run trace, which is exactly what you want while developing. The `sdk-go-test-worker` repo shows the org-side project layout (functions + providers + jobs).

## 11. Gotchas

- **`Start()` blocks forever.** Register every function and job before calling it.
- **Authenticate with an `ak_` API token, not `WORKFLOW_SERVER_API_TOKEN`.** The latter is a platform-internal service token; user workers use a personal `ak_…` token and register scoped to its org. (§8)
- **A registered function is org-scoped — check you're viewing the token's org.** The #1 reason a function "doesn't appear" in `dibbla functions list` / the dashboard. (§8)
- **A deployed worker needs no `GRPC_SERVER_ADDRESS`.** The platform supplies the address of the installation it runs on; a value in `dibbla.yaml` `environment:` or in code pins it elsewhere, and `apps update -e` cannot undo the manifest. (§8)
- **A silent connect-hang is your local DNS, not the platform.** grpc-go's service-config `TXT` lookup stalls on split-DNS/VPN/Tailscale; use a current SDK (it disables the lookup) or a numeric IP to confirm. (§8.1)
- **`JobHost` is gone.** Use `server.RegisterJob(handler)` directly. `server.NewJobHost(...)` no longer exists.
- **Don't ship `codex-go-worker` as your real `SERVER_NAME`.** It's the default; two workers using it race for the same registry slot.
- **Function key = `(server_name, function_name, version)`.** Renaming any of those is a breaking change for every workflow that references the function — bump `version` and keep the old name registered for a transition window if you need to migrate.
- **`SimpleFunction` has no `WithCacheTTL`.** Caching is opt-in on `Function[In, Out]` only.
- **Result cache keys on input bytes.** Non-deterministic functions (time, randomness, external calls) need `WithCacheTTL(0)` or a cache-busting input field.
- **`internal/` packages can't be imported from outside the `sdk-go` module.** This restricts external users to `SimpleFunction`. For OAuth/RPC, contribute to `sdk-go/cmd/worker/examples/` rather than reaching for advanced functions in your own module.
- **`Logger.Error()` does not fail the job.** It's a log line. Return an error from `Execute` to fail.
- **Always call `CompleteProgress()` before the next `TaskStarted()`.** The progress bar is per-task and lingers otherwise.

## 12. Reference paths inside `sdk-go`

| Path | What it has |
|---|---|
| `sdk.go` | `Server` type, `New`, `RegisterFunction`, `RegisterJob`, `Init`, `Start`, job dispatch internals. |
| `config.go` | All `WithXxx` options, env var defaults. |
| `function.go` | `Function[In, Out]` and `SimpleFunction[In, Out]` builders. |
| `jobs/types.go` | `JobHandler`, `JobParameter`, `JobStatus` constants, `JobEventMeta`. |
| `jobs/context.go` | `JobContext`, `GetStringArg` / `GetIntArg` / `GetBoolArg` / `GetFloat64Arg`. |
| `jobs/logger.go` | `Logger` API: levels, task lifecycle, progress, `WithTask`, `WithWriter`. |
| `jobs/examples/simple_job.go` | Smallest runnable job. |
| `jobs/examples/data_processing_job.go` | Multi-phase job with progress, warnings, dry-run handling. |
| `cmd/worker/main.go` | Runnable worker registering several example functions. |
| `cmd/worker/examples/oauth_example.go` | Canonical OAuth function (Google token + connected-providers). |
| `cmd/worker/examples/tool_search_provider.go` | Marker-style tool_search capability provider (§10). |
| `cmd/worker/examples/memory_provider.go` | Marker-style memory capability provider (§10). |
| `cmd/worker/examples/google_sheets_example.go` | Calling a third-party API with the OAuth token. |
| `README.md` | Long-form overview; section 8+ (auth, OAuth, TLS) is current. |

## 13. End-to-end deploy

1. Write your worker (`main.go`) using the patterns above.
2. Author a `Dockerfile` that builds the binary and runs it. `SERVER_NAME` and `SERVER_API_TOKEN` arrive via env: `SERVER_NAME` as an env var, `SERVER_API_TOKEN` as a **secret** — an `ak_…` token is an account-wide credential. Set no `GRPC_SERVER_ADDRESS`: the platform supplies the address of the installation the app runs on (§8).
3. The person enters the token before the first deploy (it works for an alias that does not exist yet) on the page `dibbla secrets request SERVER_API_TOKEN -d my-worker --title "Dibbla API token for the worker"` links to; wait with `dibbla secrets request --status <id> --wait`. Then `dibbla deploy . --alias my-worker -m "feat: register summarize_doc fn" -e SERVER_NAME=my-worker` — same flow as any Dibbla app, see [platform.md](platform.md). Never pass the token with `-e`: the platform refuses it (`ENV_LOOKS_LIKE_SECRET`), and typed by an agent it would sit in its transcript.
4. After the worker comes up, verify it registered: `dibbla functions list` (should show your `(server, function)` pair) and check `dibbla logs my-worker` for the "Registered N functions" / "Registered N jobs" lines.
5. Reference the function from a workflow YAML by `(server, function)` — see [workflows.md](workflows.md) for the `function` node shape and the agent+tools wiring pattern.
