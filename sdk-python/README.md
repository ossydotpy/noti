# noti-sdk

Python server SDK for the noti API. Not yet published; the PyPI name `noti-sdk` is verified free and reserved for the publish step only.

## Install and construct

During development, sync the project environment from `sdk-python/` with `uv sync`, or install the project into your environment with `pip install .` run from `sdk-python/`.

```python
from noti import Noti

with Noti("ns_live_...", "https://api.example.test") as noti:
    ...
```

`base_url` trailing slashes are trimmed. Every request sends `Authorization: Bearer <api_key>`. The key stays out of thrown errors and out of the client `repr`.

Optional constructor fields: `max_retries` (default `2` additional attempts), `timeout` in seconds (default `10.0`), a custom httpx `transport`, and an injected `sleep(seconds)` used between retries. `close()` and the context manager release the underlying HTTP client.

## Subscribers

```python
subscriber = noti.subscribers.upsert(
    external_id="user_123",
    first_name="Ada",
    email=None,
)
```

Omitting a field leaves it out of the request body. Passing `None` explicitly sends JSON `null` and clears nullable fields.

```python
page = noti.subscribers.list(limit=25)
detail = noti.subscribers.get(subscriber.id)
```

`list` returns a `PaginatedList` with `data` and `next_cursor`, with `next_cursor` set to `None` when there is no next page. `detail.devices` is always a list.

## Devices

```python
device = noti.devices.register(
    platform="ios",
    push_token="push-token-1",
    subscriber_external_id="user_123",
)

noti.devices.delete(device.id)
```

## Send a notification

```python
from noti import NotificationContent

notification = noti.notifications.send(
    subscriber_external_id="user_123",
    channels=["push", "in_app"],
    content=NotificationContent(title="Hi", body="Hello", image_url=None),
    idempotency_key="send-key-1",
)

fetched = noti.notifications.get(notification.id)
```

Pass exactly one of `content`, `template_id`, or `template_name` per call. `NotificationContent` fields are omitted from the wire body until set, and `image_url=None` sends an explicit `null`. `idempotency_key` is sent as an `Idempotency-Key` header, and the key stays out of the request body.

## Topics

```python
topic_result = noti.topics.send(
    slug="news",
    channels=["push"],
    content=NotificationContent(title="News", body="Hello subscribers"),
)
```

The slug is URL-encoded into the path. The result carries `topic_slug`, `channels`, `subscriber_count`, and `notification_ids`.

## Broadcasts

```python
broadcast = noti.broadcasts.create(
    channels=["in_app"],
    content=NotificationContent(title="Announcement", body="Hello everyone"),
)
```

A broadcast alerts every active, non-archived subscriber in the project who is reachable on a requested channel (an active device for `push`, a phone number for `sms`). Creation returns immediately with a `pending` broadcast; fan-out runs in batches in the background, and `noti.broadcasts.get(broadcast.id)` reports progress via `status`, `subscriber_count` (eligible at fan-out start), and `notifications_created`. `noti.broadcasts.cancel(broadcast_id)` stops further fan-out; already-created notifications still deliver. An idempotent replay returns the original creation response — poll `get` for current status. The same content/template rules as `notifications.send` apply.

## In-app sessions

```python
session = noti.in_app.create_session(subscriber_external_id="user_123")

noti.in_app.revoke_session(subscriber_external_id="user_123")
```

Hand the minted pair to the browser client over your own authenticated channel:

```ts
await client.setTokens({
  accessToken: session.access_token,
  refreshToken: session.refresh_token,
})
```

## Errors

All failures raise `NotiError` with `status`, `code`, `title`, `detail`, and `fields` and `problem` attributes holding `None` when the server sent none. `str(error)` carries the code, status, and detail.

```python
from noti import NotiError

try:
    noti.subscribers.upsert(external_id="user_123")
except NotiError as error:
    if error.fields is not None:
        print(error.fields)
    elif error.code == "network_error":
        print(error.detail, error.__cause__)
    else:
        print(error.status, error.code, error.detail)
```

Branch on `error.code` and `error.fields` for validation problems, `http_<status>` for non-JSON HTTP errors, and `network_error` for transport failures, where `error.__cause__` holds the original httpx error.

## Retries and idempotency

Retries use exponential backoff with jitter: `min(2.0, 0.1 * 2^n) + uniform(0, 0.1)` seconds, honouring an integer `Retry-After` header when present. Only network failures, HTTP `429`, and HTTP `5xx` responses are retryable.

- All `GET` requests are retried, up to `max_retries` additional attempts.
- `notifications.send` and `topics.send` are retried only when an `idempotency_key` is supplied. Supplying a stable key makes a retried send safe against duplicates.
- Everything else runs a single attempt, including subscriber upserts, device registration and deletion, and both session operations. Token minting runs exactly once per call, because a repeated mint would issue a second token pair.

## Sync only

The client is synchronous and built on httpx. An async client is deferred work.
