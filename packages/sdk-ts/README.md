# noti-sdk

TypeScript server SDK for the noti API. Node 18 and later.

```bash
npm install noti-sdk
```

## Construct

```ts
import { Noti } from "noti-sdk";

const noti = new Noti({
  apiKey: "ns_live_...",
  baseUrl: "https://api.example.test",
});
```

Optional fields: `maxRetries` (default `2` additional attempts), `fetch`, and `sleep(ms)` between retries. The key never appears in a thrown error.

## Subscribers

```ts
const subscriber = await noti.subscribers.upsert({
  externalId: "user_123",
  firstName: "Ada",
  email: null,
});
```

`null` sends JSON `null` and clears the field. `undefined` omits the field. `timezone` and `locale` accept a string only.

```ts
const page = await noti.subscribers.list({ limit: 25 });
const detail = await noti.subscribers.get(subscriber.id);
```

`list` returns `{ data, nextCursor }`. `nextCursor` is `null` on the last page. `detail.devices` is always an array.

## Devices

```ts
const device = await noti.devices.register({
  subscriberExternalId: "user_123",
  platform: "ios",
  pushToken: "push-token-1",
});

await noti.devices.delete(device.id);
```

## Notifications

```ts
const notification = await noti.notifications.send({
  subscriberExternalId: "user_123",
  channels: ["push", "in_app"],
  content: { title: "Hi", body: "Hello" },
  scheduledAt: "2026-12-12T09:00:00Z",
  idempotencyKey: "send-key-1",
});

const detail = await noti.notifications.get(notification.id);
```

Pass one of `content`, `templateId`, or `templateName`. The `SendInput` type enforces it. Other fields: `priority`, `fallbackToSms`, `scheduledAt`, `templateVariables`, `inApp`, and `idempotencyKey`.

`idempotencyKey` becomes the `Idempotency-Key` header and stays out of the body.

## Topics

```ts
const result = await noti.topics.send({
  slug: "news",
  channels: ["push"],
  content: { title: "News", body: "Hello subscribers" },
});
```

The slug is URL-encoded into the path. The result holds `topicSlug`, `channels`, `subscriberCount`, and `notificationIds`.

## Broadcasts

```ts
const broadcast = await noti.broadcasts.create({
  channels: ["in_app"],
  content: { title: "Announcement", body: "Hello everyone" },
});

await noti.broadcasts.list({ limit: 10 });
await noti.broadcasts.get(broadcast.id);
await noti.broadcasts.cancel(broadcast.id);
```

A broadcast reaches every active subscriber. `push` needs an active device and `sms` needs a phone number. Creation returns `pending`, and fan-out runs in the background. `get` reports `status`, `subscriberCount`, and `notificationsCreated`. `cancel` stops further fan-out; earlier notifications still deliver.

## In-app sessions

```ts
const session = await noti.inApp.createSession({
  subscriberExternalId: "user_123",
});

await noti.inApp.revokeSession({ subscriberExternalId: "user_123" });
```

Hand the token pair to the browser and pass it to [`noti-client`](../client-web).

## Errors

Every failure throws `NotiError` with `status`, `code`, `title`, `detail`, and optional `fields` and `problem`. `message` equals `detail`. Validation errors carry `fields`. Transport errors carry `cause`.

```ts
import { NotiError } from "noti-sdk";

try {
  await noti.subscribers.upsert({ externalId: "user_123" });
} catch (error) {
  if (!(error instanceof NotiError)) {
    throw error;
  }
  if (error.fields !== undefined) {
    console.log(error.fields);
  } else if (error.code === "network_error") {
    console.log(error.detail, error.cause);
  } else {
    console.log(error.status, error.code, error.detail);
  }
}
```

`code` holds the server problem code, `http_<status>` for a non-JSON error, or `network_error` for a transport failure.

## Retries

Backoff is exponential with jitter: `min(2000, 100 * 2^n) + 0..100ms`. An integer `Retry-After` header wins. Only network failures, HTTP `429`, and HTTP `5xx` retry.

| Call | Retried |
| --- | --- |
| `GET` requests | Up to `maxRetries` |
| `notifications.send`, `topics.send`, `broadcasts.create` | Only with `idempotencyKey` |
| Everything else | No |

Without a key the SDK makes one attempt and surfaces the error. Both session calls run once, because a repeated mint would issue a second token pair.
