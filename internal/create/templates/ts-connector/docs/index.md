---
subtitle: Tools you can call from your AI assistant after signing in with Dibbla.
---

# {{.Name}}

{{.Name}} is a Connector: a set of tools you use from an AI assistant such as
Claude, Cursor or Codex.

## Connect

Open {{.Name}} under **Connectors** in the console and copy its MCP address
(it ends in `/platform/servers/{{.Name}}`). Add it to your assistant as a
remote MCP server. The first time, your assistant opens a browser window where you sign in with
your Dibbla account. You can use the tools if you are on the Connector's
access list; ask the person who deployed it to add you.

## Tools

| Tool | What it does |
|---|---|
| `greeting` | Greets a person by name and says who asked. |

Every call is recorded under the Connector's history in the console.
