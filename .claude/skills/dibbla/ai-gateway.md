# AI Gateway

The Dibbla AI gateway lets a deployed app (or a developer's laptop) talk to OpenAI- and Anthropic-compatible LLM APIs **without a provider key**. A deployed app calls with its own identity, a laptop with the user's Dibbla API token. Every call is captured, attributed to the app or the user, and visible in the gateway's console for the org.

Why apps should use it:

- **No key.** A deployed app already has an identity of its own; there is no secret to create or set. The provider key (OpenAI / Anthropic) lives only on the platform — never in the app's secrets, never in the customer's image.
- **Audit trail.** Every prompt, response, token count, latency, and tool call is recorded against the user's org and is browsable at `https://ai.dibbla.com/console`.
- **Per-app attribution.** When the app declares which Dibbla app it is via the `X-Dibbla-App` header, the call is tagged with the app alias in the ledger.

## Endpoints

| Path on `ai.dibbla.com` | Compatible with | Notes |
|---|---|---|
| `/openai/v1/...` | OpenAI SDKs (Node `openai`, Python `openai`, Go `openai-go`, …) | Set the SDK's `base_url` to `https://ai.dibbla.com/openai/v1`. |
| `/anthropic` | Anthropic SDKs | The Anthropic SDK appends `/v1/messages` itself, so the base URL ends at `/anthropic`. |
| `/health` | — | unauthenticated liveness check. |
| `/console/` | Browser | dashboard (cookie auth via the same Dibbla session as `app.dibbla.com`). |

## Authentication

**A deployed app uses its own identity. This is the default; write every app this way.** The platform puts a token in the file that `DIBBLA_IDENTITY_TOKEN_FILE` names, in every deployed app. It says which app and organization is calling. Give it to the SDK as the key.

- **Read the file for every call** (or make the client per request). The token is replaced about once an hour, so one read at start-up stops working.
- Never log or store it, or send it anywhere but to Dibbla. Never send it to the browser: call the gateway from the server.
- The file exists only in a deployed app. When you run the app on a laptop, fall back to `DIBBLA_API_TOKEN` from the environment.

| SDK | Header set automatically | What to put as the key |
|---|---|---|
| OpenAI Node/Python/Go | `Authorization: Bearer <key>` | the app's identity token |
| Anthropic Node/Python/Go | `x-api-key: <key>` | the app's identity token |

**Do not give a deployed app a `DIBBLA_API_TOKEN` secret for AI calls, and do not forward the visitor's session for them.** Both work, but an API token is a secret that can be used from anywhere, and a session says who is visiting, not which app is calling. A laptop, a script or a server elsewhere uses the user's Dibbla API token, from `https://app.dibbla.com/api-keys`.

## AI outside Dibbla (new organizations)

Until an organization has deployed an app of its own, topped up or bought a plan, only a small part of its Welcome credits, €0.50, works outside Dibbla. After that the call is refused with `402` and `EXTERNAL_AI_LIMIT_REACHED`; the message says why and what to do, and retrying does not help. As outside count:

- calls with an API token, the CLI or a browser session, and workflows started with an API token or the CLI;
- a deployed app that calls with an API token or its visitor's session. Fix: use the app's own identity, as above;
- a deployed app that calls with its own identity but was deployed with `--skip-review`, is a template without changes, or is an exact copy of somebody else's code. Fix: deploy it again with the review, or with something of its own in it.

The limit is lifted for good when an app of the organization's own has run for 24 hours. The same three kinds of deploy do not lift it. So do not pass `--skip-review` for a new organization's first app.

## The `X-Dibbla-App` header (per-app attribution)

When a Dibbla-deployed app calls the gateway, it can identify itself with one extra header:

```
X-Dibbla-App: <DIBBLA_ALIAS value>
X-Dibbla-App-Service: <DIBBLA_SERVICE_NAME value>   # optional
```

The gateway cross-checks the alias against the user's organization in deploy-api. If (alias, org) matches a real deployment, the call is recorded with `source=app` and `app_alias=<alias>` in the ledger. If it doesn't (wrong org, typo, never deployed), the request **still succeeds** — it's just recorded as `source=external` with no app attribution. The gateway never fails an LLM call because of an attribution miss.

A laptop / Claude Code / Cursor user makes calls with no `X-Dibbla-App` and shows up as `source=external` in the ledger — that's the right thing.

## Environment variables auto-injected by the platform

Every Dibbla-deployed pod gets these env vars without the user setting anything:

| Variable | Value | Purpose |
|---|---|---|
| `DIBBLA_ALIAS` | the app's alias (e.g. `shop`) | use as the value of `X-Dibbla-App`. |
| `DIBBLA_AI_GATEWAY_URL` | `https://ai.dibbla.com` (env-driven) | base URL the SDK should point at. |
| `DIBBLA_IDENTITY_TOKEN_FILE` | path to a file | the app's own identity token: the key for AI calls. Read it on every call. |
| `DIBBLA_SERVICE_NAME` | this pod's service name (e.g. `web`) | optional value of `X-Dibbla-App-Service`. |

`DIBBLA_AI_GATEWAY_URL` is empty in environments where deploy-api isn't configured to inject it; treat empty as "no gateway, fall back to direct provider calls".

## Code patterns

Each makes the client when it is needed, so that the identity is fresh.

### Node — OpenAI SDK

```js
import { readFile } from 'node:fs/promises'
import OpenAI from 'openai'

// The app's own identity; on a laptop, your API token.
async function dibblaToken() {
  const file = process.env.DIBBLA_IDENTITY_TOKEN_FILE
  return file ? (await readFile(file, 'utf8')).trim() : process.env.DIBBLA_API_TOKEN
}

const client = new OpenAI({
  apiKey: await dibblaToken(),
  baseURL: `${process.env.DIBBLA_AI_GATEWAY_URL}/openai/v1`,
  defaultHeaders: { 'X-Dibbla-App': process.env.DIBBLA_ALIAS },
})

const reply = await client.chat.completions.create({
  model: 'gpt-4o-mini',
  messages: [{ role: 'user', content: 'hello' }],
})
```

### Python — OpenAI SDK

```python
import os
from openai import OpenAI

def dibbla_token():
    """The app's own identity; on a laptop, your API token."""
    path = os.environ.get("DIBBLA_IDENTITY_TOKEN_FILE")
    if path:
        with open(path) as f:
            return f.read().strip()
    return os.environ["DIBBLA_API_TOKEN"]

client = OpenAI(
    api_key=dibbla_token(),
    base_url=f"{os.environ['DIBBLA_AI_GATEWAY_URL']}/openai/v1",
    default_headers={"X-Dibbla-App": os.environ["DIBBLA_ALIAS"]},
)

reply = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "hello"}],
)
```

### Node — Anthropic SDK

```js
import Anthropic from '@anthropic-ai/sdk'

const client = new Anthropic({
  apiKey: await dibblaToken(),                  // as above; sent as x-api-key
  baseURL: `${process.env.DIBBLA_AI_GATEWAY_URL}/anthropic`,
  defaultHeaders: { 'X-Dibbla-App': process.env.DIBBLA_ALIAS },
})

const msg = await client.messages.create({
  model: 'claude-sonnet-4-6',
  max_tokens: 1024,
  messages: [{ role: 'user', content: 'hello' }],
})
```

### Go — `openai-go`

```go
import (
    "os"
    "strings"

    openai "github.com/openai/openai-go"
    "github.com/openai/openai-go/option"
)

// The app's own identity; on a laptop, your API token.
func dibblaToken() (string, error) {
    path := os.Getenv("DIBBLA_IDENTITY_TOKEN_FILE")
    if path == "" {
        return os.Getenv("DIBBLA_API_TOKEN"), nil
    }
    b, err := os.ReadFile(path)
    return strings.TrimSpace(string(b)), err
}

token, err := dibblaToken()
// handle err
client := openai.NewClient(
    option.WithAPIKey(token),
    option.WithBaseURL(os.Getenv("DIBBLA_AI_GATEWAY_URL")+"/openai/v1"),
    option.WithHeader("X-Dibbla-App", os.Getenv("DIBBLA_ALIAS")),
)
```

### curl

From a laptop, with your API token:

```bash
curl https://ai.dibbla.com/openai/v1/chat/completions \
  -H "Authorization: Bearer $DIBBLA_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello"}]}'
```

## Console

Org members can browse all captured traffic at `https://ai.dibbla.com/console` — ledger view (filtered by user, app, or all org), trace drawer with full request/response and tool calls, live-updating as new calls land. The console uses the same Dibbla session cookie that signs into `app.dibbla.com`, so no extra login.

## Rules of thumb

- **Don't smuggle provider keys past the gateway.** If the app is configured with both the gateway and an `OPENAI_API_KEY` / `ANTHROPIC_API_KEY`, point the SDK at the gateway anyway. The gateway is the audit boundary.
- **Always read the gateway URL from `DIBBLA_AI_GATEWAY_URL`.** Don't hard-code `https://ai.dibbla.com`; that string changes between dev/staging/prod.
- **The `X-Dibbla-App` header is best-effort, not authentication.** Setting it without a valid token, or with an alias from a different org, will not unlock anything — it just gets ignored. Don't use it as a security boundary.
- **Streaming works the same way as direct calls.** SSE is forwarded byte-for-byte with no buffering; the gateway also tees a copy into the parser so the captured record carries full content blocks. Use `stream: true` (OpenAI) or `stream: true` (Anthropic) exactly as you would direct.
