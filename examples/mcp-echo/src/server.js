#!/usr/bin/env node
/**
 * Minimal stdio MCP server — JSON-RPC 2.0 over stdin/stdout.
 *
 * Implements just enough of the MCP "tools" surface to be useful as an e2e
 * smoke test: `initialize`, `tools/list`, `tools/call` for a single `echo`
 * tool that returns its input verbatim.
 *
 * The point isn't to demonstrate every MCP feature — it's to prove the
 * full publish → install → invoke loop works.
 */

import { createInterface } from "node:readline";
import { stdin, stdout, stderr } from "node:process";

const SERVER_INFO = { name: "ai-tools-hub-echo", version: "1.0.0" };

const TOOLS = [
  {
    name: "echo",
    description: "Returns the provided message verbatim. Useful for verifying connectivity.",
    inputSchema: {
      type: "object",
      properties: { message: { type: "string" } },
      required: ["message"],
      additionalProperties: false,
    },
  },
];

function send(payload) {
  stdout.write(JSON.stringify(payload) + "\n");
}

function reply(id, result) {
  send({ jsonrpc: "2.0", id, result });
}

function fail(id, code, message, data) {
  send({ jsonrpc: "2.0", id, error: { code, message, data } });
}

function handle(msg) {
  const { id, method, params } = msg;
  switch (method) {
    case "initialize":
      return reply(id, {
        protocolVersion: "2024-11-05",
        capabilities: { tools: {} },
        serverInfo: SERVER_INFO,
      });
    case "tools/list":
      return reply(id, { tools: TOOLS });
    case "tools/call": {
      const name = params?.name;
      const args = params?.arguments ?? {};
      if (name !== "echo") return fail(id, -32601, `unknown tool: ${name}`);
      const text = String(args.message ?? "");
      return reply(id, {
        content: [{ type: "text", text }],
        isError: false,
      });
    }
    case "notifications/initialized":
    case "notifications/cancelled":
      return; // notifications don't get a reply
    default:
      return fail(id, -32601, `method not found: ${method}`);
  }
}

const rl = createInterface({ input: stdin, terminal: false });
rl.on("line", (line) => {
  if (!line.trim()) return;
  let msg;
  try {
    msg = JSON.parse(line);
  } catch (e) {
    stderr.write(`[mcp-echo] parse error: ${e}\n`);
    return;
  }
  try {
    handle(msg);
  } catch (e) {
    stderr.write(`[mcp-echo] handler error: ${e}\n`);
    if (msg.id != null) fail(msg.id, -32000, String(e));
  }
});

stderr.write(`[mcp-echo] ready — name=${SERVER_INFO.name} version=${SERVER_INFO.version}\n`);
