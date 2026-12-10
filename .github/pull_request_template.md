## What

<!-- One or two sentences: what changed and why. -->

## Contract

<!-- Link the pinned-spec entry in packages/openapi.yaml, or the recorded decision that commissions this surface. -->

- [ ] Spec first: the behavior above is pinned in `packages/openapi.yaml`, its commissioning decision is linked here, or this is a docs/chore change with no behavior change.

## Failure modes

<!-- One line per mode, naming the test or subtest that catches it. A mode nothing catches is a finding to report, not a test to backfill. -->

- `failure mode` — `TestName/subtest`

## Verification

<!-- Exact commands and their results. A reviewer re-runs these; "it passed" is not verification. -->

```console
$ <exact command>
<exit status and result line>
```

- [ ] New and changed test files open with the failure-mode header (AGENTS.md, Testing)
- [ ] No comments outside machine-consumed directives (build constraints, `//go:generate`, goose directives, generated-code markers, license headers) and test failure-mode headers (AGENTS.md, Coding rules)
- [ ] Generated files were regenerated, not hand-edited

## Risks / notes

<!-- Behavior changes, compatibility notes, and anything a reviewer should look at twice. -->
