# Dibbla TypeScript SDK (`@dibbla/sdk-ts`)

`@dibbla/sdk-ts` is the TypeScript (Node.js ≥ 20) counterpart of [sdk-go.md](sdk-go.md). A worker built with it registers **functions** (callable from workflows, agents and MCP clients) and **jobs** (run by pipelines) with the Dibbla workflow engine over gRPC. The two SDKs speak the same protocol and are held to the same behaviour by a cross-SDK conformance suite, so everything the platform does with a Go worker — publishing it as a Connector, caller identity, workload identity, the call history — works the same for a TypeScript one.

**Not the default.** New Connectors and workers are written in Go ([sdk-go.md](sdk-go.md)). Use this SDK only when the person's existing code is Node/TypeScript and should stay that way — typically an MCP server already written with the standard MCP SDK (`@modelcontextprotocol/sdk`) that should get Dibbla's login, access and call logging (§6) — or when they ask for TypeScript.

## 1. Start: `dibbla create ts-connector <name>`

```bash
dibbla create ts-connector my-tools      # writes ./my-tools (runs npm install if npm is present)
cd my-tools
dibbla deploy . --alias my-tools         # deploys as generated
dibbla mcp server my-tools               # client config for https://mcp.dibbla.com/platform/servers/my-tools
```

The project is a **standalone Connector**: one service with `mcp: my-tools` and no `public: true` (see [manifest.md](manifest.md) § 13.5). Files:

| File | What it is |
|---|---|
| `src/index.ts` | `sdk.create(...)`, one example tool (`greeting`, returns the caller), `server.start()` |
| `dibbla.yaml` | `services.connector`: `build: .`, `mcp: <name>`, `SERVER_NAME: <name>` — nothing else |
| `Dockerfile` | `node:22-alpine`, `npm ci` (or `npm install` without a lockfile), `tsc`, runs `node dist/index.js` as `node` |
| `REVIEW.md`, `docs/index.md` | The deploy gate's two artifacts, true for the generated code. **Update both when you add tools** that store data, call other services or handle personal data |
| `.env.example` | `SERVER_API_TOKEN` for running it on your own machine only |

`<name>` must be 1–64 lower-case letters, digits, `.`, `_`, `-` (it is the directory, the npm package and the tool server name).

## 2. Install (an existing project)

```bash
npm install @dibbla/sdk-ts
```

**Use the `z` the SDK re-exports** — `import { z } from '@dibbla/sdk-ts'`. From 0.5.0 it is Zod 4, and Zod 3 schemas are refused when the function is created. Give list inputs a `.max()`: an oversized list is then refused before its elements are checked. The package ships ESM and CommonJS with types.

## 3. Server bootstrap

```ts
import * as sdk from '@dibbla/sdk-ts';
import { z } from '@dibbla/sdk-ts';

const server = sdk.create({
  serverName: process.env.SERVER_NAME || 'my-tools',   // must equal `mcp:` in dibbla.yaml
  serverApiToken: process.env.SERVER_API_TOKEN,        // unset when deployed: workload identity
});
server.registerFunction(myFn);           // or server.registerFunctions([...])
await server.start();                    // announces what is registered; resolves on server.stop()
```

Register everything **before** `start()`. The SDK loads `./.env` itself.

| Option | Env | Default |
|---|---|---|
| `serverName` | `SERVER_NAME` | — (always set it) |
| `serverApiToken` | `SERVER_API_TOKEN` | empty → workload identity token (`DIBBLA_IDENTITY_TOKEN_FILE`, set by the platform) |
| `grpcServerAddress` | `GRPC_SERVER_ADDRESS` | platform's `DIBBLA_GRPC_SERVER_ADDRESS`, else `grpc.dibbla.com:443` |
| `useTLS` | `GRPC_USE_TLS` | auto (off for localhost) |
| `orgId` | `SERVER_ORG_ID` | the token's default organization |

**Deployed: set no token and no address** — same rule as sdk-go §8. **Locally or in CI: the default address is production**; set `GRPC_SERVER_ADDRESS` for any other installation.

## 4. Functions

```ts
const lookup = sdk.newSimpleFunction({
  name: 'lookup_customer',
  version: '1.0.0',
  description: 'Find a customer by email.',              // the tool description an MCP client shows
  input: z.object({ email: z.string().describe('Customer email') }),
  output: z.object({ id: z.string(), name: z.string() }),
  handler: async (input, { caller, signal }) => { /* ... */ return { id, name }; },
});
```

- `input` is validated before the handler runs; the result is checked against `output` before it leaves the worker (a mismatch is the function's error).
- A thrown error / rejected promise is reported as `Function execution failed: handler error: <message>`.
- `annotations: { readOnly, destructive, idempotent, orgOnly }` (≥ 0.2.0) declares what a call does, as sdk-go's `WithReadOnly`/`WithDestructive`/`WithIdempotent`/`WithOrgOnly` (sdk-go.md §5.1a): through Connector MCP a `readOnly: true` function is marked as reading, so a client that uses the marking can run it without asking (whether it asks at all is the client's setting). Undeclared = cautious (destructive, reaches outside the organization). Set it on every function: reads `{ readOnly: true, orgOnly: true }` when they touch only the organization's own data, deletes `{ destructive: true }`.
- `sdk.newFunction({...})` is the advanced form: `handler(input, event, globalState)` with OAuth, cache, store. Unlike Go there is no import restriction.

## 5. Who is calling (`caller`)

`caller` (the handler's second argument) is the person the platform signed in, carried outside the arguments — a caller cannot assert an identity:

```ts
handler: (input, { caller }) => {
  if (!caller?.isUser()) throw new Error('sign in to use this tool');
  // caller.userId (stable — use as DB key), caller.email, caller.name, caller.orgId, caller.orgRole
}
```

`null` means no person is behind the call (e.g. inside a workflow run) — never fall back to a default user. In the advanced form: `sdk.callerFromEvent(event)`.

## 6. Porting a tool from the standard MCP SDK

```ts
// Before (@modelcontextprotocol/sdk)
server.tool('add', 'Add two numbers.', { a: z.number(), b: z.number() },
  async ({ a, b }) => ({ content: [{ type: 'text', text: String(a + b) }] }));

// After (@dibbla/sdk-ts)
sdk.newSimpleFunction({
  name: 'add', version: '1.0.0', description: 'Add two numbers.',
  input: z.object({ a: z.number(), b: z.number() }),
  output: z.object({ sum: z.number() }),
  handler: ({ a, b }) => ({ sum: a + b }),
});
```

Wrap the raw shape in `z.object`, return data described by an `output` schema instead of MCP `content`, throw to fail. **Delete** the HTTP server, its `/mcp` route, login/token checks, per-user allow-lists and call logging — the platform does all four. Identity comes from `caller`, not from a header or an argument.

## 7. Jobs

`sdk.newJob({ id, name, parameters, execute })` + `server.registerJob(job)`; `execute(ctx)` logs through `ctx` (tasks, progress, info/warn/error) exactly like the Go `JobContext` — see [pipelines.md](pipelines.md) for the pipeline side.

## 8. Gotchas

- **SDK below 0.5.0** uses Zod 3, where one large invalid list can run the worker out of memory. A `^0.1.1` range never reaches the fix: run `npm install @dibbla/sdk-ts@^0.5.0`. Most schemas work unchanged; the usual edit is `z.record(value)` → `z.record(z.string(), value)`.
- **`serverName` ≠ `mcp:`** → the deploy publishes a name no worker registers; `dibbla mcp server <name> --check` shows 0 tools.
- **A `GRPC_SERVER_ADDRESS` line in `dibbla.yaml`** pins the worker away from its own installation (sdk-go §8 applies verbatim).
- **`@dibbla-agents/sdk-ts`** is the old package name; its only version cannot connect. Use `@dibbla/sdk-ts` ≥ 0.1.1.
- Verify registration: `dibbla logs <alias>` shows `Registered N functions` and `Server '<name>' registered with workflow server`; `dibbla fn list` lists `(server, function)`.

## 9. Reference

The repository README ([`dibbla-agents/sdk-ts`](https://github.com/dibbla-agents/sdk-ts)) covers OAuth tokens on behalf of the workflow user, caching, the key-value store, capability providers and every option.
