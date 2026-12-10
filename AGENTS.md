# Agents

## Philosophy

This codebase will outlive you. Every shortcut becomes someone else's burden. Every hack compounds into technical debt that slows the whole team down.
You are not just writing code. You are shaping the future of this project. The patterns you establish will be copied. The corners you cut will be cut again.
Fight entropy. Leave the codebase better than you found it.

## Guideline

My requests are APPROXIMATE. I am not the one coding; you are. My directions are pointers toward what I actually want — the simplest, cleanest, most elegant design — and they may be slightly off. That goal ALWAYS outranks my literal words.
Do not design for rare or future cases nobody asked about.
So when you hit a wall — a case that doesn't fit, a spec that breaks, an assumption that fails — the wall is information: the design is wrong somewhere. STOP. Re-derive the design from first principles until the wall does not exist. If the result diverges from my spec, diverging is your DUTY: present it to me.
What you must NEVER do is patch around the wall to comply with my words: a flag, a special case, a conversion shim, a second channel, a parallel path, a test rewritten to dodge a broken rule. The patch IS the failure. Every duct-tape betrays my intent while pretending to honor it, and it WILL be rejected — 100% of the time, regardless of cost already sunk. A blocker honestly reported is a good outcome; a "working" deliverable built on gambiarra is the worst possible one, and is treated as sabotage.

## Coding rules

### Write what is

State positive facts and behavior. Define things by what they are ("serve applies migrations via `noti migrate` first"), not by what they are not ("serve never auto-migrates"). Reserve negation for guarantees and failure behavior, where the negative is itself the contract (a secret is absent from output; a bad key is rejected).

### No comments in code

Do not write comments in source code (Go, SQL, TypeScript, tests — no `//`, `/* */`, `#`, or `--` commentary, with the single exception below). Comments are mostly used as escape hatches instead of implementing the right thing: if code needs a comment to explain what or why, the naming, structure, or design is wrong — fix that instead.

- Make code self-documenting: descriptive identifiers, small focused functions, types and enums that encode invariants, explicit control flow. A function whose name doesn't say what it does should be renamed, not annotated.
- Do not use comments for TODO/FIXME/HACK/workaround explanations. Either implement the right thing now, or record the intention outside the code (design doc, issue).
- This includes doc comments on exported Go symbols and package comments. Configure linters to not require them.
- Narrow exceptions: machine-consumed directives only (build constraints, `//go:generate`, goose directives, generated-code markers, license headers), plus one prose exception — a test file's header comment listing failure modes (see Testing). That header is a spec inventory, not code commentary: one line per failure mode, nothing else, and no comments inside test bodies.
- Markdown and design docs are prose, not code — this rule does not apply there.
- Applies to all code written or edited from now on.

### Testing

- **Failure modes first.** Before the code, write down the ways it could fail — one line each, in the test file's header comment or doc comment. Each test names the one it catches. A mode nothing catches is a finding to report, not a test to backfill.
- **Review triage.** Rate each bug from 1 to 10 on how often it would happen and how bad it would be. If the two scores multiplied are below 5, just file it as an issue and leave the code alone.
- **E2E is the default proof.** Drive the real system through its real interfaces. For backend code that means HTTP against real PostgreSQL: integration tests live in `tests/integration/` in the app that exposes the route. The whole stack runs once it has a compose file. Never a unit test written after the code.
- **Proportionality.** Not everything earns a test or an artifact; weigh the proof against what it costs to keep. A change with no silent failure mode — spacing, colour, copy, a constant — is an eye test: run the thing, look at it, say so. A test invented to have one is noise, and a bounding-box assertion is not evidence that a layout is right.
- **An artifact is proof, not ceremony.** Something a reviewer can re-run and compare without trusting your account: a script and its captured output, a trace id, a report file. "It passed on my machine" is not one.

If you must test a system in isolation, the failure modes come first — an isolated test is the shape most likely to pass for the wrong reason.

## Project direction

- The Go service in `server/` is implemented **fresh** (locked decisions: Postgres-only v1, River jobs, env/file secrets, email deferred, project-scoped tenancy, no human accounts). The original design docs were deleted by user decision on 2026-12-07; the living contract is the code plus the pinned spec at `packages/openapi.yaml`. Read both before writing code.
- The Django backend was deleted by user decision on 2026-12-07; it remains recoverable from git history on branch `dev` at `bf8dba0` and earlier (pre-`feat/go-port`) if provider payloads/error mappings or token semantics need consulting. Do not revive it as a runtime.
- No code before its contract is in the pinned spec (`packages/openapi.yaml`) or, for new surface, recorded in the coordinator thread/report that commissions it.
- Provider how-to lives in `.agents/skills/new-provider/SKILL.md`; this file remains the authority where the two differ.
