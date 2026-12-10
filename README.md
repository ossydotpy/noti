# noti

Headless notification service — push, SMS, and in-app — as one Go binary backed by a Postgres database you provision. One instance serves many projects. Runtime operations go through the API; deployment configuration lives in the environment and `noti.yaml`; project data (templates, topics, keys) lives in the database, managed with the `noti` CLI.

Providers: Expo, FCM, APNs (push), Arkesel, Hubtel (SMS). SDKs: [`noti-sdk`](./packages/sdk-ts/README.md), [`noti-client`](./packages/client-web/README.md), [`noti-sdk`](./sdk-python/README.md). API contract: [`packages/openapi.yaml`](./packages/openapi.yaml), served live at `GET /openapi.json`.

## Quickstart

Requires Docker and a Postgres reachable from inside the server container, addressed by a hostname that resolves there — your provider's host, or a container name on a shared Docker network.

```bash
export NOTI_DATABASE_URL="postgres://noti:noti@<postgres-host>:5432/noti?sslmode=disable"
export NOTI_SAT_SECRET="$(openssl rand -hex 32)"   # signing secret; keep it stable

docker build -t noti ./server
docker run --rm -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET noti migrate
docker run -d --name noti -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET -p 8080:8080 noti serve
docker run --rm -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET noti init --project-slug my-app --project-name "My App"  # prints the API key once
```

No Postgres handy? Run one yourself on a shared network, point `NOTI_DATABASE_URL` at its container name, and add `--network noti-net` to the `docker run` commands above:

```bash
docker network create noti-net
docker run -d --name noti-postgres --network noti-net \
  -e POSTGRES_USER=noti -e POSTGRES_PASSWORD=noti -e POSTGRES_DB=noti \
  -p 127.0.0.1:5432:5432 -v noti_postgres_data:/var/lib/postgresql/data \
  postgres:16-alpine
export NOTI_DATABASE_URL="postgres://noti:noti@noti-postgres:5432/noti?sslmode=disable"
```

For host-side CLI work (`apply`, `status`, `doctor`), build locally (`cd server && go build -mod=vendor -o noti ./cmd/noti`) and use `NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable`.

Send a notification with the key from `init` (the `in_app` channel needs no provider setup):

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/subscribers \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"external_id": "user_123", "first_name": "Ada"}'

curl -s -X POST http://127.0.0.1:8080/api/v1/notifications/send \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"subscriber_external_id": "user_123", "channels": ["in_app"], "content": {"title": "Hello", "body": "Your first noti message"}}'
```

## Configuration

Three layers, three homes:

- **Server** — environment only. Required: `NOTI_DATABASE_URL` and `NOTI_SAT_SECRET` (in every environment, including `dev`). Optional: `NOTI_HTTP_ADDR` (default `:8080`), `NOTI_RATE_*_PER_MIN`, `NOTI_IN_APP_ARCHIVE_DAYS` (default 30), `NOTI_LOG_LEVEL` (`debug|info|warn|error`, default `info`; JSON logs to stdout). `noti doctor` validates the live configuration.
- **Projects and providers** — declared in `noti.yaml` and reconciled with `noti apply` (below), or managed at runtime through the control plane (below). `noti.yaml` is the bootstrap path: it creates or updates the projects and providers it lists and leaves every other row untouched.
- **Templates, topics, API keys, and admin keys** — database rows managed through the control plane, or with the CLI commands below. Never in `noti.yaml`.

Provider secret values live in the server process environment; the database and `noti.yaml` store only variable names.

## noti.yaml

`noti apply -f noti.yaml` creates or updates the projects and providers declared in the file, reporting each as created, updated, or unchanged; `--dry-run` prints the plan without writing. `noti init` writes a starter file with your first project and an Expo provider stub. Provider types are `expo`, `fcm`, `apns`, `arkesel`, and `hubtel`; `config` holds each provider's non-secret settings (for example `sender_id` for SMS, `project_id`/`client_email` for FCM, `team_id`/`key_id`/`bundle_id` for APNs), and `secrets` maps each required secret to the environment variable the server reads it from. Quote braced references (`"${VAR}"`); the named variable must be set where `apply` runs.

```yaml
projects:
  - slug: my-app
    name: My App
    providers:
      - type: arkesel
        name: primary
        priority: 0
        config: {sender_id: MyApp}
        secrets:
          api_key: "${ARKESEL_API_KEY}"
```

Files with `templates:` or `topics:` keys are rejected: that content moved to the database (next section), and a stale key would otherwise silently stop being applied.

## Templates and topics

Templates are versioned rows. Push one from a file; changed content creates a new version, an identical push is unchanged, and a description-only change does not bump the version:

```bash
noti template push --project my-app --file welcome.yaml
noti template list --project my-app
```

```yaml
name: welcome
channel: "*"
content:
  title: Welcome
  body: "Hello {{user.name}}"
```

`channel` is `push`, `sms`, or `*` (both); `content` takes `title`, `body`, `image_url`, and `data_payload`. Topics are simpler — created in the database under a project, slug derived from the name when omitted:

```bash
noti topic create --project my-app --name Announcements
noti topic list --project my-app
```

## Control plane

Create an admin key with the CLI, then open the embedded UI at `/admin` and sign in with it (the key is exchanged for a short-lived session cookie; scripts can send it directly as `Authorization: Bearer ns_admin_…` to `/api/v1/admin/...`):

```bash
noti admin create --name gabriel-laptop --scope full   # prints the raw ns_admin_ key once
noti admin list
noti admin revoke --prefix ns_admin_XXXX
```

Admin keys are separate from project `ns_live_…` sending keys and never authenticate to the runtime API. Scopes are `read` (browse only) and `full` (mutations and provider test-sends). The CLI is the bootstrap and break-glass path: with every admin key revoked, `noti admin create` restores access. A binary built from a clean checkout without the UI build step serves `503` at `/admin`; CI builds `packages/control-plane` and copies it into `server/internal/adminui/dist` before building release binaries.

The UI is the first client of the `/api/v1/admin/...` API: it lists and creates projects, adds and edits delivery services with their config fields and secret environment-variable names, edits message templates with a live preview, manages topics and sending keys, and shows instance health.

## Development

Go is pinned in `server/go.mod`; vendored dependencies make Docker builds network-independent. After any `go.mod` change, run `go mod tidy && go mod vendor` together.

```bash
cd server && go build -mod=vendor ./... && go vet ./...
NOTI_TEST_DATABASE_URL="postgres://noti:noti@127.0.0.1:5434/noti?sslmode=disable" go test ./tests/integration/
pnpm --filter noti-sdk test && pnpm --filter noti-client test && pnpm test:e2e
```

## License

MIT — see [LICENSE](./LICENSE).
