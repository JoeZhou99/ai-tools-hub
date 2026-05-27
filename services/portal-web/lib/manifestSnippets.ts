// Snippet generator for "this MCP looks like X in your IDE's config".
//
// Reads a manifest in the registry's server.json-style schema:
//   { runtime: { command, args[], env? }, packageArguments?[], environmentVariables?[] }
// and produces three IDE-specific config fragments users can copy-paste.
//
// Why three flavors? Each IDE has converged on its own placeholder dialect:
//   - Claude Code  → ${VAR} / ${VAR:-default} (shell-style, expanded by Claude at launch)
//   - Cursor       → ${env:VAR}              (only inside env values)
//   - VS Code      → ${input:id} + a top-level inputs[] array
// kai install handles substitution itself, but the Portal detail page also
// needs to render copy-pasteable snippets for users who configure by hand.

export interface ManifestRuntime {
  command: string;
  args?: unknown[];
  env?: Record<string, unknown>;
}

export interface DeclaredVar {
  name: string;
  description?: string;
  isRequired?: boolean;
  isSecret?: boolean;
  default?: string;
}

interface NormalizedManifest {
  name: string;
  command: string;
  args: string[];
  env: Record<string, string>;
  packageArguments: DeclaredVar[];
  environmentVariables: DeclaredVar[];
}

export function normalizeManifest(
  raw: Record<string, unknown>,
  fallbackName: string,
): NormalizedManifest | null {
  const rt = (raw.runtime ?? raw) as Record<string, unknown> | undefined;
  if (!rt || typeof rt !== "object") return null;
  const command = typeof rt.command === "string" ? rt.command : "";
  if (!command) return null;
  const args = Array.isArray(rt.args)
    ? rt.args.filter((x): x is string => typeof x === "string")
    : [];
  const env: Record<string, string> = {};
  if (rt.env && typeof rt.env === "object") {
    for (const [k, v] of Object.entries(rt.env)) {
      if (typeof v === "string") env[k] = v;
    }
  }
  const pickDeclared = (key: string): DeclaredVar[] => {
    // Accept both top-level and nested-under-runtime locations, matching
    // the Go-side extractor's lenience.
    const src = Array.isArray(raw[key])
      ? (raw[key] as unknown[])
      : Array.isArray((raw.runtime as Record<string, unknown>)?.[key])
        ? ((raw.runtime as Record<string, unknown>)[key] as unknown[])
        : [];
    return src
      .filter((e): e is Record<string, unknown> => typeof e === "object" && e !== null)
      .map((e) => ({
        name: typeof e.name === "string" ? e.name : "",
        description: typeof e.description === "string" ? e.description : undefined,
        isRequired: typeof e.isRequired === "boolean" ? e.isRequired : undefined,
        isSecret: typeof e.isSecret === "boolean" ? e.isSecret : undefined,
        default: typeof e.default === "string" ? e.default : undefined,
      }))
      .filter((v) => v.name);
  };
  return {
    name: typeof raw.name === "string" ? raw.name : fallbackName,
    command,
    args,
    env,
    packageArguments: pickDeclared("packageArguments"),
    environmentVariables: pickDeclared("environmentVariables"),
  };
}

export type IDEFlavor = "claude" | "cursor" | "vscode";

// Claude Code: drop the runtime almost verbatim into ~/.claude.json's
// mcpServers map. ${VAR} placeholders pass through unchanged — Claude expands
// them shell-style at server launch time. Server name = the manifest's own
// name; users rename freely after pasting.
export function snippetForClaude(m: NormalizedManifest): string {
  const entry: Record<string, unknown> = { command: m.command };
  if (m.args.length > 0) entry.args = m.args;
  if (Object.keys(m.env).length > 0) entry.env = m.env;
  return JSON.stringify({ mcpServers: { [m.name]: entry } }, null, 2);
}

// Cursor: same shape, but env interpolation uses ${env:VAR} not ${VAR}.
// Positional args don't get rewritten — Cursor doesn't expand placeholders
// in `args`, so a user configuring by hand has to substitute the literal
// path themselves; the comment makes that explicit.
export function snippetForCursor(m: NormalizedManifest): string {
  const entry: Record<string, unknown> = { command: m.command };
  if (m.args.length > 0) entry.args = m.args; // left as-is, see comment in result
  if (Object.keys(m.env).length > 0) {
    const rewritten: Record<string, string> = {};
    for (const [k, v] of Object.entries(m.env)) {
      rewritten[k] = v.replace(/\$\{([A-Za-z_][A-Za-z0-9_]*)\}/g, "${env:$1}");
    }
    entry.env = rewritten;
  }
  return JSON.stringify({ mcpServers: { [m.name]: entry } }, null, 2);
}

// VS Code: introduces a top-level inputs[] array and rewrites every ${VAR}
// in args/env to ${input:slug}. Each declared variable becomes one input
// entry; secrets (env vars marked isSecret) get type:"promptString" with
// password:true so VS Code stores them in the OS keychain.
export function snippetForVSCode(m: NormalizedManifest): string {
  const inputs: Array<Record<string, unknown>> = [];
  const seenIds = new Set<string>();
  const declaredByName = new Map<string, DeclaredVar & { isEnv: boolean }>();
  for (const a of m.packageArguments) declaredByName.set(a.name, { ...a, isEnv: false });
  for (const e of m.environmentVariables) declaredByName.set(e.name, { ...e, isEnv: true });
  const slugify = (s: string) =>
    s
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-|-$/g, "");
  const rewriteOne = (s: string): string =>
    s.replace(/\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-[^}]*)?\}/g, (_match, name) => {
      const id = slugify(name);
      if (!seenIds.has(id)) {
        seenIds.add(id);
        const decl = declaredByName.get(name);
        const input: Record<string, unknown> = {
          id,
          type: "promptString",
          description: decl?.description ?? `Value for ${name}`,
        };
        if (decl?.isSecret) input.password = true;
        if (decl?.default !== undefined) input.default = decl.default;
        inputs.push(input);
      }
      return `\${input:${id}}`;
    });
  const newArgs = m.args.map(rewriteOne);
  const newEnv: Record<string, string> = {};
  for (const [k, v] of Object.entries(m.env)) newEnv[k] = rewriteOne(v);

  const server: Record<string, unknown> = { command: m.command };
  if (newArgs.length > 0) server.args = newArgs;
  if (Object.keys(newEnv).length > 0) server.env = newEnv;
  const doc: Record<string, unknown> = { servers: { [m.name]: server } };
  if (inputs.length > 0) doc.inputs = inputs;
  // VS Code's mcp.json reads inputs[] *before* servers, so emit it first.
  if (inputs.length > 0) {
    return JSON.stringify({ inputs, servers: doc.servers }, null, 2);
  }
  return JSON.stringify(doc, null, 2);
}

export interface FlavorBlock {
  flavor: IDEFlavor;
  filename: string;
  body: string;
}

export function buildAllFlavors(
  raw: Record<string, unknown>,
  fallbackName: string,
): FlavorBlock[] | null {
  const m = normalizeManifest(raw, fallbackName);
  if (!m) return null;
  return [
    { flavor: "claude", filename: "~/.claude.json", body: snippetForClaude(m) },
    { flavor: "cursor", filename: "~/.cursor/mcp.json", body: snippetForCursor(m) },
    { flavor: "vscode", filename: ".vscode/mcp.json", body: snippetForVSCode(m) },
  ];
}
