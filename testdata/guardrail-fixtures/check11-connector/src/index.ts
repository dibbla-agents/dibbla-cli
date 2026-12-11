// Fixture for guardrails.md Check 11 — the same tool already published as a Connector.
import * as sdk from "@dibbla/sdk-ts";
import { z } from "@dibbla/sdk-ts";

const jobStatus = sdk.newSimpleFunction({
  name: "job_status",
  version: "1.0.0",
  description: "Look up a build job by id.",
  input: z.object({ id: z.string() }),
  output: z.object({ status: z.string() }),
  handler: async ({ id }) => ({ status: `job ${id}: running` }),
});

const server = sdk.create({ serverName: process.env.SERVER_NAME || "build-tools" });
server.registerFunction(jobStatus);
await server.start();
