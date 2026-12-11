# noti-client

Browser and in-app client SDK for noti. It holds the subscriber token pair that your server mints, refreshes it once on expiry, and reads the in-app feed.

```bash
npm install noti-client
```

## Construct

```ts
import { LocalStorageTokenStorage, NotiClient } from 'noti-client'

const client = await NotiClient.create({
  baseUrl: 'https://api.example.test',
  storage: new LocalStorageTokenStorage(),
})
```

`create` builds the client and awaits `restore()`. Without `storage`, the client uses `MemoryTokenStorage`. The optional `fetch` field replaces the global fetch.

## Token pair

Your server mints the pair with `noti.inApp.createSession(...)` from [`noti-sdk`](../sdk-ts) and hands it to the page over your own channel. This package never imports the server SDK.

```ts
await client.setTokens({ accessToken, refreshToken })
```

`setTokens` saves to storage before it updates memory, so a storage failure keeps the old pair.

`restore()` loads the stored pair and makes no network calls. With empty storage, an authenticated call fails locally with `invalid_token`.

`client.accessToken` holds the live access token. Treat it as a secret.

## Storage

| Storage | Behaviour |
| --- | --- |
| `MemoryTokenStorage` | Holds the pair in memory. Lost on reload. |
| `LocalStorageTokenStorage` | Uses `localStorage`, or the `Storage` object you pass. Writes `noti.accessToken` and `noti.refreshToken`. |

You can pass any object with `load()`, `save(pair)`, and `clear()`.

## Feed

```ts
const page = await client.inApp.feed.list({ limit: 20, read: false })
for (const item of page.data) {
  console.log(item.title, item.notificationId, item.data)
  await client.inApp.markRead(item.id)
}

const nextPage = await client.inApp.feed.list({ cursor: page.nextCursor ?? undefined })
const unread = await client.inApp.unreadCount()
```

## Topics

```ts
const topics = await client.topics.list({ limit: 50 })

const first = await client.topics.subscribe('announcements')
const second = await client.topics.subscribe('announcements')

await client.topics.unsubscribe('announcements')
```

`subscribe` returns `{ alreadySubscribed: false }` on the first call, and `{ alreadySubscribed: true }` on a repeat.

## Refresh

Every authenticated call sends `Authorization: Bearer <access token>`.

- With no stored token, the call fails locally with `invalid_token` and sends no request.
- On the `token_expired` problem code, the client refreshes once, saves the new pair, and retries the call once. A second `token_expired` is final.
- Calls that see `token_expired` together share one refresh, and every retry uses the new token.
- A failed refresh throws the refresh error. Storage and memory keep the old pair.
- Any other code, `invalid_token` included, throws at once with no refresh.

`refresh()` returns the new pair. With no stored refresh token it fails locally with `invalid_token`.

Tokens never appear in an error message.

## Errors

Every failure throws `NotiError` with `status`, `code`, `title`, `detail`, optional `fields`, the raw `problem` when the server sent one, and `cause` for a transport failure. `message` equals `detail`.

```ts
import { NotiError } from 'noti-client'

try {
  await client.topics.unsubscribe('announcements')
} catch (error) {
  if (!(error instanceof NotiError)) {
    throw error
  }
  if (error.code !== 'not_subscribed') {
    throw error
  }
}
```

A non-JSON error response maps to `http_<status>`. A network throw maps to `network_error` with the original error as `cause`.

## Example

`examples/getting-started.ts` covers construction, `setTokens`, the feed, topics, and error branches. The package `typecheck` script compiles it.
