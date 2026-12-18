# noti

[![CI](https://github.com/ossydotpy/noti/actions/workflows/ci.yml/badge.svg)](https://github.com/ossydotpy/noti/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](./LICENSE)

Push, SMS, and in-app notifications for every project you build. One Go binary, one Postgres database.

## Why this exists

Every app you build needs notifications. So every app builds the same work again. Subscribers and devices tables, a retry loop, provider failover, a scheduler, a dedupe key, and a delivery log.

Hosted services do that for you, but they keep your user data, bill per message, and cannot run on your own server.

noti is that service, open source and self-hosted. Run one instance, point every project at it, and skip the rebuild.

## What you get

- Push, SMS, and in-app messages behind one API.
- Expo, FCM, and APNs for push; Arkesel and Hubtel for SMS.
- Retries, provider priority, scheduled sends, idempotency keys, and a delivery log.
- Templates with variables, topics, broadcasts, and an in-app feed with signed tokens.
- An admin UI, a CLI, and SDKs for TypeScript and Python.

River runs the jobs in Postgres, so one binary needs no extra service. Secrets stay in your environment, and each project keeps its own keys.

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

No Postgres yet? Create a Docker network and run a `postgres:16-alpine` container on it. Set the host in `NOTI_DATABASE_URL` to the container name, and add `--network noti-net` to each noti command.

Now send an in-app message. It needs no provider:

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

For push and SMS, add a provider to `noti.yaml` and run `noti apply`. See the [reference](./docs/reference.md#notiyaml).

## SDKs

| Package | Install | Use |
| --- | --- | --- |
| [`noti-sdk`](./packages/sdk-ts) | `npm install noti-sdk` | Server-side TypeScript |
| [`noti-client`](./packages/client-web) | `npm install noti-client` | Browser and in-app client |
| [`noti-sdk`](./packages/sdk-python) | `pip install noti-sdk` | Server-side Python |

## Admin UI

Open `/admin` to manage projects, providers, templates, topics, keys, sends, activity, and health. Create the first admin key with `noti admin create --name laptop --scope full`.

![The Activity tab: every message a project sent, with its channels and result](./docs/images/control-plane/activity.png)

| Send a message | Edit a template |
| --- | --- |
| ![Send tab with the live phone preview](./docs/images/control-plane/send.png) | ![A template with variables and default values](./docs/images/control-plane/template-edit.png) |

<details>
<summary>More screens</summary>

| Projects | Delivery services |
| --- | --- |
| ![Projects list](./docs/images/control-plane/projects.png) | ![Push and SMS providers for a project](./docs/images/control-plane/providers.png) |

| Messages | Topics |
| --- | --- |
| ![Saved message templates](./docs/images/control-plane/templates.png) | ![Topics people can subscribe to](./docs/images/control-plane/topics.png) |

| Sending keys | System status |
| --- | --- |
| ![Sending keys for a project](./docs/images/control-plane/sending-keys.png) | ![Instance health and setup checks](./docs/images/control-plane/system-status.png) |

</details>

The screenshots use demo data.

`noti doctor` checks the configuration, the database, migrations, and provider secrets.

## Documentation

- [docs/reference.md](./docs/reference.md) — concepts, sending, configuration, providers, templates, CLI, API, development
- [packages/openapi.yaml](./packages/openapi.yaml) — the API contract, also served at `GET /openapi.json`
- [.agents/skills/new-provider/SKILL.md](./.agents/skills/new-provider/SKILL.md) — add a push or SMS provider

## Contributing

The usual first contribution is a provider. Read the provider skill, copy the closest existing provider, and keep the result and error vocabulary the same. Record the provider type, config fields, and secret names in the OpenAPI contract before you write code.

Before a pull request, run:

```bash
pnpm check
pnpm test:e2e
```

## License

MIT — see [LICENSE](./LICENSE).
