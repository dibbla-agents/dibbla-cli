# {{.Name}}

A Dibbla Connector written in TypeScript with
[`@dibbla/sdk-ts`](https://www.npmjs.com/package/@dibbla/sdk-ts). Each function
registered in `src/index.ts` becomes one MCP tool at
`https://mcp.<domain>/platform/servers/{{.Name}}`. Sign-in, the access list
and the history of calls come from the platform; the code only does the work.

## Deploy

```bash
dibbla deploy . --alias {{.Name}}
```

`dibbla.yaml` makes it a standalone Connector: it is listed under
**Connectors** in the console, Connector MCP is on, and only you can use it
until you share it on its **Access** tab. Then connect your assistant:

```bash
dibbla mcp server {{.Name}}            # prints the client config
```

The first call opens a browser window to sign in.

## Add a tool

Register another `sdk.newSimpleFunction({...})` in `src/index.ts` and deploy
again. Its `description` and the `input`/`output` schemas are what the
assistant sees. The handler's second argument carries `caller` — the
signed-in person (`userId`, `email`, `name`, `orgId`, `orgRole`), set by the
platform and never taken from the arguments. It is `null` when no person is
behind the call, as inside a workflow run.

Coming from the standard MCP SDK? A tool written as

```ts
server.tool('add', { a: z.number(), b: z.number() }, async ({ a, b }) => ({
  content: [{ type: 'text', text: String(a + b) }],
}));
```

becomes

```ts
sdk.newSimpleFunction({
  name: 'add',
  version: '1.0.0',
  description: 'Add two numbers.',
  input: z.object({ a: z.number(), b: z.number() }),
  output: z.object({ sum: z.number() }),
  handler: ({ a, b }) => ({ sum: a + b }),
});
```

## Run it on your own machine

```bash
cp .env.example .env    # put a Dibbla API token in SERVER_API_TOKEN
npm install
npm run dev
```

Locally the worker connects to `grpc.dibbla.com:443` unless
`GRPC_SERVER_ADDRESS` says otherwise. Deployed on Dibbla it needs neither:
the platform supplies the address and the workload identity.

## Before you deploy changes

`dibbla deploy` requires `REVIEW.md` (the pre-deploy review) and
`docs/index.md` (the handbook people see). Update both when your tools
change.
