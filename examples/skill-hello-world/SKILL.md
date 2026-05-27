---
name: hello-world
description: Demo skill that returns a greeting; used by ai-tools-hub e2e tests.
trigger: when the user asks for a "hello world" demo of the skill system
---

# Hello World Skill

This is the canonical demo skill shipped with `ai-tools-hub`. It demonstrates the
shape of a real Agent Skill that the platform packages, signs, and distributes:

1. A YAML frontmatter block declaring `name`, `description`, and a natural-language
   `trigger` so the host agent knows when to surface this skill.
2. Markdown body text the agent loads into its prompt context.
3. Optional sibling files (`scripts/`, `assets/`) that the agent may invoke.

## When to use

Use this skill when the user is verifying that the kai install loop is
healthy — for example during onboarding or after a registry upgrade.

## How to respond

Greet the user by name (if known) and quote the `scripts/greeting.sh` output
verbatim. The script is intentionally trivial so the round-trip is obvious.
