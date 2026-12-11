# Stored template variables as send-time defaults

Status: scope only, recorded 2026-12-11. This document commissions the change; no code is written against it yet.

## Problem

Templates persist a `variables` object (`PUT /api/v1/admin/projects/{slug}/templates/{name}`, `noti template push`), but no send path reads it:

- `server/internal/httpapi/notifications.go:133` builds the render variables from the request's `template_variables` alone.
- `server/internal/httpapi/notifications.go:259` attaches the resolved template, but only `content` is copied into the send (`:262-269`).
- `server/internal/jobs/notify.go:80` renders title, body and data payload with `input.TemplateVariables`, which came from that request map.
- The broadcast path shares `validateSendRequest` (`server/internal/httpapi/broadcasts.go:209`) and persists the same request map (`server/internal/httpapi/broadcasts.go:145`), so it behaves identically.

Consequence: a template authored as `Order {{order_number}} is on its way.` with `variables: {"order_number": "1042"}` sends `Order  is on its way.` when the caller omits `template_variables`. The old admin UI called the field "Default values for the blanks"; the CLI exposes it as `variables`. Both imply fallback values. The current UI says the values are preview-only, which is accurate today but does not match that intent.

## Proposed behavior

A template's stored `variables` are defaults for rendering that template.

1. When a send resolves a template (by `template_name` or `template_id`), merge the template's stored `variables` with the request's `template_variables`; the request wins per key.
2. Render `title`, `body` and `data_payload` from the merged map.
3. Notifications and topic/broadcast sends share the behavior because both enter through `validateSendRequest`.
4. Inline `content` sends have no template and are unchanged.
5. The notification or broadcast row snapshots the merged map at request time, matching how content is already snapshotted. Later edits to the template do not change an already-queued send.

### Merge rule

- Objects merge recursively.
- Arrays, strings, numbers, booleans and `null` from the request replace the default.
- A key omitted from the request keeps its default.
- A key set to `null` clears the default and renders as empty.
- `template_variables: {}` means "no overrides", not "no defaults".

Rationale: the renderer already resolves dotted paths into nested maps (`server/internal/rendering/rendering.go`). A shallow merge would silently drop sibling defaults when a caller overrides one nested key.

## Single touch point

`validateSendRequest` in `server/internal/httpapi/notifications.go`, after `resolvedTemplate` is known (`:232-259`) and before `result.Template = resolvedTemplate`:

- Decode `resolvedTemplate.Variables` (JSONB) into `map[string]any`.
- Deep-merge `body.TemplateVariables` over it.
- Assign the result to `result.Variables`.

Both notification sends (`:317`, `:361`) and broadcasts (`broadcasts.go:209`) call this function, so no second code path is needed.

A malformed stored `variables` value is an internal error (`500`): the row is written only through validated paths, so corruption is a server fault rather than a client fault.

## Contract

No wire fields change. Pin the semantics in the generated contract:

- `PutTemplateInputBody.variables`: defaults used when a send omits a key.
- `TemplateResponse.variables`: the same.
- `SendRequestBody.template_variables` and `BroadcastRequestBody.template_variables`: per-key overrides of the template defaults.

Add Huma `doc:` tags on the corresponding Go fields, run `pnpm openapi:fetch`, and regenerate `packages/sdk-ts/src/schema.d.ts` and the control-plane types.

Update the example-values copy in `packages/control-plane/src/pages/TemplatesPanel.tsx` from "a send uses the values your app supplies" to "a send uses these unless your app supplies its own".

## Failure modes to prove (Go integration, real Postgres)

1. Send by `template_name` with no `template_variables` renders the stored defaults.
2. Send by `template_id` does the same.
3. A request key overrides the matching default.
4. A request nested key overrides one sibling and leaves the other default.
5. A request array replaces a default array; a request `null` clears a default.
6. An inline `content` send ignores stored template variables.
7. A broadcast with a template uses defaults plus request overrides; the broadcast row and every notification carry the merged map.
8. A template with no stored variables behaves exactly as today.
9. The CLI path (`noti template push` then send) uses the pushed variables as defaults.

## Out of scope

- Renaming `variables` or `template_variables`.
- New endpoints, fields, flags, or an explicit "disable defaults" switch.
- Template version-history storage (variable changes already bump the version).
- SDK mapper changes (no wire shape changes).
- Any UI redesign beyond the one copy sentence.

## Open decision

- Deep merge (recommended) versus shallow merge. Shallow is simpler but loses sibling nested defaults; choose it only if nested template defaults are declared unsupported.
- Opt-out. Recommended: no new flag; `{}` means no overrides and `null` clears an individual default. Revisit only with a concrete need.

## Effort

One pure merge helper in `server/internal/controlplane`, one call site in `validateSendRequest`, four Huma `doc:` tags plus regenerated contract and SDK types, the UI copy sentence, and the nine integration cases above. No migration; existing rows become defaults as written.
