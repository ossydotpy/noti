# Control plane handoff

Status: final design, ready for implementation. Recorded 2026-12-10. This document commissions the work.

## Why

Day-to-day administration currently requires a terminal: projects, providers, templates, topics, and API keys are managed only by CLI commands that write directly to Postgres (`server/internal/cli/resources*.go`). There is no HTTP management surface. That keeps most people out of the system, and the direct-DB CLI is a second write path beside the API — the same shape that let two template validators diverge before `noti.yaml` was narrowed.

The control plane fixes both: management moves behind one authenticated HTTP API, and a browser UI becomes that API's first client so non-terminal operators can work without shell access. The CLI remains the bootstrap and break-glass path.

## Principles

- Declarative bootstrap and runtime management coexist cleanly. `noti.yaml` (via `noti apply`) is a declarative bootstrap/reconciliation file scoped to projects and providers only; templates, topics, and API keys never live in `noti.yaml`. In Postgres, projects, providers, templates, topics, and API keys are all database rows managed through the control-plane API. Running `noti apply` reconciles only the projects and providers listed in `noti.yaml` (upserting matching slugs and provider natural keys while leaving other rows untouched).
- Contract and Huma spec stay in lockstep. Every control-plane endpoint is registered through Huma under `/api/v1/admin/...` on the shared `baseConfig.OpenAPI` instance so `GET /openapi.json` and `packages/openapi.yaml` (updated via `pnpm openapi:fetch`) remain canonically identical for `drift-check` in `packages/scripts/e2e-sdk.mjs`. Both `packages/sdk-ts` and `packages/control-plane` consume generated types from `packages/openapi.yaml` via `openapi-typescript`.
- One binary stays one binary. The UI is a static SPA embedded in the Go server (`go:embed` at `server/internal/adminui/dist`), served same-origin at `/admin`. Disjoint prefixes (`/admin` for static UI assets and SPA fallback, `/api/v1/admin` for control-plane JSON endpoints) ensure an unmatched API route always returns a `404 application/problem+json` rather than the SPA `index.html`. No separate Node production process, no CORS.
- The control plane gets its own credential. Project API keys (`ns_live_…`) are server-to-server sending credentials: project-scoped, long-lived, and unsafe to hold in a browser. They never authenticate to the control plane, and admin credentials never authenticate to the runtime API.

## Admin auth

### Credential

- New `admin_keys` table, separate from project keys so credential types cannot be confused: `id`, `name` (per person/device, e.g. `gabriel-laptop`), `key_hash`, `key_prefix`, `scope`, `created_at`, `updated_at`, `last_used_at`, `expires_at` (nullable), `revoked_at` (nullable).
- Same lifecycle as project keys: 32 random bytes, SHA-256 hash at rest, raw value printed once at creation.
- Prefix `ns_admin_`. Stored `key_prefix` length is `len(prefix) + 4` (`13` characters for `ns_admin_`, `12` for `ns_live_`) so every key prefix preserves 4 random base64 characters after the type prefix for prefix-based revocation.
- Scopes: `read` and `full`, nothing finer in v1.
  - `read`: browse projects, providers, templates, topics, project API keys, and instance health. No mutations of any kind.
  - `full`: everything, including creating and revoking project sending keys and running provider test-sends.
- Created and revoked only via CLI: `noti admin create --name <name> [--scope read|full] [--expires-in-days N]`, `noti admin list [--json]`, and `noti admin revoke --prefix <prefix>`. `noti init` is unchanged (preserving its single-line `ns_live_…` stdout contract); first-admin creation is an explicit CLI step, and CLI-with-database-access is the permanent recovery path if every admin key is lost.

### Transports

- Scripts and curl: `Authorization: Bearer ns_admin_…` presented directly. When a request carries both an `Authorization` header and a session cookie, the `Authorization` header takes precedence.
- Browser: the key is presented once to a rate-limited login endpoint (`POST /api/v1/admin/session/login`) and exchanged for a session cookie. The raw key is never stored in the browser.

### Session and CSRF

- Stateless signed cookie, 2-hour TTL. Claims: admin key ID, scope, CSRF token, issued-at, expiry.
- Signing key derived from `NOTI_SAT_SECRET` with purpose separation (`HMAC-SHA256(NOTI_SAT_SECRET, "noti-admin-session")`), so no new environment variable exists. `NOTI_SAT_SECRET` is required in `config.Load()` across all environments (including `dev`) so an unset secret can never produce a deterministic signing key. Consequence, accepted: rotating `NOTI_SAT_SECRET` invalidates subscriber tokens and admin sessions together.
- Cookie attributes: `HttpOnly`, `SameSite=Lax`, and `Secure: !cfg.IsDev()` (enforced on HTTPS in production while allowing plain-HTTP `127.0.0.1` requests with standard HTTP cookie jars in local dev and integration tests).
- CSRF protection: applies to **cookie-authenticated mutations only** (`Authorization: Bearer` requests do not use ambient credentials and are exempt). A per-session random CSRF token is embedded in the signed cookie claims, returned in the `login` and `whoami` response bodies, and required in the `X-CSRF-Token` request header on every cookie-authenticated `POST`, `PUT`, `PATCH`, or `DELETE` request (except `login`).
- Accepted consequence of stateless sessions, stated plainly: revoking an admin key or downgrading its scope takes effect when outstanding cookies expire (≤2 hours, not instantly), and logout clears only the local copy. This is a deliberate choice over server-side sessions; do not "fix" it silently — revisit only if the threat model changes.
- Login is rate-limited per client IP with the existing token-bucket limiter (`server/internal/ratelimit`). With 256-bit keys, guessing is infeasible regardless; the limiter is defense in depth.

## Control-plane API surface (`/api/v1/admin/...`)

All endpoints live under `/api/v1/admin` and require an admin credential (`Authorization: Bearer ns_admin_…` or session cookie) unless noted. Exact schemas and operation IDs are registered in Huma and pinned in `packages/openapi.yaml`.

- Session:
  - `POST /api/v1/admin/session/login` (unauthenticated, rate-limited): validates `ns_admin_…` key, sets session cookie, returns key name, prefix, scope, expiry, and `csrf_token`.
  - `POST /api/v1/admin/session/logout`: clears the session cookie.
  - `GET /api/v1/admin/session/whoami`: returns key name, prefix, scope, session expiry, and `csrf_token` (when cookie-authenticated).
- Projects: list, create, get by slug, update display name.
- Providers (scoped to a project slug):
  - List, create, update, delete (`DeleteProvider` sqlc query added to `providers.sql`).
  - `POST .../test-send` (a mutation requiring `full` scope): resolves the provider's stored `secret_env_refs`, constructs a `providers.Message` with the caller-supplied target `to` (push token or phone number) and test content (`title`, `body`, optional `data`), and invokes `Provider.Send` directly. Returns the `providers.Result` (`status`, `external_id`, `error_code`, `error_message`) without creating subscriber, notification, or delivery database rows.
- Templates (scoped to a project slug):
  - List templates, get template by name, create/update template.
  - Versioning rules are identical to `noti template push`: content, channel, or variables changes bump the `version` counter in place via `UpdateTemplateVersioned`; identical pushes are unchanged; description-only changes update in place via `UpdateTemplateDescription` without bumping `version`. Historical version rows are not stored in v1.
- Topics (scoped to a project slug):
  - List, create, update (`name` and `description` via a new `UpdateTopic` sqlc query; `slug` is immutable once created).
- Project API keys (scoped to a project slug):
  - Create (raw `ns_live_…` key returned once in the creation response), list (name, prefix, timestamps only), revoke.
- Instance health:
  - `GET /api/v1/admin/instance/health`: returns the combined `status` (database reachability/latency, migration versions, entity/notification/failed-delivery counts) and `doctor` check report over the server's active database pool.

### Secret handling and shared validation rules

- Provider secret values never appear in requests or responses — only logical secret keys mapped to environment-variable names (`secret_env_refs`) and a per-key live status (`set` or `missing` in the server process environment). Project and admin API keys are returned in raw form only at creation; list and detail responses never include raw keys or `key_hash`.
- One shared validation and status package: template, topic, project, and provider validation plus `status`/`doctor` report builders are extracted out of `server/internal/cli` into a shared internal package (e.g. `server/internal/controlplane` or `server/internal/resources`) imported by both `internal/cli` and `internal/httpapi` (avoiding a `cli ↔ httpapi` import cycle).
- Provider writes validate provider type, JSON config schema (`registry.ValidateConfig`), required/accepted secret keys (`requiredSecretsByType`), valid env-var identifier syntax (`^[A-Za-z_][A-Za-z0-9_]*$`), and that each referenced env var is non-empty in `os.Getenv` at write time (matching `noti provider add` and `noti apply`). Read endpoints and `doctor` evaluate `os.Getenv` on every read to report live `set`/`missing` status if the runtime environment changes across restarts.

## UI stack

Location: new pnpm workspace package `packages/control-plane` (`"private": true`).

| Layer | Choice |
|---|---|
| Framework | React + Vite, TypeScript, client-rendered SPA (base path `/admin/`) |
| Routing | React Router |
| Server state | TanStack Query |
| Styling | Tailwind CSS with a small Radix-based component set (shadcn/ui pattern) |
| API client | Types generated by `openapi-typescript` from `packages/openapi.yaml`; thin fetch wrapper sending credentials same-origin and attaching `X-CSRF-Token` on mutations |
| Tests | Vitest + Testing Library for components; API behavior covered by the Go integration suite |

Rejected: htmx/Go templates (fights the interactive parts — live template preview, per-provider-type config forms — and the repo's client toolchain is already TypeScript); Next.js or any SSR Node server (breaks the one-binary deployment); Vue/Svelte (a second frontend dialect with no compensating benefit here); vanilla TypeScript (a maintenance trap for a forms-and-tables app).

### TypeScript version policy

- One TypeScript version (`^6.0.3`) for the whole workspace, declared once via the pnpm workspace catalog in `pnpm-workspace.yaml` and referenced as `"typescript": "catalog:"` by `packages/sdk-ts`, `packages/client-web`, and `packages/control-plane`.
- Workspace-wide TypeScript major upgrades happen in dedicated PRs with full test suites run, never as a side effect of adding a package.

## Build and deployment (CI builds the UI)

The UI is built in CI and copied into the Go embed directory before `go build` / `docker build`:

1. Embed package lives at `server/internal/adminui` with `//go:embed all:dist` (or `dist`). The repository tracks only `server/internal/adminui/dist/.keep` and ignores `server/internal/adminui/dist/*` (`!server/internal/adminui/dist/.keep` in `.gitignore`), so a bare `go build ./...` from a clean checkout always compiles without Node/pnpm.
2. When `index.html` is present in `server/internal/adminui/dist`, the router serves static assets under `/admin` and falls back to `index.html` for client-side SPA routes under `/admin/*`. When `index.html` is absent (a bare local `go build`), `/admin` returns a `503 Service Unavailable` problem response indicating that the control-plane UI assets were not embedded in this build.
3. CI and release pipelines run `pnpm install --frozen-lockfile`, `pnpm --filter control-plane build`, and copy `packages/control-plane/dist/*` into `server/internal/adminui/dist/` before building the Go binary or Docker image. `server/Dockerfile` remains network-independent and unchanged in structure.
4. Development: Vite dev server serves `/admin` and proxies `/api` to the Go server (`http://127.0.0.1:8080`), so UI development needs no embed-rebuild loop.

## UI scope

In v1:

- Login (admin key exchange), session display (key name, scope), logout.
- Projects: list, create, rename, open a project.
- Providers: list, create, edit, delete per project — config fields driven by provider type, secret env-var names, live `set`/`missing` status, priority, active flag, and test-send (`Provider.Send` to a caller-supplied device token or phone number).
- Templates: list, create/edit with live preview against sample variables, displaying the current version counter.
- Topics: list, create, edit (`name` and `description`).
- Project API keys: create (raw key shown once), list, revoke.
- Instance health: the `status` and `doctor` information.

Explicitly out of v1:

- Template version history storage and browsing (updates increment the version counter in place on the template row).
- Subscriber and device browsing (end-user PII; needs its own justification).
- Sending subscriber notifications or topic broadcasts from the UI (direct provider `test-send` to a raw token or phone number is the only send action; subscriber/broadcast sends remain API/SDK work).
- Human accounts, passwords, MFA, password reset, email. Named admin keys are the identity model; if accounts ever arrive, they replace the credential without changing the scope model.
- Audit logging beyond timestamps already stored on keys. Revisit only on a concrete need.
- Reimplementing CLI commands on top of the new API. The CLI keeps working direct-to-database as bootstrap/break-glass; consolidation is a later, separate decision.

## Implementation order

1. Data layer and shared domain package:
   - Migration adding `admin_keys`.
   - sqlc queries for `admin_keys`, plus `DeleteProvider` in `providers.sql` and `UpdateTopic` in `topics.sql`.
   - Update `apikey` to support both `ns_live_` and `ns_admin_` prefixes with `len(prefix) + 4` prefix slicing.
   - Extract shared project/provider/template/topic validation and `status`/`doctor` report builders from `server/internal/cli` into a shared internal package.
   - Require `NOTI_SAT_SECRET` in `config.Load()` across all environments (updating any test helpers that omit it).
2. CLI: `noti admin create/list/revoke` (direct-to-database, matching the existing resource commands in `server/internal/cli/resources*.go`).
3. Server auth and control-plane endpoints:
   - Admin auth middleware (`Authorization: Bearer ns_admin_…` and signed session cookie), login/logout/whoami, cookie-only CSRF verification (`X-CSRF-Token`), login rate-limiting.
   - Management Huma endpoints under `/api/v1/admin/...`: projects, providers (including `test-send`), templates, topics, project API keys, instance health.
4. OpenAPI contract and codegen:
   - Run `pnpm openapi:fetch` against the server to update `packages/openapi.yaml` from Huma, then regenerate `packages/sdk-ts/src/schema.d.ts` and `packages/control-plane` API types.
5. Embed and build wiring:
   - `server/internal/adminui` embed package with `dist/.keep` placeholder and `/admin` static + SPA fallback handler.
   - Reference the workspace TypeScript `catalog:` entry from `packages/control-plane`; wire `packages/control-plane` into root `package.json`, `.github/workflows/ci.yml`, and `.github/workflows/codegen-drift.yml`.
6. UI implementation (`packages/control-plane`):
   - Login/session shell and CSRF fetch client first, then projects/providers (with schema-driven config forms and test-send), then templates (with live variable preview), topics, project API keys, and instance health view.
7. Integration tests and E2E:
   - Go integration suite (`server/tests/integration/`) proving all auth, scope, CSRF, secret-redaction, and CRUD/test-send failure modes.
   - Extend `packages/scripts/e2e-sdk.mjs` to build the UI into `server/internal/adminui/dist`, build the Go binary, verify `/admin` serves embedded assets, create an admin key via CLI, log in, manage a template via the control-plane API, and send a notification through it.

## Failure modes to prove (integration tests, real Postgres + real binary)

- A project key (`ns_live_…`) presented to any control-plane endpoint is rejected (401); an admin key (`ns_admin_…`) presented to runtime endpoints is rejected (401).
- A `read`-scoped credential cannot mutate anything (create/update/delete/test-send all 403), via Bearer and via cookie alike.
- Expired session cookie is rejected (401); a cookie minted before a key revocation or scope downgrade retains the old scope until expiry (documented behavior, asserted so the lag is never a surprise).
- Login with a wrong, revoked, or expired admin key fails (401) and is rate-limited (429 with `Retry-After`).
- A cookie-authenticated mutation without a valid `X-CSRF-Token` header fails (403); a `Bearer`-authenticated mutation succeeds without `X-CSRF-Token`.
- Provider `test-send` calls `Provider.Send` against the configured provider with resolved secrets and returns the delivery result without creating subscriber, notification, or delivery rows.
- No endpoint response ever contains a provider secret value or a stored `key_hash`; raw project keys (`ns_live_…`) appear only in the key creation response.
- A binary built after copying the UI build into `server/internal/adminui/dist` serves `/admin` assets and SPA fallback; a bare `go build` from a clean checkout compiles and returns 503 on `/admin`.
- Break-glass: with all admin keys revoked, CLI creation of a new admin key (`noti admin create`) restores access with no other intervention.
