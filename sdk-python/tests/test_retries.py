# a GET that fails with 500 then succeeds is retried once with a recorded sleep
# a GET that fails with 429 honours the Retry-After header through the injected sleep
# a GET that fails with 400 is not retried
# a GET network error is retried and then succeeds
# a send without an idempotency key is not retried on 500
# a send with an idempotency key is retried on 500 and sends the header on every attempt
# a topic send without an idempotency key is not retried on 500 and a topic send with a key is retried
# a session mint is not retried on 500
# exhausted retries throw the last error after 1 plus max_retries attempts
import httpx
import pytest

from noti import NotificationContent, NotiError
from conftest import body_of, json_response, notification_wire, server_problem, session_wire, subscriber_wire, text_response


def test_get_500_then_200_succeeds_with_recorded_sleep(harness):
    harness.queue(json_response(server_problem("boom"), status=500))
    harness.queue(json_response({"data": [subscriber_wire()], "next_cursor": "cur-2"}))
    page = harness.client().subscribers.list()
    assert page.next_cursor == "cur-2"
    assert page.data[0].id == "sub-1"
    assert len(harness.requests) == 2
    assert len(harness.sleeps.delays) == 1
    assert 0.1 <= harness.sleeps.delays[0] <= 0.2


def test_get_429_honours_retry_after_header(harness):
    harness.queue(json_response(server_problem("slow down"), status=429, headers={"Retry-After": "2"}))
    harness.queue(json_response({"data": [], "next_cursor": None}))
    harness.client().subscribers.list()
    assert len(harness.requests) == 2
    assert len(harness.sleeps.delays) == 1
    assert harness.sleeps.delays[0] >= 2.0


def test_get_400_is_not_retried(harness):
    harness.queue(
        json_response(
            server_problem("bad request", status=400) | {"code": "bad_request"},
            status=400,
        )
    )
    with pytest.raises(NotiError) as caught:
        harness.client().subscribers.list()
    assert caught.value.status == 400
    assert len(harness.requests) == 1
    assert harness.sleeps.delays == []


def test_get_network_error_is_retried_then_succeeds(harness):
    harness.queue(httpx.ConnectError("connection reset"))
    harness.queue(json_response({"data": [], "next_cursor": None}))
    harness.client().subscribers.list()
    assert len(harness.requests) == 2
    assert len(harness.sleeps.delays) == 1


def test_send_without_idempotency_key_is_not_retried(harness):
    harness.queue(json_response(server_problem("boom"), status=500))
    with pytest.raises(NotiError) as caught:
        harness.client().notifications.send(
            subscriber_external_id="user_123",
            channels=["push"],
            content=NotificationContent(title="Hi", body="Hello"),
        )
    assert caught.value.status == 500
    assert len(harness.requests) == 1
    assert harness.sleeps.delays == []
    assert harness.requests[0].headers.get("Idempotency-Key") is None


def test_send_with_idempotency_key_is_retried_with_header_on_every_attempt(harness):
    harness.queue(json_response(server_problem("boom"), status=500))
    harness.queue(json_response(notification_wire(), status=202))
    notification = harness.client().notifications.send(
        subscriber_external_id="user_123",
        channels=["push"],
        content=NotificationContent(title="Hi", body="Hello"),
        idempotency_key="send-key-1",
    )
    assert notification.id == "notif-1"
    assert len(harness.requests) == 2
    assert len(harness.sleeps.delays) == 1
    assert harness.requests[0].headers["Idempotency-Key"] == "send-key-1"
    assert harness.requests[1].headers["Idempotency-Key"] == "send-key-1"
    assert "send-key-1" not in harness.requests[0].content.decode()
    assert "send-key-1" not in harness.requests[1].content.decode()
    assert body_of(harness.requests[1])["content"] == {"title": "Hi", "body": "Hello"}


def test_topics_send_retry_policy_matches_idempotency_key(harness):
    harness.queue(json_response(server_problem("boom"), status=500))
    harness.queue(json_response(server_problem("boom"), status=500))
    harness.queue(
        json_response(
            {
                "topic_slug": "announcements",
                "channels": ["push"],
                "subscriber_count": 1,
                "notification_ids": ["notif-1"],
            },
            status=202,
        )
    )
    client = harness.client()
    with pytest.raises(NotiError) as caught:
        client.topics.send(
            slug="announcements",
            channels=["push"],
            content=NotificationContent(title="News", body="Hello"),
        )
    assert caught.value.status == 500
    result = client.topics.send(
        slug="announcements",
        channels=["push"],
        content=NotificationContent(title="News", body="Hello"),
        idempotency_key="topic-key-1",
    )
    assert result.notification_ids == ["notif-1"]
    assert len(harness.requests) == 3
    assert harness.requests[1].headers["Idempotency-Key"] == "topic-key-1"
    assert harness.requests[2].headers["Idempotency-Key"] == "topic-key-1"


def test_session_mint_is_not_retried(harness):
    harness.queue(json_response(server_problem("boom"), status=500))
    harness.queue(json_response(session_wire()))
    with pytest.raises(NotiError) as caught:
        harness.client().in_app.create_session(subscriber_external_id="user_123")
    assert caught.value.code == "internal_error"
    assert len(harness.requests) == 1
    assert harness.sleeps.delays == []


def test_exhausted_retries_throw_last_error_after_max_retries_attempts(harness):
    harness.queue(json_response(server_problem("first"), status=500))
    harness.queue(text_response("second failure", status=502))
    harness.queue(json_response(server_problem("third", status=503), status=503))
    with pytest.raises(NotiError) as caught:
        harness.client(max_retries=2).subscribers.list()
    assert caught.value.status == 503
    assert caught.value.detail == "third"
    assert len(harness.requests) == 3
    assert len(harness.sleeps.delays) == 2
