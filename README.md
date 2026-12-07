# noti

noti is a headless notification service — push, SMS, and in-app messages driven from your own backend. It ships as a single Go binary plus Postgres, a `noti` CLI for operating it, a server-side TypeScript SDK (`@noti/sdk`), and a browser/in-app TypeScript client (`@noti/client`). Tenancy is project-scoped: each project has its own subscribers, devices, providers, templates, topics, and API keys. There are no human accounts and no dashboard — everything is managed through the API and the CLI.

## Architecture

```
              ┌──────────────────────────────────────────────┐
              │  noti server (one Go binary)                 │
              │  chi router · Huma v2 API · River job queue  │
              │                                              │
  API clients ┼─▶ HTTP API ──▶ Postgres (system of record)  │
  + CLI       │        │                                     │
              │        └─▶ River jobs ──▶ bundled providers: │
              │             Push   Expo · FCM · APNs         │
              │             SMS    Arkesel · Hubtel          │
              │             In-app channel (no provider)     │
              └──────────────────────────────────────────────┘
```

- **Server** — Go service in `server/`: chi HTTP router crossing to Huma v2 for the typed API, River jobs (on Postgres) for fanout, scheduled sends, and delivery, and the bundled provider implementations listed above.
- **CLI** — the same binary (`noti serve`, `noti migrate`, `noti init`, `noti apply`, plus `project`, `key`, `provider`, `template`, and `topic` resource commands, `status`, and `doctor`) manages everything through the database and a declarative `noti.yaml` file. `serve` does not run migrations; `migrate` and `init` do.
- **SDKs** — [`@noti/sdk`](./packages/sdk-ts/README.md) for server-side TypeScript (API-key auth) and `@noti/client` for browser and in-app use (subscriber access tokens, token storage, automatic refresh). See the API contract section below for links.

## Quickstart

Requires Docker with Compose. The server is configured by environment variables, and `NOTI_SAT_SECRET` is required outside dev mode, so export it first:

```bash
export NOTI_SAT_SECRET="$(openssl rand -hex 32)"   # any long random value; keep it stable

# 1. Apply migrations (serve never auto-migrates)
docker compose run --rm server migrate

# 2. Start Postgres + server
docker compose up -d

# 3. Check liveness and readiness
curl -f http://127.0.0.1:8080/healthz
curl -f http://127.0.0.1:8080/readyz

# 4. Create the first project and API key (key is printed exactly once)
docker compose run --rm server init --project-slug my-app --project-name "My App"
```

Two things to know about step 4 in Compose: the key is printed once and never stored in recoverable form, so copy it immediately; and the starter `noti.yaml` that `init` writes lands inside the container's filesystem, not on your host.

To manage files on your host instead, build the CLI locally and point it at the Compose database (Postgres is published on port 5432):

```bash
cd server && go build -mod=vendor -o noti ./cmd/noti && cd ..

export NOTI_DATABASE_URL="postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable"

./server/noti init --project-slug my-app --project-name "My App"   # writes ./noti.yaml here, prints the key once
./server/noti apply -f noti.yaml
```

Use the Compose path for running the service and the local binary path for managing declarative files and one-off commands (`status`, `doctor`, `key`, `provider`, …).

## Send a notification

Create a subscriber, then send on the `in_app` channel — it needs no provider configured:

```bash
export NOTI_API_KEY="ns_live_..."   # the key printed by init

curl -s -X POST http://127.0.0.1:8080/api/v1/subscribers \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"external_id": "user_123", "first_name": "Ada"}'

curl -s -X POST http://127.0.0.1:8080/api/v1/notifications/send \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{
    "subscriber_external_id": "user_123",
    "channels": ["in_app"],
    "content": {"title": "Hello", "body": "Your first noti message"}
  }'
```

The same call with the server SDK:

```ts
import { Noti } from "@noti/sdk";

const noti = new Noti({ apiKey: process.env.NOTI_API_KEY!, baseUrl: "http://127.0.0.1:8080" });

await noti.notifications.send({
  subscriberExternalId: "user_123",
  channels: ["in_app"],
  content: { title: "Hello", body: "Your first noti message" },
  inApp: { category: "info" },
});
```

Exactly one of `content`, `templateId`, or `templateName` is accepted per send; `inApp` overrides require the `in_app` channel.

## noti.yaml

`noti apply -f noti.yaml` reconciles projects, providers, templates, and topics with the database. Provider `secrets` entries are environment-variable **names only** — either a bare name or a braced reference — and the name (never the value) is what is stored:

```yaml
projects:
  - slug: my-app
    name: My App
    providers:
      - type: expo
        name: production
        priority: 0
        config: {}
        secrets:
          access_token: "${EXPO_ACCESS_TOKEN}"
      - type: arkesel
        name: primary
        priority: 1
        config:
          sender_id: MyApp
        secrets:
          api_key: "${ARKESEL_API_KEY}"
    templates:
      - name: welcome
        channel: "*"
        content:
          title: Welcome
          body: Hello
    topics:
      - name: Announcements
        slug: announcements
```

Quote braced references in flow maps (for example `secrets: {access_token: "${EXPO_ACCESS_TOKEN}"}`): flow plain scalars cannot contain braces, so an unquoted `${VAR}` inside a flow map will not parse as you intend. Prefer block style, as shown above, wherever you use `${VAR}` references. The referenced env vars must be set wherever `apply` and `serve` run; their values never enter `noti.yaml` or the database.

## Configuration

| Variable | Required | Default | Notes |
| --- | --- | --- | --- |
| `NOTI_DATABASE_URL` | yes | — | Postgres connection string, e.g. `postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable`. |
| `NOTI_SAT_SECRET` | yes, outside dev | — | Signing secret for subscriber access tokens (SATs). |
| `NOTI_HTTP_ADDR` | no | `:8080` | Listen address. |
| `NOTI_ENV` | no | `production` | Set to `dev` to relax the `NOTI_SAT_SECRET` requirement for local work. |
| `NOTI_RATE_MINT_PER_MIN` | no | `10` | Session-mint rate limit per minute. |
| `NOTI_RATE_REFRESH_PER_MIN` | no | `30` | Token-refresh rate limit per minute. |
| `NOTI_RATE_FEED_PER_MIN` | no | `100` | In-app feed rate limit per minute. |
| `NOTI_RATE_SEND_PER_MIN` | no | `600` | Notification-send rate limit per minute. |
| `NOTI_IN_APP_ARCHIVE_DAYS` | no | `30` | Days before expired in-app items are archived. |

## API contract

The pinned specification lives at [`packages/openapi.yaml`](./packages/openapi.yaml). A running server also serves the live spec as JSON at `GET /openapi.json` and an interactive reference page at `/docs`. SDK documentation: [`packages/sdk-ts/README.md`](./packages/sdk-ts/README.md) for `@noti/sdk`, and the `@noti/client` package README for the browser/in-app client.

## Development

The Go module pins Go `1.26.11` (see `server/go.mod`); with a local Go 1.24 or newer, the toolchain downloads the pinned version automatically. The Docker build is network-independent because dependencies are vendored — after any `go.mod` change, run `go mod tidy && go mod vendor` together so `vendor/` stays in sync.

```bash
# Go server (from server/)
go build -mod=vendor ./...
go vet ./...
go test ./...

# Integration tests run against a real Postgres (ephemeral; see the test helpers)
NOTI_TEST_DATABASE_URL="postgres://noti:noti@127.0.0.1:5434/noti?sslmode=disable" go test ./tests/integration/

# Regenerate the store after editing queries or migrations
sqlc generate

# TypeScript packages (from the repo root, via pnpm)
pnpm --filter @noti/sdk test
pnpm --filter @noti/client test
pnpm test:e2e
pnpm openapi:fetch        # refreshes packages/openapi.yaml from NOTI_BASE_URL (default http://127.0.0.1:8080)
```

## Self-host notes

- **Secrets stay out of the database.** Provider rows store the provider type, its non-secret config, and the *names* of environment variables holding secret values. Values come from the process environment (or a file-mounted environment) of the running server and are never written to Postgres or to `noti.yaml`.
- **SAT trade-off.** Subscriber access tokens are signed and valid for up to 1 hour. Revoking a subscriber's sessions rotates their refresh tokens but does not invalidate outstanding SATs before they expire — there is no token denylist to check.
- **The whole deployment is one binary plus Postgres.** `docker compose up -d` after setting `NOTI_SAT_SECRET` and running `migrate` once is the full production shape; jobs run in-process via River on the same database.
- **Rate limiting is in-process per replica.** The per-minute limits above are enforced by each server process independently, so effective limits scale with replica count. This is a known v1 limitation.

## License

MIT — see [LICENSE](./LICENSE).
