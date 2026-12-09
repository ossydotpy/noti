# @noti/sdk

TypeScript server SDK for the noti API. Not yet published; npm scope @noti registration is a launch task. The runnable example snippet in `examples/snippet.ts` is covered by `pnpm --filter @noti/sdk typecheck`, whose `tsconfig.json` includes the `examples` folder.

## Install and construct

```ts
import { Noti } from "@noti/sdk";

const noti = new Noti({
  apiKey: "ns_live_...",
  baseUrl: "https://api.example.test",
});
```

`baseUrl` trailing slashes are trimmed. Every request sends `Authorization: Bearer <apiKey>`. The key is never included in thrown errors.

Optional constructor fields: `maxRetries` (default `2` additional attempts), a custom `fetch`, and an injected `sleep(ms)` used between retries.

## Subscribers

```ts
const subscriber = await noti.subscribers.upsert({
  externalId: "user_123",
  firstName: "Ada",
  email: null,
});
```

Explicit `null` values are sent and clear nullable fields. Omitted (`undefined`) fields are left out of the request body. `timezone` and `locale` do not accept `null`.

```ts
const page = await noti.subscribers.list({ limit: 25 });
const detail = await noti.subscribers.get(subscriber.id);
```

`list` returns `{ data, nextCursor }`, with `nextCursor` set to `null` when there is no next page. `detail.devices` is always an array.

## Devices

```ts
const device = await noti.devices.register({
  subscriberExternalId: "user_123",
  platform: "ios",
  pushToken: "push-token-1",
});

await noti.devices.delete(device.id);
```

## Send a notification

```ts
const notification = await noti.notifications.send({
  subscriberExternalId: "user_123",
  channels: ["push", "in_app"],
  content: { title: "Hi", body: "Hello", imageUrl: null },
  idempotencyKey: "send-key-1",
});

const fetched = await noti.notifications.get(notification.id);
```

Exactly one of `content`, `templateId`, or `templateName` is accepted per call, enforced by the `SendInput` type. `idempotencyKey` is sent as an `Idempotency-Key` header, never in the body.

## Topics

```ts
const topicResult = await noti.topics.send({
  slug: "news",
  channels: ["push"],
  content: { title: "News", body: "Hello subscribers" },
});
```

The slug is URL-encoded into the path. The result is `{ topicSlug, channels, subscriberCount, notificationIds }`.

## Broadcasts

```ts
const broadcast = await noti.broadcasts.create({
  channels: ["in_app"],
  content: { title: "Announcement", body: "Hello everyone" },
});
```

A broadcast alerts every active, non-archived subscriber in the project who is reachable on a requested channel (an active device for `push`, a phone number for `sms`). Creation returns immediately with a `pending` broadcast; fan-out runs in batches in the background, and `noti.broadcasts.get(broadcast.id)` reports progress via `status`, `subscriberCount` (eligible at fan-out start), and `notificationsCreated`. `noti.broadcasts.cancel(id)` stops further fan-out; already-created notifications still deliver. An idempotent replay returns the original creation response — poll `get` for current status. The same content/template rules as `notifications.send` apply.

## In-app sessions

```ts
const session = await noti.inApp.createSession({
  subscriberExternalId: "user_123",
});

await noti.inApp.revokeSession({
  subscriberExternalId: "user_123",
});
```

## Errors

All failures throw `NotiError` with `status`, `code`, `title`, `detail`, and optional `fields` and `problem` properties. The error `message` is the `detail`.

```ts
import { NotiError } from "@noti/sdk";

try {
  await noti.subscribers.upsert({ externalId: "user_123" });
} catch (error) {
  if (error instanceof NotiError) {
    if (error.fields !== undefined) {
      console.log(error.fields);
    } else if (error.code === "network_error") {
      console.log(error.detail, error.cause);
    } else {
      console.log(error.status, error.code, error.detail);
    }
  } else {
    throw error;
  }
}
```

Branch on `error.code` and `error.fields` for validation problems, `http_<status>` for non-JSON HTTP errors, and `network_error` for transport failures, where `error.cause` holds the original thrown value.

## Retries and idempotency

Retries use exponential backoff with jitter: `min(2000, 100 * 2^n) + 0..100ms`, honouring an integer `Retry-After` header when present. Only network failures, HTTP `429`, and HTTP `5xx` responses are retryable.

- All `GET` requests are retried, up to `maxRetries` additional attempts.
- `notifications.send` and `topics.send` are retried only when an `idempotencyKey` is supplied. Supplying a stable key makes a retried send safe against duplicates.
- Everything else is never retried, including subscriber upserts, device registration and deletion, and both session operations. Token minting is never retried, because a repeated mint would issue a second token pair.
