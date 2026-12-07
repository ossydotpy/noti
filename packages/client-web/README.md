# @noti/client

Browser and in-app client SDK for noti. It talks to the subscriber-facing in-app API with a subscriber access token (SAT), keeps the access/refresh token pair in pluggable storage, and refreshes the pair automatically once when the server reports an expired access token.

This package never imports `@noti/sdk`. The session pair always reaches the client from your own server, as described below.

## Status

Not published. Scope registration for `@noti` is a launch task; publishing is not done as part of this step.

## Construction flows

There are three ways tokens enter the client. The constructor never requires tokens.

### 1. `NotiClient.create` with pre-seeded storage

Use this when your server has already handed the pair to the page or app and the pair is already in storage (for example `LocalStorageTokenStorage` keys written by an earlier visit).

```ts
import { LocalStorageTokenStorage, NotiClient } from '@noti/client'

const client = await NotiClient.create({
  baseUrl: 'https://api.example.test',
  storage: new LocalStorageTokenStorage(),
})
```

`create` constructs the client and awaits `restore()`.

### 2. Constructor plus `restore()`

```ts
import { MemoryTokenStorage, NotiClient } from '@noti/client'

const client = new NotiClient({
  baseUrl: 'https://api.example.test',
  storage: new MemoryTokenStorage(),
})
await client.restore()
```

`restore()` loads the stored pair into memory. It performs no network calls. With empty storage the in-memory access token stays `null`, and authenticated calls fail locally with `invalid_token` without touching the network.

### 3. `setTokens` for a server handoff

On your server, mint a session with the server SDK and hand the resulting pair to your client code over your own channel (for example embedded in the page response or returned from your own endpoint). This snippet is documentation only; the client package does not import the server SDK:

```ts
// Server-side only. Never run this in the browser.
const session = await serverNoti.createSession({
  subscriberExternalId: 'user_123',
})

// Client-side, using the pair your server handed over:
await client.setTokens({
  accessToken: session.accessToken,
  refreshToken: session.refreshToken,
})
```

`setTokens(pair)` awaits `storage.save(pair)` first and only then updates the in-memory tokens, so a storage failure leaves the previous in-memory state untouched.

`client.accessToken` exposes the current in-memory SAT (or `null`) for diagnostics and debugging embeds. Treat it as a secret: it is the live credential.

## Token storage

```ts
import {
  LocalStorageTokenStorage,
  MemoryTokenStorage,
} from '@noti/client'

const memory = new MemoryTokenStorage()
const persistent = new LocalStorageTokenStorage()
```

- `MemoryTokenStorage` keeps the pair in a private field. `load()` returns a copy, so callers cannot mutate stored state.
- `LocalStorageTokenStorage` optionally takes any Storage-like object (`getItem`/`setItem`/`removeItem`). Without one it resolves `globalThis.localStorage` lazily on first use and throws `Error('localStorage is not available')` if that is absent. It writes exactly the keys `noti.accessToken` and `noti.refreshToken`, `load()` returns a pair only when both keys are present, and `clear()` removes both keys.

Any object with `load(): Promise<StoredTokens | null>`, `save(pair): Promise<void>`, and `clear(): Promise<void>` can be passed as `storage`.

## Feed, unread count, and mark-read

```ts
const page = await client.inApp.feed.list({ limit: 20, read: false })
for (const item of page.data) {
  console.log(item.title, item.notificationId, item.data)
  if (item.readAt === null) {
    await client.inApp.markRead(item.id)
  }
}
const nextPage = await client.inApp.feed.list({ cursor: page.nextCursor ?? undefined })
const unread = await client.inApp.unreadCount()
```

`feed.list({ cursor?, limit?, read? })` serializes `read` as `'true'`/`'false'` only when defined, and omits undefined parameters. Items are mapped to camelCase: the wire `notification` field becomes `notificationId`, and `action_url`, `image_url`, `seen_at`, `read_at`, `archived_at`, and `expires_at` become `actionUrl`, `imageUrl`, `seenAt`, `readAt`, `archivedAt`, and `expiresAt`.

## Topics

```ts
const topics = await client.topics.list({ limit: 50 })
const subscription = await client.topics.subscribe('announcements')
console.log(subscription.alreadySubscribed)
await client.topics.unsubscribe('announcements')
```

`subscribe` maps HTTP 201 to `{ alreadySubscribed: false }` and HTTP 200 to `{ alreadySubscribed: true }`. It sends an empty JSON object body (`'{}'` with `Content-Type: application/json`). The server handler declares its body as an optional pointer and defaults the source when the body is absent, so an empty-object body works for both body-tolerant and body-expecting interpretations of the endpoint. `unsubscribe` sends no body.

## Refresh semantics

Authenticated requests carry `Authorization: Bearer <SAT>`.

- With no access token in memory, a request fails locally with `NotiError` status 401, code `invalid_token`, detail `no access token available`, and zero network calls.
- When the server answers with problem code `token_expired`, the client calls `refresh()` exactly once. Refresh posts `{ refresh_token }` to `/api/v1/in-app/sessions/refresh` with no authorization header. On success the new pair is awaited through `storage.save` before memory is updated and before the original request is retried once with the new SAT. The retry's result is final: a second `token_expired` is thrown as-is and never triggers another refresh within the same call.
- If that refresh fails, the refresh error is thrown (not the original `token_expired`), and storage and memory keep the old pair.
- Problem code `invalid_token` or any other code is thrown immediately with no refresh attempt.
- Public `refresh()` returns the new `StoredTokens` pair, persists it before updating memory, and leaves storage and memory untouched on failure. With no stored refresh token it fails locally with code `invalid_token` and detail `no refresh token stored`, without network calls.

Known limitation: concurrent refresh de-duplication is not implemented. Two requests that both see `token_expired` while no refresh is in flight may race; the server rotates refresh tokens atomically, so the losing refresh fails with `invalid_token`. Serialize token-sensitive calls in your app if this matters to you.

Retries beyond the single refresh-and-retry described above are deliberately absent in v1. Transient failures surface to the caller; transport-level retry is the application's choice.

## Errors

All failures throw the local `NotiError` with `status`, `code`, `title`, `detail`, optional `fields`, the raw `problem` object when the server sent one, and `cause` for network failures. `error.message` equals `error.detail`. Non-JSON error responses map to code `http_<status>`; network throws map to code `network_error` with the original error as `cause`. Tokens never appear in error messages.

Branch on `error.code`:

```ts
import { NotiError } from '@noti/client'

try {
  await client.topics.unsubscribe('announcements')
} catch (error) {
  if (error instanceof NotiError && error.code === 'not_subscribed') {
    // Already unsubscribed; nothing to do.
  } else if (error instanceof NotiError && error.code === 'token_expired') {
    await client.refresh()
  } else {
    throw error
  }
}
```

## Examples and tests

`examples/getting-started.ts` is a runnable-shape snippet covering construction, `setTokens`, feed/topics calls, and error branching. It is typechecked by `tsconfig.test.json`: the `typecheck` script checks both `tsconfig.json` and `tsconfig.test.json`, and the `test` script builds the test project (source, tests, and examples) into `dist-test/` before running `node --test` over the compiled tests. The example functions are exported and never executed by the suite.

Tests are fully offline: a scripted fake `fetch` queue, in-memory storage, and a fake Storage-like object cover token restore, storage keys, field mapping, refresh-once ordering (the refreshed pair is asserted saved before the retry fires), error mapping, and token hygiene.
