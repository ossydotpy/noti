# noti-sdk

Python server SDK for the noti API. Python 3.10 and later.

```bash
pip install noti-sdk
```

## Construct

```python
from noti import Noti

with Noti("ns_live_...", "https://api.example.test") as noti:
    ...
```

`close()` and the context manager release the HTTP client. Optional fields: `max_retries` (default `2` additional attempts), `timeout` in seconds (default `10.0`), `transport`, and `sleep(seconds)` between retries. The key stays out of a thrown error and out of the client `repr`.

## Subscribers

```python
subscriber = noti.subscribers.upsert(
    external_id="user_123",
    first_name="Ada",
    email=None,
)
```

`None` sends JSON `null` and clears the field. An omitted field stays out of the body.

```python
page = noti.subscribers.list(limit=25)
detail = noti.subscribers.get(subscriber.id)
```

`list` returns a `PaginatedList` with `data` and `next_cursor`. `next_cursor` is `None` on the last page. `detail.devices` is always a list.

## Devices

```python
device = noti.devices.register(
    platform="ios",
    push_token="push-token-1",
    subscriber_external_id="user_123",
)

noti.devices.delete(device.id)
```

## Notifications

```python
from noti import NotificationContent

notification = noti.notifications.send(
    subscriber_external_id="user_123",
    channels=["push", "in_app"],
    content=NotificationContent(title="Hi", body="Hello"),
    scheduled_at="2026-12-12T09:00:00Z",
    idempotency_key="send-key-1",
)

detail = noti.notifications.get(notification.id)
```

Pass one of `content`, `template_id`, or `template_name` per call. Other fields: `priority`, `fallback_to_sms`, `scheduled_at`, `template_variables`, `in_app`, and `idempotency_key`.

`NotificationContent` leaves a field out of the body until you set it, and `image_url=None` sends JSON `null`. `idempotency_key` becomes the `Idempotency-Key` header and stays out of the body.

## Topics

```python
topic_result = noti.topics.send(
    slug="news",
    channels=["push"],
    content=NotificationContent(title="News", body="Hello subscribers"),
)
```

The slug is URL-encoded into the path. The result holds `topic_slug`, `channels`, `subscriber_count`, and `notification_ids`.

## Broadcasts

```python
broadcast = noti.broadcasts.create(
    channels=["in_app"],
    content=NotificationContent(title="Announcement", body="Hello everyone"),
)

noti.broadcasts.list(limit=10)
noti.broadcasts.get(broadcast.id)
noti.broadcasts.cancel(broadcast.id)
```

A broadcast reaches every active subscriber. `push` needs an active device and `sms` needs a phone number. Creation returns `pending`, and fan-out runs in the background. `get` reports `status`, `subscriber_count`, and `notifications_created`. `cancel` stops further fan-out; earlier notifications still deliver.

## In-app sessions

```python
session = noti.in_app.create_session(subscriber_external_id="user_123")
noti.in_app.revoke_session(subscriber_external_id="user_123")
```

Hand `session.access_token` and `session.refresh_token` to [`noti-client`](../packages/client-web) in the browser.

## Errors

Every failure raises `NotiError` with `status`, `code`, `title`, `detail`, plus `fields` and `problem` that hold `None` when the server sent none. `str(error)` carries the code, the status, and the detail.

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

`code` holds the server problem code, `http_<status>` for a non-JSON error, or `network_error` for a transport failure. The original httpx error sits in `error.__cause__`.

## Retries

Backoff is exponential with jitter: `min(2.0, 0.1 * 2^n) + uniform(0, 0.1)` seconds. An integer `Retry-After` header wins. Only network failures, HTTP `429`, and HTTP `5xx` retry.

| Call | Retried |
| --- | --- |
| `GET` requests | Up to `max_retries` |
| `notifications.send`, `topics.send`, `broadcasts.create` | Only with `idempotency_key` |
| Everything else | No |

Without a key the SDK makes one attempt and surfaces the error. Both session calls run once, because a repeated mint would issue a second token pair.

## Sync only

The client is synchronous and built on httpx. An async client is deferred work.
