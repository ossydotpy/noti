# Agents

## Philosophy

Leave the codebase better. Shortcuts create debt, and others copy your patterns.

## Guideline

- Treat requests as approximate pointers. Aim for the simplest, cleanest design; that goal outranks literal words.
- Do not design for rare or unasked cases.
- At a wall — a failed case, spec, or assumption — stop and re-derive the design from first principles until the wall is gone. Present any divergence to the user.
- Never patch around a wall to obey literal words: no flag, special case, shim, second channel, parallel path, or rewritten test. Report a blocker honestly. Gambiarra is sabotage, at any sunk cost.

## Language

- Write all prose in ASD-STE100 (Simplified Technical English): docs, design notes, commits, errors, logs, replies, string literals.
- Use approved words in approved meanings only. One term, one concept, used consistently. If no approved word fits, use the shortest common word in its normal meaning.
- One idea per sentence: 20 words or fewer for instructions, 25 or fewer for descriptions. Active voice; imperative for instructions; simple verbs over verb-nouns.
- Keep responses concise: result and necessary detail only.

## Coding rules

### Write what is

Define a thing by what it is or does ("serve applies migrations via `noti migrate` first"), not by what it is not. Use negation only where the negative is the contract (a secret is absent; a bad key is rejected).

### No comments in code

- Write no comments in code or tests, including Go doc and package comments. Configure linters accordingly. If code needs a comment to explain it, fix the name, structure, or design. Make no TODO, FIXME, or HACK comments: implement now, or record outside the code.
- Allow machine-consumed directives only (build constraints, `//go:generate`, goose, generated-code markers, licenses) plus one prose exception: a test header, one line per failure mode, no comments in test bodies. Markdown and design docs are prose; this rule excludes them. It covers all code written or edited from now on.

### Testing

- **Failure modes first.** Before the code, list each mode in the test header, one line each; each test names its mode. Report an untested mode as a finding; do not backfill a test. Isolated tests pass for the wrong reason most easily, so this applies to them first.
- **Review triage.** Score each bug for frequency and severity, 1–10 each. Product below 5: file an issue, leave the code alone.
- **E2E is the default proof.** Drive the real system through its real interfaces: HTTP against real PostgreSQL for backend code, tests in `tests/integration/` in the owning app; run the full stack once it has a compose file. Never write a unit test after the code.
- **Proportionality.** Weigh proof against upkeep. No silent failure mode (spacing, colour, copy, constant): eye test only. An invented test is noise; a bounding-box assertion proves no layout.
- **An artifact is proof.** A re-runnable script and output, trace id, or report file. "It passed on my machine" is not proof.

## Project direction

- Build the Go service in `server/` fresh. Locked: Postgres-only v1, River jobs, env/file secrets, email deferred, project-scoped tenancy, no human accounts. The contract is the code plus `packages/openapi.yaml` (original design docs deleted 2026-12-07); read both before coding, and write no code before its contract is in the spec — or, for new surface, in the commissioning coordinator thread or report.
- The Django backend was deleted on 2026-12-07. Recover it from git (`dev` at `bf8dba0` and earlier, pre-`feat/go-port`) only for provider payloads, error mappings, or token semantics. Never revive it as a runtime.
- Provider how-to: `.agents/skills/new-provider/SKILL.md`. This file governs on conflict.
