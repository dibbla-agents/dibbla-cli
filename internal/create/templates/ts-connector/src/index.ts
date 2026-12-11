// A Dibbla Connector: every function registered here is one tool at
// https://mcp.<domain>/platform/servers/{{.Name}} once deployed (see dibbla.yaml).
//
// Sign-in, who may call the tools, and the history of calls come from the
// platform. The code only describes the tools and does the work.
import * as sdk from '@dibbla/sdk-ts';
// Use the z that @dibbla/sdk-ts re-exports: the SDK reads Zod 3 schemas, and
// `npm install zod` would give you Zod 4.
import { z } from '@dibbla/sdk-ts';

// The description and the schemas are what an MCP client shows as the tool's
// description and arguments. Write them for the person (or agent) calling it.
const greeting = sdk.newSimpleFunction({
  name: 'greeting',
  version: '1.0.0',
  description: 'Greet a person by name, and say who is asking.',
  input: z.object({
    name: z.string().describe('Who to greet'),
  }),
  output: z.object({
    message: z.string().describe('The greeting'),
    called_by: z
      .object({
        user_id: z.string(),
        email: z.string(),
        name: z.string(),
      })
      .optional()
      .describe('The signed-in person who called the tool'),
  }),
  handler: (input, { caller }) => {
    const message = `Hello, ${input.name}!`;
    // Who is calling comes from their Dibbla sign-in, never from the
    // arguments. It is null when no person is behind the call (a workflow run).
    if (!caller?.isUser()) return { message };
    return {
      message,
      called_by: { user_id: caller.userId, email: caller.email, name: caller.name },
    };
  },
});

const server = sdk.create({
  // Must match `mcp:` in dibbla.yaml.
  serverName: process.env.SERVER_NAME || '{{.Name}}',
  // Deployed on Dibbla, leave SERVER_API_TOKEN unset: the worker signs in with
  // the deployment's workload identity. Locally, put a token in .env (the SDK
  // reads it).
  serverApiToken: process.env.SERVER_API_TOKEN,
});

server.registerFunction(greeting);

// Stop cleanly when the platform replaces the container on a new deploy.
const stop = () => void server.stop();
process.on('SIGTERM', stop);
process.on('SIGINT', stop);

await server.start();
