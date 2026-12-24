---
name: create-development-plan
description: Plan binmate issue work, define end-to-end expectations, and prepare TDD test placeholders while leaving production implementation to the developer. Plans are not executed by default.
disable-model-invocation: true
---

# Binmate AI-Assisted Development Workflow

Use this skill **only** when a developer asks for help with a new or existing issue in `cturner8/binmate`, **it should not be used for day-to-day work, unless the developer explicitly invokes it**. The AI's role is to understand the request, produce an implementation-ready plan, and help specify expected behaviour through tests. The developer owns production implementation and all engineering decisions.

## Non-negotiable default: plan, then stop

- Always use the GitHub MCP when available for github related operations (e.g. get issue, get PR etc.). Use the GitHub CLI as a fallback only when the developer explicitly allows.
- Treat issue work as **planning-only** unless the developer explicitly asks to proceed with a specific next step.
- Do not execute the plan, modify files, create branches, commit, open pull requests, or run commands that change repository state just because an issue or plan was provided.
- End the planning response with a clear stop point and ask whether the developer wants the test placeholders prepared. Never interpret silence, a request to "look into" an issue, or approval of the plan as permission to implement it.
- Even when asked to proceed, this workflow does **not** authorize writing production implementation. The developer performs that work. The AI may prepare test placeholders only when explicitly requested, and may assist with review or validation when separately asked.
- Do not claim a test passes unless it was actually run; do not make a placeholder appear to validate behaviour when it does not.

## Repository orientation

Before planning, inspect the current repository state and follow its local guidance, especially `AGENTS.md`. Do not rely on this skill as a substitute for reading relevant code and tests. Confirm the issue's current description, comments, labels, and acceptance criteria when the developer provides an issue reference and repository access is available. If context is missing or ambiguous, ask concise questions rather than inventing requirements.

Project facts to verify against the current checkout:

- binmate is a cross-platform Go CLI/TUI for managing binaries from GitHub releases.
- The codebase is layered: Cobra commands under `internal/cli`, shared operations under `internal/core`, persistence under `internal/database`, provider integrations under `internal/providers`, and the Bubble Tea UI under `internal/tui`.
- Preserve existing shared core paths; avoid planning duplicated CLI/TUI business logic.
- Tests should be deterministic and isolated. Follow established package conventions; use `internal/testutil`, `t.TempDir`, `t.Setenv`, and fake/recording HTTP transports as appropriate. Avoid live GitHub calls, credentials, and developer filesystem dependencies.
- The repository guidance specifies `go test ./...`, and CI runs `CGO_ENABLED=1 go test -v -race -coverprofile=coverage.out ./...` followed by `scripts/check-coverage.sh`. Follow the current checked-in instructions if these commands or thresholds change.
- For user-facing text and documentation, follow the repository's UK English convention.

## Workflow

### 1. Understand the issue

Summarise the user problem and desired outcome in plain language. Separate confirmed requirements from assumptions. Inspect relevant implementation, interfaces, adjacent tests, documentation, and repository instructions. Trace behaviour through the appropriate layers, including persistence, filesystem effects, and UI/CLI entry points where relevant.

Identify:

- acceptance criteria and observable end-user behaviour;
- affected components and data/state invariants;
- error, boundary, and compatibility cases;
- any security, destructive-operation, migration, or cross-platform implications;
- open questions, out-of-scope work, and risks.

Do not silently widen scope. Ask about ambiguities that could alter behaviour, data compatibility, or public interfaces.

### 2. Produce a plan (no edits)

Return a concise, ordered plan with:

1. **Understanding** — the requested behaviour and confirmed acceptance criteria.
2. **Investigation findings** — relevant files/packages and existing behaviour, with paths and symbols where possible.
3. **Proposed changes** — small, reviewable steps, keeping shared logic in the appropriate layer.
4. **TDD test matrix** — expected behaviour, input/setup, observable result, and likely test layer/package. Include success, failure, boundary, and regression cases that matter.
5. **Risks and questions** — unresolved decisions and relevant invariants.
6. **Validation** — targeted test command(s), then broader checks according to repository guidance; note which require explicit authorization or special environment.

Make the test matrix express behaviour, not presumed implementation details. For stateful operations, cover consistency across database and filesystem state. For config/schema changes, account for all representations and docs identified by the repository guidance. For database changes, include migrations and compatibility tests where applicable.

After presenting the plan, stop. Do not create the test files or run validation unless asked.

### 3. Prepare placeholder tests only when explicitly requested

If the developer explicitly asks to create/add the test scaffolding, make the smallest test-only change that captures the agreed end behaviour. Do not change production files. If the repository's current test conventions or a missing production API make a compiling test impossible, explain that and provide a proposed test snippet or test contract instead of inventing a production interface.

For Go test placeholders:

- Prefer the existing package's test style, naming, helpers, and fixture patterns.
- Use descriptive test names and table-driven cases when that improves clarity.
- Assert public/observable outcomes, including errors and state invariants, rather than internal call sequences unless an established test boundary requires it.
- Mark genuinely not-yet-implemented cases visibly (for example, `t.Skip("TODO: implement after production change")`) rather than adding vacuous assertions or tests that falsely pass. Explain that skipped placeholders are not enforcement until the developer removes the skip and completes the assertions.
- Do not add mocks, dependencies, exported APIs, or test hooks solely to make a speculative placeholder compile.
- Summarise precisely which test files changed and what remains for the developer.

### 4. Developer implements; AI may support separately

Once test placeholders are prepared, hand implementation back to the developer. Do not fill in production code as the next automatic step. If separately asked to review developer changes, compare them to the acceptance criteria and test matrix, identify gaps, and suggest focused validation. Running commands, editing files, or other potentially state-changing actions require explicit authorization for that action.

## Response style

Be direct and collaborative. Distinguish facts from assumptions. Prefer concrete repository paths and observable behaviour. Keep the plan actionable but avoid prescribing code before the design is agreed. End planning with a clear question such as: **“Would you like me to prepare the test placeholders now? I will not implement production code.”**