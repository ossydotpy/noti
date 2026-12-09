# upsert wire body includes explicit nulls and omits unset keys and the response preserves data passthrough and null fields
# list builds the filtered cursor query and maps null or absent next_cursor to None and null data to an empty list
# subscriber detail flattens devices and maps a null devices field to an empty list
# device registration sends only platform, push token, and present subscriber identifiers and delete returns None on 204
# send with content maps content, template variables, and in-app overrides preserving explicit null image_url
# send with template_id or template_name maps the variant field and omits the other variant fields
# notification detail maps delivery summary and deliveries and maps null deliveries to an empty list
# topics send encodes the slug in the URL and maps null channels and notification ids to empty lists
# broadcasts create posts to /broadcasts with the audience and maps the response fields
# broadcasts list builds the cursor query and cancel posts to the cancel URL
# session mint and revoke map token and count fields and omit unset expiry fields
# base_url trailing slash is trimmed from request urls and every request carries authorization and JSON content type
# a response missing a required wire field raises KeyError instead of constructing a typed object holding None
import httpx
import pytest

from noti import InAppOverrides, NotificationContent
from conftest import (
    API_KEY,
    body_of,
    device_wire,
    json_response,
    notification_detail_wire,
    notification_wire,
    session_wire,
    subscriber_wire,
)


def test_upsert_wire_body_includes_explicit_nulls_and_omits_unset_keys(harness):
    harness.queue(json_response(subscriber_wire(first_name=None), status=201))
    subscriber = harness.client().subscribers.upsert(
        external_id="user_123",
        first_name=None,
        email=None,
        phone_number=None,
        data=None,
        timezone="Europe/London",
    )
    assert body_of(harness.requests[0]) == {
        "external_id": "user_123",
        "first_name": None,
        "email": None,
        "phone_number": None,
        "timezone": "Europe/London",
        "data": None,
    }
    assert subscriber.first_name is None
    assert subscriber.data == {"tier": "gold"}


def test_list_builds_filtered_cursor_query_and_maps_cursor_and_null_data(harness):
    harness.queue(json_response({"data": [subscriber_wire()], "next_cursor": None}))
    harness.queue(json_response({"data": None}))
    client = harness.client()
    page = client.subscribers.list(
        external_id="user_123",
        email="ada@example.test",
        phone_number="+10000000000",
        cursor="cur-1",
        limit=25,
    )
    assert page.next_cursor is None
    assert page.data[0].external_id == "user_123"
    assert dict(harness.requests[0].url.params) == {
        "external_id": "user_123",
        "email": "ada@example.test",
        "phone_number": "+10000000000",
        "cursor": "cur-1",
        "limit": "25",
    }
    assert harness.requests[0].method == "GET"
    empty_page = client.subscribers.list()
    assert empty_page.data == []
    assert empty_page.next_cursor is None


def test_subscriber_detail_flattens_devices_and_maps_null_devices(harness):
    detail_wire = subscriber_wire()
    detail_wire["devices"] = [device_wire()]
    harness.queue(json_response(detail_wire))
    harness.queue(json_response(subscriber_wire(devices=None)))
    client = harness.client()
    detail = client.subscribers.get("sub-1")
    assert detail.devices[0].push_token == "push-token-1"
    assert detail.devices[0].subscriber_id == "sub-1"
    assert detail.external_id == "user_123"
    empty_detail = client.subscribers.get("sub-1")
    assert empty_detail.devices == []


def test_device_register_and_delete_wire_and_response(harness):
    harness.queue(json_response(device_wire(), status=200))
    harness.queue(httpx.Response(204))
    client = harness.client()
    device = client.devices.register(
        platform="ios",
        push_token="push-token-1",
        subscriber_external_id="user_123",
    )
    assert body_of(harness.requests[0]) == {
        "platform": "ios",
        "push_token": "push-token-1",
        "subscriber_external_id": "user_123",
    }
    assert device.platform == "ios"
    assert client.devices.delete("dev-1") is None
    assert harness.requests[1].method == "DELETE"
    assert harness.requests[1].url.path == "/api/v1/devices/dev-1"


def test_send_with_content_maps_fields_and_preserves_explicit_null_image_url(harness):
    harness.queue(json_response(notification_wire(), status=202))
    harness.client().notifications.send(
        subscriber_external_id="user_123",
        channels=["push", "in_app"],
        priority="high",
        fallback_to_sms=True,
        scheduled_at="2026-02-01T00:00:00Z",
        template_variables={"name": "Ada"},
        content=NotificationContent(title="Hi", body="Hello", data_payload={"a": 1}, image_url=None),
        in_app=InAppOverrides(category="info", action_url=None, expires_at=None),
    )
    assert body_of(harness.requests[0]) == {
        "subscriber_external_id": "user_123",
        "channels": ["push", "in_app"],
        "priority": "high",
        "fallback_to_sms": True,
        "scheduled_at": "2026-02-01T00:00:00Z",
        "template_variables": {"name": "Ada"},
        "content": {"title": "Hi", "body": "Hello", "data_payload": {"a": 1}, "image_url": None},
        "in_app": {"category": "info", "action_url": None, "expires_at": None},
    }


def test_send_template_variants_map_variant_field_and_omit_other_fields(harness):
    harness.queue(json_response(notification_wire(), status=202))
    harness.queue(json_response(notification_wire(), status=202))
    harness.queue(json_response(notification_wire(), status=202))
    client = harness.client()
    client.notifications.send(
        subscriber_external_id="user_123",
        channels=["push"],
        template_id="tpl-1",
        template_variables={"x": 2},
    )
    assert body_of(harness.requests[0]) == {
        "subscriber_external_id": "user_123",
        "channels": ["push"],
        "fallback_to_sms": False,
        "template_variables": {"x": 2},
        "template_id": "tpl-1",
    }
    client.notifications.send(
        subscriber_external_id="user_123",
        channels=["push"],
        template_name="welcome",
    )
    assert body_of(harness.requests[1]) == {
        "subscriber_external_id": "user_123",
        "channels": ["push"],
        "fallback_to_sms": False,
        "template_name": "welcome",
    }
    client.notifications.send(
        subscriber_external_id="user_123",
        channels=["push"],
        content=NotificationContent(title="Hi"),
    )
    assert body_of(harness.requests[2])["content"] == {"title": "Hi"}


def test_notification_detail_maps_summary_and_deliveries_and_null_deliveries(harness):
    harness.queue(json_response(notification_detail_wire()))
    harness.queue(json_response(notification_detail_wire(deliveries=None)))
    client = harness.client()
    detail = client.notifications.get("notif-1")
    assert detail.delivery_summary.delivered == 1
    assert detail.delivery_summary.total == 1
    assert detail.deliveries[0].status == "delivered"
    assert detail.deliveries[0].channel == "in_app"
    assert detail.channels == ["push", "in_app"]
    empty_detail = client.notifications.get("notif-1")
    assert empty_detail.deliveries == []


def test_topics_send_encodes_slug_and_maps_null_lists(harness):
    harness.queue(
        json_response(
            {
                "topic_slug": "my topic/x?",
                "channels": None,
                "subscriber_count": 3,
                "notification_ids": None,
            },
            status=202,
        )
    )
    result = harness.client().topics.send(
        slug="my topic/x?",
        channels=["push"],
        content=NotificationContent(title="News", body="Hello"),
    )
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/topics/my%20topic%2Fx%3F/send"
    assert harness.requests[0].method == "POST"
    assert body_of(harness.requests[0]) == {
        "channels": ["push"],
        "fallback_to_sms": False,
        "content": {"title": "News", "body": "Hello"},
    }
    assert result.topic_slug == "my topic/x?"
    assert result.channels == []
    assert result.subscriber_count == 3
    assert result.notification_ids == []


def test_broadcasts_create_posts_audience_and_maps_response(harness):
    harness.queue(
        json_response(
            {
                "id": "bc-1",
                "project_id": "proj-1",
                "audience_type": "all",
                "channels": ["in_app"],
                "priority": "normal",
                "status": "pending",
                "subscriber_count": 42,
                "notifications_created": 0,
                "scheduled_at": None,
                "completed_at": None,
                "created_at": "2026-01-01T00:00:00Z",
                "updated_at": "2026-01-01T00:00:00Z",
            },
            status=202,
        )
    )
    result = harness.client().broadcasts.create(
        channels=["in_app"],
        content=NotificationContent(title="T", body="B"),
        audience_type="all",
    )
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/broadcasts"
    assert harness.requests[0].method == "POST"
    assert body_of(harness.requests[0]) == {
        "channels": ["in_app"],
        "fallback_to_sms": False,
        "audience": {"type": "all"},
        "content": {"title": "T", "body": "B"},
    }
    assert result.id == "bc-1"
    assert result.audience_type == "all"
    assert result.subscriber_count == 42
    assert result.notifications_created == 0


def test_broadcasts_list_and_cancel(harness):
    wire = {
        "id": "bc-1",
        "project_id": "proj-1",
        "audience_type": "all",
        "channels": ["in_app"],
        "priority": "normal",
        "status": "pending",
        "subscriber_count": 42,
        "notifications_created": 0,
        "scheduled_at": None,
        "completed_at": None,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z",
    }
    harness.queue(json_response({"data": [wire], "next_cursor": "cur-1"}))
    harness.queue(json_response({**wire, "status": "cancelled"}))
    client = harness.client()
    page = client.broadcasts.list(cursor="cur-0", limit=1)
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/broadcasts?cursor=cur-0&limit=1"
    assert page.next_cursor == "cur-1"
    assert page.data[0].id == "bc-1"
    cancelled = client.broadcasts.cancel("bc-1")
    assert str(harness.requests[1].url) == "https://api.example.test/api/v1/broadcasts/bc-1/cancel"
    assert harness.requests[1].method == "POST"
    assert cancelled.status == "cancelled"


def test_session_mint_and_revoke_map_response_fields(harness):
    harness.queue(json_response(session_wire()))
    harness.queue(json_response({"revoked_count": 2, "subscriber_id": "sub-1", "external_id": "user_123"}))
    client = harness.client()
    session = client.in_app.create_session(subscriber_external_id="user_123", expires_in=600)
    assert body_of(harness.requests[0]) == {
        "subscriber_external_id": "user_123",
        "expires_in": 600,
    }
    assert session.access_token == "access-1"
    assert session.refresh_token == "refresh-1"
    assert session.expires_in == 3600
    revoked = client.in_app.revoke_session(subscriber_external_id="user_123")
    assert harness.requests[1].url.path == "/api/v1/in-app/sessions/revoke"
    assert harness.requests[1].method == "POST"
    assert body_of(harness.requests[1]) == {"subscriber_external_id": "user_123"}
    assert revoked.revoked_count == 2
    assert revoked.subscriber_id == "sub-1"
    assert revoked.external_id == "user_123"


def test_missing_required_wire_field_raises_key_error(harness):
    broken_subscriber_wire = subscriber_wire()
    del broken_subscriber_wire["id"]
    harness.queue(json_response(broken_subscriber_wire, status=201))
    with pytest.raises(KeyError):
        harness.client().subscribers.upsert(external_id="user_123")
    broken_detail_wire = notification_detail_wire()
    del broken_detail_wire["delivery_summary"]
    harness.queue(json_response(broken_detail_wire))
    with pytest.raises(KeyError):
        harness.client().notifications.get("notif-1")


def test_base_url_trailing_slash_trimmed_and_auth_headers_sent(harness):
    harness.queue(json_response(subscriber_wire(), status=201))
    harness.queue(json_response({"data": [], "next_cursor": None}))
    client = harness.client(base_url="https://api.example.test/")
    client.subscribers.upsert(external_id="user_123")
    client.subscribers.list()
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/subscribers"
    assert harness.requests[0].method == "POST"
    assert harness.requests[0].headers["Authorization"] == f"Bearer {API_KEY}"
    assert harness.requests[0].headers["Content-Type"] == "application/json"
    assert harness.requests[1].headers["Authorization"] == f"Bearer {API_KEY}"