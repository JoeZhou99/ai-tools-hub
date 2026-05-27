-- Seed data for local docker-compose development.
-- Idempotent: every INSERT uses ON CONFLICT DO NOTHING.

INSERT INTO teams (id, slug, display_name) VALUES
  ('t_platform',  'platform',  'AI Platform'),
  ('t_payments',  'team-pay',  'Payments'),
  ('t_frontend',  'team-fe',   'Frontend')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, email, display_name, is_admin) VALUES
  ('u_alice', 'alice@org.internal', 'Alice (Platform)', true),
  ('u_bob',   'bob@org.internal',   'Bob (Payments)',   false),
  ('u_carol', 'carol@org.internal', 'Carol (Frontend)', false)
ON CONFLICT (id) DO NOTHING;

INSERT INTO team_memberships (user_id, team_id, role) VALUES
  ('u_alice', 't_platform', 'owner'),
  ('u_bob',   't_payments', 'maintainer'),
  ('u_carol', 't_frontend', 'maintainer')
ON CONFLICT DO NOTHING;

-- ============================================================================
-- MCP & Skill seed catalog
-- ----------------------------------------------------------------------------
-- A curated first-batch catalog so the platform is immediately useful after a
-- fresh deploy. Curation principles:
--
--   * Tier 1 — Anthropic reference servers from modelcontextprotocol/servers.
--   * Tier 2 — vendor-official servers (GitHub, Sentry, Microsoft, Notion).
--   * Skills — anthropics/skills official document handlers and skill-creator.
--
-- All entries are owned by the AI Platform team (t_platform / namespace
-- "platform") and exposed to the whole company (visibility=internal). Real
-- ownership transfer to feature teams happens when those teams take over
-- maintenance.
--
-- Manifest schema follows the modelcontextprotocol/registry server.json
-- convention:
--   * runtime.{command,args,env} — what to launch
--   * packageArguments[]         — positional args the user must supply
--   * environmentVariables[]     — env vars (with isSecret/isRequired)
--   * usage.{when_to_use,        — purely human-facing docs, no semantics
--            example_prompts}
--   * security.{secrets,         — operational guardrails for the catalog UI
--                network_egress,
--                side_effects}
--
-- Args/env values use ${VAR} or ${VAR:-default} placeholders. kai install
-- expands them via --var KEY=VALUE; missing required placeholders fail-fast.
--
-- artifact_uri schemes the kai client understands:
--   npm:<package>@<semver>      pulled with `npx -y`
--   pip:<package>==<version>    pulled with `uvx`
--   oci:<image>:<tag>           pulled with `docker run`
--
-- artifact_sha is the sha256 over the canonicalized manifest JSON for MCPs
-- (no separate artifact archive) and over the .tar.gz for Skills. Seed rows
-- ship with a sentinel value "pending-publish-pipeline-mirror" — kai install
-- WILL refuse these by default. Run the publish-pipeline mirror pass (or
-- kai install --no-verify, NOT recommended) to make these installable.
-- ============================================================================

-- ---------------------------------------------------------------------------
-- MCPs — Tier 1: Anthropic reference servers
-- ---------------------------------------------------------------------------

INSERT INTO packages (id, kind, namespace, name, display_name, description, visibility, owner_team, tags) VALUES
  ('p_seed_mcp_filesystem', 'mcp', 'platform', 'filesystem', 'Filesystem (sandboxed)',
   'Read/write files inside a directory whitelist. The standard tool for letting an agent inspect or modify a local repo without giving it shell access.',
   'internal', 't_platform', ARRAY['file','sandbox','anthropic-official','tier1']),

  ('p_seed_mcp_git', 'mcp', 'platform', 'git', 'Git',
   'Local Git repository operations: status, log, diff, branch, commit. No network side effects — operates only on a checked-out worktree.',
   'internal', 't_platform', ARRAY['git','vcs','anthropic-official','tier1']),

  ('p_seed_mcp_fetch', 'mcp', 'platform', 'fetch', 'HTTP Fetch',
   'Retrieves a URL and returns it as Markdown for the agent to read. Outbound HTTP — restrict to an allowlist via the gateway before approving for general use.',
   'internal', 't_platform', ARRAY['http','web','anthropic-official','tier1']),

  ('p_seed_mcp_memory', 'mcp', 'platform', 'memory', 'Knowledge-Graph Memory',
   'Persistent knowledge graph the agent can write entities/relations into across turns. Pure local storage; no external calls.',
   'internal', 't_platform', ARRAY['memory','knowledge-graph','anthropic-official','tier1']),

  ('p_seed_mcp_sequential_thinking', 'mcp', 'platform', 'sequential-thinking', 'Sequential Thinking',
   'Structured chain-of-thought scratchpad tool. Useful for forcing a model to externalize multi-step reasoning before answering.',
   'internal', 't_platform', ARRAY['reasoning','planning','anthropic-official','tier1'])
ON CONFLICT (kind, namespace, name) DO NOTHING;

INSERT INTO versions (id, package_id, semver, manifest, artifact_uri, artifact_sha, status, published_by, published_at) VALUES
  ('v_seed_mcp_filesystem',          'p_seed_mcp_filesystem',          '2025.3.27',
   $json${
     "name": "filesystem",
     "version": "2025.3.27",
     "description": "Sandboxed filesystem access. The server only opens paths inside the directories you pass on the command line; everything else returns an error.",
     "homepage": "https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@modelcontextprotocol/server-filesystem", "${WORKSPACE}"]
     },
     "packageArguments": [
       {"name": "WORKSPACE", "description": "Absolute path the server is allowed to read/write. Repeat the arg to whitelist multiple roots.", "isRequired": true}
     ],
     "usage": {
       "when_to_use": "When you want the agent to read/edit files in a specific repo or folder, but do not want to grant shell access.",
       "example_prompts": [
         "Show me every TODO comment in src/",
         "Open package.json and list the runtime dependencies"
       ]
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes files inside WORKSPACE. Pair with read-only mounts in CI."
     }
   }$json$,
   'npm:@modelcontextprotocol/server-filesystem@2025.3.27', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_git',                 'p_seed_mcp_git',                 '0.6.2',
   $json${
     "name": "git",
     "version": "0.6.2",
     "description": "Inspect and operate on a local Git repository. Implements status, log, diff, branch, checkout, add, and commit tools.",
     "homepage": "https://github.com/modelcontextprotocol/servers/tree/main/src/git",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "uvx",
       "args": ["mcp-server-git", "--repository", "${REPO_PATH}"]
     },
     "packageArguments": [
       {"name": "REPO_PATH", "description": "Absolute path to the git worktree.", "isRequired": true}
     ],
     "usage": {
       "when_to_use": "When you want the agent to reason about a checked-out repo (recent commits, who last touched a file, what changed on this branch) without giving it raw shell.",
       "example_prompts": [
         "What did I change on this branch since main?",
         "Who last touched cli/kai/internal/ide/claude.go and why?"
       ]
     },
     "security": {
       "secrets": "none",
       "network_egress": "none — operates on local .git only",
       "side_effects": "Can create commits and branches in REPO_PATH. Does NOT push."
     }
   }$json$,
   'pip:mcp-server-git==0.6.2', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_fetch',               'p_seed_mcp_fetch',               '0.6.2',
   $json${
     "name": "fetch",
     "version": "0.6.2",
     "description": "Fetches a URL, converts the response to Markdown, and returns it. Supports robots.txt and a configurable user agent.",
     "homepage": "https://github.com/modelcontextprotocol/servers/tree/main/src/fetch",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "uvx",
       "args": ["mcp-server-fetch"]
     },
     "usage": {
       "when_to_use": "When the agent needs to read a public web page (docs, RFCs, vendor changelog). For internal services, prefer a service-specific MCP that handles auth.",
       "example_prompts": [
         "Summarize the changes in https://example.com/release-notes/v2",
         "Fetch https://docs.example.com/api and tell me which endpoints take a body"
       ]
     },
     "security": {
       "secrets": "none",
       "network_egress": "ARBITRARY outbound HTTP(S). REQUIRED: route through the corporate egress gateway with a domain allowlist before approving for non-platform users.",
       "side_effects": "Read-only HTTP GET."
     }
   }$json$,
   'pip:mcp-server-fetch==0.6.2', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_memory',              'p_seed_mcp_memory',              '2025.4.25',
   $json${
     "name": "memory",
     "version": "2025.4.25",
     "description": "Persistent knowledge graph the agent can write entities, relations, and observations into across turns. Stored as JSON on local disk.",
     "homepage": "https://github.com/modelcontextprotocol/servers/tree/main/src/memory",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@modelcontextprotocol/server-memory"],
       "env": {"MEMORY_FILE_PATH": "${MEMORY_FILE_PATH:-./memory.json}"}
     },
     "environmentVariables": [
       {"name": "MEMORY_FILE_PATH", "description": "Absolute path to the JSON file backing the graph. Defaults to ./memory.json.", "isRequired": false, "default": "./memory.json"}
     ],
     "usage": {
       "when_to_use": "Long-running tasks where the agent should remember 'who said what' or 'what is the status of X' across sessions. Each user gets their own MEMORY_FILE_PATH.",
       "example_prompts": [
         "Remember that the prod migration window for orders-service is Tuesdays 02:00 UTC",
         "What do you remember about the Helsinki incident?"
       ]
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes a single JSON file at MEMORY_FILE_PATH. Treat that file as user-confidential."
     }
   }$json$,
   'npm:@modelcontextprotocol/server-memory@2025.4.25', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_sequential_thinking', 'p_seed_mcp_sequential_thinking', '2025.7.1',
   $json${
     "name": "sequential-thinking",
     "version": "2025.7.1",
     "description": "Adds a 'sequentialthinking' tool that lets the model record numbered steps of a chain of thought, revise prior steps, and branch alternate hypotheses.",
     "homepage": "https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@modelcontextprotocol/server-sequential-thinking"]
     },
     "usage": {
       "when_to_use": "Complex planning, debugging, or postmortem-style tasks where forcing the model to write down each step measurably improves quality.",
       "example_prompts": [
         "Use sequential thinking to draft a rollout plan for the auth migration",
         "Walk through this stack trace step by step and find the root cause"
       ]
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "none"
     }
   }$json$,
   'npm:@modelcontextprotocol/server-sequential-thinking@2025.7.1', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now())
ON CONFLICT (package_id, semver) DO NOTHING;

-- ---------------------------------------------------------------------------
-- MCPs — Tier 2: vendor-official servers
-- ---------------------------------------------------------------------------

INSERT INTO packages (id, kind, namespace, name, display_name, description, visibility, owner_team, tags) VALUES
  ('p_seed_mcp_github', 'mcp', 'platform', 'github', 'GitHub',
   'Official GitHub MCP server. Browse repos, read PRs and issues, search code, and (with write scope) open PRs. Auth via personal access token or GitHub App.',
   'internal', 't_platform', ARRAY['github','vcs','official','tier2']),

  ('p_seed_mcp_sentry', 'mcp', 'platform', 'sentry', 'Sentry',
   'Official Sentry MCP server. Pull issues, events, and stack traces into the agent so it can triage incidents and propose fixes against your codebase.',
   'internal', 't_platform', ARRAY['sentry','observability','official','tier2']),

  ('p_seed_mcp_playwright', 'mcp', 'platform', 'playwright', 'Playwright (browser)',
   'Microsoft-official browser automation MCP. Headless Chromium driven by accessibility-tree snapshots — well-suited for QA scripts and end-to-end smoke tests.',
   'internal', 't_platform', ARRAY['browser','testing','playwright','official','tier2']),

  ('p_seed_mcp_notion', 'mcp', 'platform', 'notion', 'Notion',
   'Official Notion MCP server. Read pages, search the workspace, and create/update pages and database rows. Auth via Notion internal integration token.',
   'internal', 't_platform', ARRAY['notion','docs','knowledge','official','tier2'])
ON CONFLICT (kind, namespace, name) DO NOTHING;

INSERT INTO versions (id, package_id, semver, manifest, artifact_uri, artifact_sha, status, published_by, published_at) VALUES
  ('v_seed_mcp_github',     'p_seed_mcp_github',     '0.10.0',
   $json${
     "name": "github",
     "version": "0.10.0",
     "description": "Official GitHub MCP server (written in Go, distributed as an OCI image). Exposes ~30 tools covering repos, issues, PRs, code search, and Actions.",
     "homepage": "https://github.com/github/github-mcp-server",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "docker",
       "args": ["run", "--rm", "-i", "-e", "GITHUB_PERSONAL_ACCESS_TOKEN", "ghcr.io/github/github-mcp-server:v0.10.0"],
       "env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"}
     },
     "environmentVariables": [
       {"name": "GITHUB_PERSONAL_ACCESS_TOKEN", "description": "Fine-grained PAT. Start with read-only scopes (repo:read, issues:read, pull_requests:read) and only add write scopes per-team.", "isRequired": true, "isSecret": true, "format": "string"}
     ],
     "usage": {
       "when_to_use": "Code review prep, issue triage, cross-repo search, drafting release notes from merged PRs.",
       "example_prompts": [
         "Find every open PR in our org touching services/portal-api and summarize the diffs",
         "Triage the last 10 issues opened in repo X by severity"
       ]
     },
     "security": {
       "secrets": "GitHub PAT — never commit to mcp.json. Use kai-managed secret injection.",
       "network_egress": "api.github.com only.",
       "side_effects": "With write scopes can open PRs, comment on issues, dispatch workflows. Default to read-only."
     }
   }$json$,
   'oci:ghcr.io/github/github-mcp-server:v0.10.0', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_sentry',     'p_seed_mcp_sentry',     '0.13.0',
   $json${
     "name": "sentry",
     "version": "0.13.0",
     "description": "Official Sentry MCP server. Search issues, fetch events with stack traces and breadcrumbs, list releases, and (optionally) update issue state.",
     "homepage": "https://github.com/getsentry/sentry-mcp",
     "license": "Apache-2.0",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@sentry/mcp-server"],
       "env": {
         "SENTRY_AUTH_TOKEN": "${SENTRY_AUTH_TOKEN}",
         "SENTRY_HOST": "${SENTRY_HOST}",
         "SENTRY_ORG": "${SENTRY_ORG}"
       }
     },
     "environmentVariables": [
       {"name": "SENTRY_AUTH_TOKEN", "description": "Sentry user auth token; org-read scope is enough for triage flows.", "isRequired": true, "isSecret": true},
       {"name": "SENTRY_HOST", "description": "Sentry instance hostname (e.g. sentry.internal or sentry.io).", "isRequired": true},
       {"name": "SENTRY_ORG", "description": "Sentry org slug.", "isRequired": true}
     ],
     "usage": {
       "when_to_use": "Incident response: pull the failing event into the agent, let it correlate the stack trace with recent commits via the GitHub MCP, and propose a fix.",
       "example_prompts": [
         "Fetch the top 5 unresolved issues in project orders-service from the last 24h",
         "Show me the breadcrumbs for event abcdef and explain what happened"
       ]
     },
     "security": {
       "secrets": "Sentry auth token. Scope to read-only for general users.",
       "network_egress": "Configured SENTRY_HOST only.",
       "side_effects": "Optional issue assign/resolve tools — disable in default policy."
     }
   }$json$,
   'npm:@sentry/mcp-server@0.13.0', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_playwright', 'p_seed_mcp_playwright', '0.0.30',
   $json${
     "name": "playwright",
     "version": "0.0.30",
     "description": "Microsoft-official Playwright MCP. Drives a real Chromium via the Playwright protocol; tools operate on an accessibility-tree snapshot rather than screenshots, so they are fast and deterministic.",
     "homepage": "https://github.com/microsoft/playwright-mcp",
     "license": "Apache-2.0",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@playwright/mcp@0.0.30", "--headless", "--isolated"]
     },
     "usage": {
       "when_to_use": "End-to-end QA scripts, smoke-testing internal tools, scraping a page that requires JS execution.",
       "example_prompts": [
         "Open https://portal.internal, log in with the demo account, and verify the catalog page shows the new package",
         "Navigate to the staging dashboard and tell me which charts fail to load"
       ]
     },
     "security": {
       "secrets": "Browser may receive credentials typed by the agent. Run with --isolated so no profile state persists between sessions.",
       "network_egress": "Whatever URL the agent navigates to — restrict via egress proxy.",
       "side_effects": "Browser interactions (clicks, form submits) on real sites. Treat as a real user."
     }
   }$json$,
   'npm:@playwright/mcp@0.0.30', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_mcp_notion',     'p_seed_mcp_notion',     '1.8.1',
   $json${
     "name": "notion",
     "version": "1.8.1",
     "description": "Official Notion MCP server. Search workspace, read pages with blocks, create/update pages, and modify database rows.",
     "homepage": "https://github.com/makenotion/notion-mcp-server",
     "license": "MIT",
     "runtime": {
       "type": "stdio",
       "command": "npx",
       "args": ["-y", "@notionhq/notion-mcp-server"],
       "env": {"OPENAPI_MCP_HEADERS": "${OPENAPI_MCP_HEADERS}"}
     },
     "environmentVariables": [
       {"name": "OPENAPI_MCP_HEADERS", "description": "JSON: {\"Authorization\":\"Bearer <NOTION_INTEGRATION_TOKEN>\",\"Notion-Version\":\"2022-06-28\"}", "isRequired": true, "isSecret": true}
     ],
     "usage": {
       "when_to_use": "Drafting docs from a conversation, mining the workspace for prior decisions, syncing meeting notes into a database.",
       "example_prompts": [
         "Find every page in the Engineering wiki tagged 'incident' from the last quarter",
         "Create a postmortem page under the Incidents database with the following sections..."
       ]
     },
     "security": {
       "secrets": "Notion internal integration token. Share specific pages/databases with the integration — do not grant workspace-wide access.",
       "network_egress": "api.notion.com only.",
       "side_effects": "Can create and modify pages. Restrict the integration's page access list to scope blast radius."
     }
   }$json$,
   'npm:@notionhq/notion-mcp-server@1.8.1', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now())
ON CONFLICT (package_id, semver) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Skills — Anthropic official document handlers + meta
-- ---------------------------------------------------------------------------

INSERT INTO packages (id, kind, namespace, name, display_name, description, visibility, owner_team, tags) VALUES
  ('p_seed_skill_pdf', 'skill', 'platform', 'pdf', 'PDF Handler',
   'Read, extract text from, fill, and produce PDF documents. The canonical Skill for any "summarize this PDF" or "fill out this form" workflow.',
   'internal', 't_platform', ARRAY['document','pdf','anthropic-official']),

  ('p_seed_skill_docx', 'skill', 'platform', 'docx', 'Word Document Handler',
   'Create and edit Microsoft Word .docx files with tracked-changes support. Useful for contract markup and report generation.',
   'internal', 't_platform', ARRAY['document','docx','word','anthropic-official']),

  ('p_seed_skill_xlsx', 'skill', 'platform', 'xlsx', 'Excel Spreadsheet Handler',
   'Read and write Excel .xlsx files including formulas, formatting, and multiple sheets. Designed for finance/ops report flows.',
   'internal', 't_platform', ARRAY['spreadsheet','xlsx','excel','anthropic-official']),

  ('p_seed_skill_pptx', 'skill', 'platform', 'pptx', 'PowerPoint Presentation Handler',
   'Build and edit .pptx decks slide-by-slide. Pairs well with internal templates checked in to a shared repo.',
   'internal', 't_platform', ARRAY['presentation','pptx','powerpoint','anthropic-official']),

  ('p_seed_skill_creator', 'skill', 'platform', 'skill-creator', 'Skill Creator',
   'Meta-skill that scaffolds a new Agent Skill: writes SKILL.md frontmatter, sets up scripts/, and explains the publish workflow. Onboarding tool for new contributors.',
   'internal', 't_platform', ARRAY['meta','scaffolding','onboarding','anthropic-official'])
ON CONFLICT (kind, namespace, name) DO NOTHING;

INSERT INTO versions (id, package_id, semver, manifest, artifact_uri, artifact_sha, status, published_by, published_at) VALUES
  ('v_seed_skill_pdf',     'p_seed_skill_pdf',     '1.0.0',
   $json${
     "name": "pdf",
     "version": "1.0.0",
     "description": "Read, extract, fill, and create PDF documents. Bundles a small Python toolchain (pypdf, pdfplumber) under scripts/.",
     "homepage": "https://github.com/anthropics/skills/tree/main/document-skills/pdf",
     "license": "MIT",
     "skill": {
       "entry": "SKILL.md",
       "tags": ["document", "pdf"]
     },
     "usage": {
       "when_to_use": "User uploads a PDF and asks the agent to summarize, extract specific fields, or fill out a form template.",
       "example_prompts": [
         "Extract the line items from this invoice PDF and total them",
         "Fill out this expense form PDF with the values from my last trip"
       ],
       "trigger": "when the user uploads a PDF or asks to read/produce a PDF"
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes PDF output to the agent workspace. PDFs may contain JS — the bundled scripts strip active content before parsing."
     }
   }$json$,
   's3://ai-tools-hub/skills/pdf/1.0.0.tar.gz', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_skill_docx',    'p_seed_skill_docx',    '1.0.0',
   $json${
     "name": "docx",
     "version": "1.0.0",
     "description": "Create and edit .docx files with tracked-changes support, styles, tables, and embedded images. Backed by python-docx.",
     "homepage": "https://github.com/anthropics/skills/tree/main/document-skills/docx",
     "license": "MIT",
     "skill": {
       "entry": "SKILL.md",
       "tags": ["document", "docx", "word"]
     },
     "usage": {
       "when_to_use": "Drafting a policy document, redlining a contract with tracked changes, or generating a templated report.",
       "example_prompts": [
         "Open this contract and add tracked-change comments where the indemnity terms differ from our standard",
         "Generate a Q3 status report .docx from this list of bullets"
       ],
       "trigger": "when the user asks to read or produce a .docx file"
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes .docx files in the agent workspace."
     }
   }$json$,
   's3://ai-tools-hub/skills/docx/1.0.0.tar.gz', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_skill_xlsx',    'p_seed_skill_xlsx',    '1.0.0',
   $json${
     "name": "xlsx",
     "version": "1.0.0",
     "description": "Read/write .xlsx workbooks with formulas, multiple sheets, and basic formatting. Backed by openpyxl.",
     "homepage": "https://github.com/anthropics/skills/tree/main/document-skills/xlsx",
     "license": "MIT",
     "skill": {
       "entry": "SKILL.md",
       "tags": ["spreadsheet", "xlsx", "excel"]
     },
     "usage": {
       "when_to_use": "Finance/ops flows: produce a forecast workbook, reformat exported CSVs, audit formulas in a vendor-supplied sheet.",
       "example_prompts": [
         "Convert this CSV to a formatted xlsx with totals and a pivot",
         "Find every formula in sheet 'Q4' that references an external workbook"
       ],
       "trigger": "when the user asks to read or produce an Excel file"
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes .xlsx files. Macros (.xlsm) are NOT executed by this skill."
     }
   }$json$,
   's3://ai-tools-hub/skills/xlsx/1.0.0.tar.gz', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_skill_pptx',    'p_seed_skill_pptx',    '1.0.0',
   $json${
     "name": "pptx",
     "version": "1.0.0",
     "description": "Build and edit .pptx decks slide-by-slide with layouts, images, and speaker notes. Backed by python-pptx.",
     "homepage": "https://github.com/anthropics/skills/tree/main/document-skills/pptx",
     "license": "MIT",
     "skill": {
       "entry": "SKILL.md",
       "tags": ["presentation", "pptx", "powerpoint"]
     },
     "usage": {
       "when_to_use": "Generating a draft deck from a brief, applying a corporate template to an existing deck, or extracting speaker notes for review.",
       "example_prompts": [
         "Turn these meeting notes into a 6-slide all-hands deck using template-q3.pptx",
         "Pull out the speaker notes from this deck for translation"
       ],
       "trigger": "when the user asks to read or produce a PowerPoint file"
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes .pptx files."
     }
   }$json$,
   's3://ai-tools-hub/skills/pptx/1.0.0.tar.gz', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now()),

  ('v_seed_skill_creator', 'p_seed_skill_creator', '1.0.0',
   $json${
     "name": "skill-creator",
     "version": "1.0.0",
     "description": "Scaffolds a new Agent Skill: prompts for name and trigger, writes SKILL.md with the right frontmatter, creates the scripts/ directory, and explains how to publish via kai.",
     "homepage": "https://github.com/anthropics/skills/tree/main/skill-creator",
     "license": "MIT",
     "skill": {
       "entry": "SKILL.md",
       "tags": ["meta", "scaffolding", "onboarding"]
     },
     "usage": {
       "when_to_use": "First-time contributors building a new skill. Saves them from copy-pasting the frontmatter shape from another skill.",
       "example_prompts": [
         "Help me build a new skill that summarizes Linear tickets",
         "Scaffold a skill that wraps our internal billing CLI"
       ],
       "trigger": "when the user wants to create a new Agent Skill"
     },
     "security": {
       "secrets": "none",
       "network_egress": "none",
       "side_effects": "Writes a new directory with SKILL.md and supporting files."
     }
   }$json$,
   's3://ai-tools-hub/skills/skill-creator/1.0.0.tar.gz', 'pending-publish-pipeline-mirror',
   'published', 'u_alice', now())
ON CONFLICT (package_id, semver) DO NOTHING;
