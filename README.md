# noti

Notification service for push, SMS, and in-app messages. One Go binary and one Postgres database serve many projects.

Runtime traffic uses the HTTP API. Projects, providers, templates, topics, and keys are database rows, managed with the `noti` CLI or the embedded control plane.

## Quickstart

You need Docker and a Postgres server that the container can reach.

```bash
export NOTI_DATABASE_URL="postgres://noti:noti@<postgres-host>:5432/noti?sslmode=disable"
export NOTI_SAT_SECRET="$(openssl rand -hex 32)"

docker build -t noti ./server
docker run --rm -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET noti migrate
docker run -d --name noti -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET -p 8080:8080 noti serve
docker run --rm -e NOTI_DATABASE_URL -e NOTI_SAT_SECRET noti init --project-slug my-app --project-name "My App"
```

`init` applies migrations, creates the project, and prints one API key. That is the only time it prints the key.

No Postgres yet? Run `docker network create noti-net` and a `postgres:16-alpine` container on it. Then set the host in `NOTI_DATABASE_URL` to the container name.

Add `--network noti-net` to the noti commands. For host-side CLI work, build with `cd server && go build -mod=vendor -o noti ./cmd/noti` and point `NOTI_DATABASE_URL` at `127.0.0.1`.

Send an in-app message. It needs no provider:

```bash
export NOTI_API_KEY="ns_live_..."

curl -s -X POST http://127.0.0.1:8080/api/v1/subscribers \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"external_id": "user_123", "first_name": "Ada"}'

curl -s -X POST http://127.0.0.1:8080/api/v1/notifications/send \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"subscriber_external_id": "user_123", "channels": ["in_app"],
       "content": {"title": "Hello", "body": "Your first noti message"}}'
```

## Concepts

| | |
| --- | --- |
| Project | Tenant. Scopes providers, templates, topics, subscribers, and keys. |
| Subscriber | Recipient, keyed by your `external_id` inside the project. |
| Device | Push token with a platform label, owned by one subscriber. |
| Notification | One send request. It fans out into deliveries. |
| Delivery | One attempt on one channel for one target, with its own status. |
| Provider | Delivery service for a channel. |
| Template | Versioned content for the `push` and `sms` channels. |
| Topic | Named member list. A send to a topic reaches its members. |

Content renders `{{subscriber.first_name}}`, `{{subscriber.last_name}}`, `{{subscriber.email}}`, `{{subscriber.external_id}}`, and template variables. An unknown reference stays as written.

## Sending

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/notifications/send \
  -H "Authorization: Bearer $NOTI_API_KEY" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: welcome-user_123" \
  -d '{"subscriber_external_id": "user_123", "channels": ["push", "sms"],
       "template_name": "welcome", "scheduled_at": "2026-12-12T09:00:00Z",
       "fallback_to_sms": true}'
```

- `channels` takes `push`, `sms`, and `in_app`. `push` fans out to every active device; `sms` uses the subscriber phone number.
- noti uses the active provider with the lowest `priority`. A retryable failure retries the delivery, up to 5 attempts.
- `fallback_to_sms` adds an SMS delivery after a push delivery fails for good.
- `scheduled_at` holds the send. `Idempotency-Key` returns the first result on a repeat.
- A template serves the channel it declares: `push`, `sms`, or `*`. In-app content comes from the request.

`GET /api/v1/notifications/{id}` returns the status and one row per delivery. When every delivery reaches a terminal state, the notification is `completed` if one succeeded, or `failed` if none did.

Broadcasts send to every active subscriber. A topic send reaches the members of one topic.

## In-app channel

Mint a session on your server, then hand the token pair to the page. [`noti-client`](./packages/client-web) stores it, refreshes it once on expiry, and reads the feed.

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/in-app/sessions \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"subscriber_external_id": "user_123"}'
```

The response holds `ns_sat_…` and `ns_srt_…` tokens. `NOTI_SAT_SECRET` signs them, so keep it stable.

## SDKs

| Package | Install | Use |
| --- | --- | --- |
| [`noti-sdk`](./packages/sdk-ts) | `npm install noti-sdk` | Server-side TypeScript |
| [`noti-client`](./packages/client-web) | `npm install noti-client` | Browser and in-app client |
| [`noti-sdk`](./packages/sdk-python) | `pip install noti-sdk` | Server-side Python |

## Control plane

```bash
noti admin create --name laptop --scope full
noti admin list
noti admin revoke --prefix ns_admin_XXXX
```

Open `/admin` and sign in with the key. The server sets an HTTP-only cookie and a CSRF token. Scripts send the key as `Authorization: Bearer ns_admin_…`.

Scopes: `read` browses, `send` adds sends, previews, and test sends, and `full` adds every mutation. Admin keys never work on the runtime API, and project keys never work on the admin API. `noti admin create` is the break-glass path.

The UI manages projects, providers, templates with live preview, topics, keys, sends, activity, and health.

## Configuration

The server reads configuration from the environment. Secret values stay there; the database keeps only their variable names.

| Variable | Default | Meaning |
| --- | --- | --- |
| `NOTI_DATABASE_URL` | required | Postgres URL |
| `NOTI_SAT_SECRET` | required | Signs in-app session tokens |
| `NOTI_HTTP_ADDR` | `:8080` | Listen address |
| `NOTI_ENV` | `production` | `dev` sends the admin cookie over plain HTTP |
| `NOTI_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`; JSON to stdout |
| `NOTI_RATE_SEND_PER_MIN` | `600` | Sends per API key per minute |
| `NOTI_RATE_MINT_PER_MIN` | `10` | Session mints per IP per minute |
| `NOTI_RATE_REFRESH_PER_MIN` | `30` | Session refreshes per IP per minute |
| `NOTI_RATE_FEED_PER_MIN` | `100` | Feed reads per IP per minute |
| `NOTI_IN_APP_ARCHIVE_DAYS` | `30` | Age at which an in-app message without `expires_at` archives |

`noti doctor` checks the live configuration, the database, migrations, and provider secrets.

## noti.yaml

`noti apply -f noti.yaml` creates or updates the projects and providers in the file and leaves other rows alone. `--dry-run` prints the plan.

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

`config` holds non-secret settings. `secrets` maps each logical name to the environment variable that holds the value. Quote braced references.

| Type | Channel | `config` | `secrets` |
| --- | --- | --- | --- |
| `expo` | push | `endpoint`, `use_fcm_v1` | `access_token` (optional) |
| `fcm` | push | `project_id`, `client_email`, `token_uri` | `private_key` |
| `apns` | push | `team_id`, `key_id`, `bundle_id`, `use_sandbox` | `auth_key` |
| `arkesel` | sms | `sender_id`, `sandbox` | `api_key` |
| `hubtel` | sms | `sender_id` | `client_id`, `client_secret` |

`noti init` writes a starter file with an Expo provider stub. A file with `templates:` or `topics:` keys is rejected.

## Templates and topics

```bash
noti template push --project my-app --file welcome.yaml
noti topic create --project my-app --name Announcements
```

```yaml
name: welcome
channel: "*"
content:
  title: Welcome
  body: "Hello {{user.name}}"
variables:
  user:
    name: "there"
```

`channel` is `push`, `sms`, or `*`. `content` takes `title`, `body`, `image_url`, and `data_payload`. `variables` holds per-key defaults that a send overrides. Changed content creates a new version. An identical push is unchanged.

## CLI

`noti --help` lists every command, and `noti <command> --help` lists its flags.

- `migrate`, `serve`, `init`, `status`, `doctor`, `apply`
- `project create|list`
- `provider add|list|test`, with `--secret LOGICAL=ENVVAR` repeated per secret
- `key create|list|revoke` for project keys, `ns_live_…`
- `template push|list`
- `topic create|list`
- `admin create|list|revoke` for admin keys, `ns_admin_…`

Raw keys print once. The database keeps a hash and a prefix.

## API

[`packages/openapi.yaml`](./packages/openapi.yaml) is the contract, also served at `GET /openapi.json`.

- Project key: `/api/v1/subscribers`, `/notifications`, `/devices`, `/topics`, `/broadcasts`
- Session token: `/api/v1/in-app`, `/sessions`, `/topics`
- Admin key: `/api/v1/admin/...`
- Health: `/healthz`, `/readyz`

Errors use `application/problem+json` with a stable `code`.

## Development

Go is pinned in `server/go.mod`. Dependencies are vendored, so Docker builds need no network. After a `go.mod` change, run `go mod tidy && go mod vendor`.

```bash
cd server && go build -mod=vendor ./... && go vet ./...
NOTI_TEST_DATABASE_URL="postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable" go test -race ./...
pnpm install && pnpm typecheck
pnpm --filter noti-sdk test && pnpm --filter noti-client test && pnpm --filter control-plane test
pnpm test:e2e
```

Integration tests create their own databases, so the URL needs create rights. `pnpm test:e2e` needs Docker and Chrome.

For UI work, run `pnpm --filter control-plane dev`; Vite proxies `/api` to `:8080`. A binary embeds `server/internal/adminui/dist`, so build the UI and copy it there first. Without it, `/admin` answers `503`.

## License

MIT — see [LICENSE](./LICENSE).
