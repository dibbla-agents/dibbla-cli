// Fixture for guardrails.md Check 11 — an app that only *calls* an MCP server.
// Same package as a server, but the client half: Check 11 must be N/A.
import express from "express";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";

const app = express();

app.get("/api/release-notes", async (_req, res) => {
  const client = new Client({ name: "release-notes-bot", version: "1.0.0" });
  await client.connect(new StreamableHTTPClientTransport(new URL(process.env.TRACKER_MCP_URL!)));
  try {
    const result = await client.callTool({ name: "list_closed_issues", arguments: { days: 7 } });
    res.json(result);
  } finally {
    await client.close();
  }
});

app.listen(Number(process.env.PORT ?? 8080));
