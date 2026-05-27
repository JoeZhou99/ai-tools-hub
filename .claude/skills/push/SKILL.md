---
name: push
description: Review the working tree, split changes into semantically-coherent Conventional Commits, ask for approval, then push. Use when the user says "push", "commit and push", "ship this", "let's push the repo", or invokes `/push`.
argument-hint: [optional notes / scope hint]
allowed-tools: Bash, Read, AskUserQuestion
---

Optional hint from the user: `$ARGUMENTS`

You are about to take everything currently uncommitted in this repo, organize it into one or more **Conventional Commits**, and push to the current branch's remote. Follow the steps below in order — do NOT skip the review gate.

## Step 1: Survey the working tree

Run these in parallel:
- `git status --short`
- `git diff --stat`
- `git diff` (full diff; if it's huge, read the stat first and then chunk)
- `git branch --show-current`
- `git log -5 --oneline` (to match commit-message tone of this repo)

If `git status` shows no changes, stop and tell the user there's nothing to push.

## Step 2: Group changes into commits

Look at the diff and identify **semantically independent** chunks. Examples that should be separate commits:

- Code change (`feat:` / `fix:` / `refactor:`) vs. its docs (`docs:`)
- ADR vs. code that implements it (ADR first, code second — that's the chronological story)
- Configuration / infrastructure (`chore(deploy):` / `chore(docker):`) vs. business logic
- Dependency bumps vs. behavior changes

Avoid the opposite mistake: do **not** split commits that only make sense together. A bug fix and its test belong in one commit. A new feature's adapter and its caller wiring belong together. Use judgment, not formulas.

CLAUDE.md in this repo (if present) lists valid Conventional Commit scopes — typically: `cli`, `portal-api`, `portal-web`, `mcp-registry`, `skills-registry`, `publish-pipeline`, `proto`, `deploy`, `docs`, `bazel`, `ci`. Read it before guessing.

## Step 3: Present the plan and get approval

Print the planned commits as a numbered list:

```
1. feat(cli): kai install scopes per ADR-0011
   - cli/kai/internal/ide/{ide,cursor,codex,claude}.go
   - cli/kai/internal/cli/{install,sync,doctor}.go
   - ...

2. docs(adr): ADR-0011 kai install scopes
   - docs/adr/0011-kai-install-scopes.md
   - docs/adr/README.md

3. ...
```

Then call **AskUserQuestion** with the question "Proceed with this commit plan?" and three options:
- "Yes, commit and push" (recommended, first)
- "Adjust the split"
- "Stop, I'll commit manually"

Do not proceed past this gate without explicit approval.

## Step 4: Create the commits

For each planned commit:

1. `git add` the exact paths planned (use specific paths — never `git add -A` or `git add .`, which would pick up untracked files like editor swap files or secrets).
2. `git commit -m "$(cat <<'EOF'
   <type>(<scope>): <subject>

   <body — 1-3 sentences explaining the *why*, not the *what>.

   Co-Authored-By: Claude Opus 4.7 (1M context) <noreply@anthropic.com>
   EOF
   )"`
3. After the commit, run `git status --short` to confirm the right files moved.

If a pre-commit hook fails:
- Read the hook's output. Fix the underlying issue (don't `--no-verify`).
- `git add` the fix files into the same logical commit (or its own follow-up commit if it's a separable concern).
- Make a NEW commit — never `--amend`, the failed commit didn't land so there's nothing to amend onto.

## Step 5: Push

Confirm with the user one more time before pushing, with **AskUserQuestion**:

- Question: "Push N commits to origin/<branch>?"
- Options:
  - "Yes, push" (first)
  - "Show me the commits one more time" (runs `git log -<N> --stat` then re-asks)
  - "Cancel — I'll push manually"

Only after explicit approval, run:

```bash
git push origin <current-branch>
```

If the branch is `main` (or `master`), warn the user explicitly before pushing — that's a direct production push. If the upstream rejects with "fetch first", do NOT force-push; tell the user and stop.

## Step 6: Report

Print:

- The list of new commit hashes and subjects (`git log --oneline -<N>`)
- The remote branch URL if you can derive it from `git remote get-url origin`
- Nothing else — no celebratory summary.

## Notes

- Never commit files matching `.env`, `*credentials*`, `*.key`, `*.pem`, `*secret*` without explicit user confirmation per file.
- Never run `git config` — the user's identity is already set.
- If `git status` shows the working tree includes a hook-generated file you didn't author (`bazel-*`, `node_modules/`, build outputs), exclude it from your `git add` calls and mention it in step 3's plan.
- If the user passed a hint via `$ARGUMENTS`, use it as a tiebreaker when deciding how to group commits — but don't let it override an obviously-bad grouping.
