// Fixture for guardrails.md Check 11 — an app serving its own MCP endpoint.
import express from "express";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StreamableHTTPServerTransport } from "@modelcontextprotocol/sdk/server/streamableHttp.js";
import { z } from "zod";

function buildServer(): McpServer {
  const server = new McpServer({ name: "build-tools", version: "1.0.0" });
  server.tool(
    "job_status",
    "Look up a build job by id.",
    { id: z.string() },
    async ({ id }) => ({ content: [{ type: "text", text: `job ${id}: running` }] }),
  );
  return server;
}

const app = express();
app.use(express.json());

app.use((req, res, next) => {
  // Home-made login: a shared token checked by hand.
  if (req.headers.authorization !== `Bearer ${process.env.MCP_TOKEN}`) {
    res.status(401).json({ error: "unauthorized" });
    return;
  }
  next();
});

app.post("/mcp", async (req, res) => {
  const server = buildServer();
  const transport = new StreamableHTTPServerTransport({ sessionIdGenerator: undefined });
  res.on("close", () => {
    transport.close();
    server.close();
  });
  await server.connect(transport);
  await transport.handleRequest(req, res, req.body);
});

app.listen(Number(process.env.PORT ?? 8080));
