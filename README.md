# noti

Headless notification service — push, SMS, and in-app — as one Go binary plus Postgres. Projects, API keys, providers, templates, and topics are managed through the API and the `noti` CLI (`noti.yaml`).

One instance serves many projects. Every project-scoped row references its parents through composite `(project_id, parent_id)` foreign keys, so the database rejects any row that names another project's parent.

Providers: Expo, FCM, APNs (push), Arkesel, Hubtel (SMS). TypeScript SDKs: [`@noti/sdk`](./packages/sdk-ts/README.md) (server), [`@noti/client`](./packages/client-web/README.md) (browser/in-app), [`noti-sdk`](./sdk-python/README.md) (Python server). API contract: [`packages/openapi.yaml`](./packages/openapi.yaml), also served live at `GET /openapi.json`.

## Quickstart

Requires Docker with Compose:

```bash
export NOTI_SAT_SECRET="$(openssl rand -hex 32)"   # signing secret; keep it stable

docker compose run --rm server migrate   # apply migrations first
docker compose up -d                     # Postgres + server on :8080
docker compose run --rm server init --project-slug my-app --project-name "My App"  # prints the API key once
```

For managing files on your host (`noti apply -f noti.yaml`, `status`, `doctor`, …), build the CLI locally instead: `cd server && go build -mod=vendor -o noti ./cmd/noti`, then set `NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable`.

Send a notification (the `in_app` channel works with zero provider setup):

```bash
export NOTI_API_KEY="ns_live_..."   # key printed by init

curl -s -X POST http://127.0.0.1:8080/api/v1/subscribers \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"external_id": "user_123", "first_name": "Ada"}'

curl -s -X POST http://127.0.0.1:8080/api/v1/notifications/send \
  -H "Authorization: Bearer $NOTI_API_KEY" -H "Content-Type: application/json" \
  -d '{"subscriber_external_id": "user_123", "channels": ["in_app"], "content": {"title": "Hello", "body": "Your first noti message"}}'
```

## Configuration

Server config is environment-only. Required: `NOTI_DATABASE_URL`, and `NOTI_SAT_SECRET` (outside `NOTI_ENV=dev`). Optional: `NOTI_HTTP_ADDR` (default `:8080`), `NOTI_RATE_*_PER_MIN` limits, `NOTI_IN_APP_ARCHIVE_DAYS` (default 30). Run `noti doctor` to validate the live configuration. Provider secret values live in the server process environment; the database and `noti.yaml` store only variable names.

## noti.yaml

`noti apply -f noti.yaml` reconciles projects, providers, templates, and topics:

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
    templates:
      - name: welcome
        channel: "*"
        content: {title: Welcome, body: Hello}
    topics:
      - {name: Announcements, slug: announcements}
```

Quote braced references (`"${VAR}"`); block style reads clearest. Referenced env vars are present wherever `apply` and `serve` run.

## Development

Go is pinned to 1.26.11 in `server/go.mod` (toolchain auto-downloads); vendored dependencies make Docker builds network-independent. After any `go.mod` change, run `go mod tidy && go mod vendor` together.

```bash
cd server && go build -mod=vendor ./... && go vet ./...
NOTI_TEST_DATABASE_URL="postgres://noti:noti@127.0.0.1:5434/noti?sslmode=disable" go test ./tests/integration/
pnpm --filter @noti/sdk test && pnpm --filter @noti/client test && pnpm test:e2e
```

## License

MIT — see [LICENSE](./LICENSE).
