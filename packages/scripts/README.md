# Scripts

## Cross-language E2E harness

Run from the repository root:

```sh
pnpm test:e2e
```

This is the entry point for `packages/scripts/e2e-sdk.mjs`; it can also be run directly with `node packages/scripts/e2e-sdk.mjs`.

The harness builds `@noti/sdk`, `@noti/client`, and the Go `noti` binary, starts an ephemeral Postgres container, runs `migrate`, `init`, and `apply`, boots `serve`, and checks the live OpenAPI document against the pinned `packages/openapi.yaml`. It then drives the server SDK (subscriber upsert, device registration, in-app send with template rendering, delivery polling, session mint) and the web client (feed, unread count, mark-read, topic subscribe/unsubscribe, token refresh rotation, and rejection of the rotated-out refresh token) against the real server. The server is stopped, the container removed, and temporary files deleted at the end of every run, pass or fail.

Environment knobs:

- `NOTI_E2E_PG_PORT` — fixed host port for the ephemeral Postgres container instead of a free ephemeral port.
- `NOTI_E2E_HTTP_PORT` — fixed host port for the `noti serve` HTTP API instead of a free ephemeral port.
