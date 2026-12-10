# explicit null scalars stay null and passthrough data keeps its own keys
# null list fields map to empty lists
# upsert wire body includes explicit nulls and omits unset keys
# upsert response mapping drops a subscriber field
# list builds the filtered cursor query and maps null or absent next_cursor to None
# subscriber detail GET maps devices from the shared fixture
# device registration sends only platform, push token, and present subscriber identifiers and delete returns None on 204
# send with content maps content, template variables, and in-app overrides preserving explicit null image_url
# send with template_id or template_name maps the variant field and omits the other variant fields
# notification detail GET maps delivery summary and deliveries from the shared fixture
# topics send encodes the slug in the URL and maps null lists to empty lists
# broadcasts create posts to /broadcasts with the audience and maps the response fields
# broadcasts list builds the cursor query and cancel posts to the cancel URL
# session mint and revoke map token and count fields and omit unset expiry fields
# base_url trailing slash is trimmed from request urls and every request carries authorization and JSON content type
# a response missing a required wire field raises KeyError instead of constructing a typed object holding None
import copy
import json
from dataclasses import asdict
from pathlib import Path

import httpx
import pytest

from noti import (
    Broadcast,
    Device,
    InAppOverrides,
    NotificationAck,
    NotificationContent,
    NotificationDetail,
    RevokeResult,
    SessionTokens,
    Subscriber,
    SubscriberDetail,
    TopicSendResult,
)
from conftest import API_KEY, body_of, json_response

CORPUS = json.loads(
    (Path(__file__).resolve().parents[2] / "packages" / "fixtures" / "mappers.json").read_text(encoding="utf-8")
)
CASES = CORPUS["cases"]

MAPPERS = {
    "subscriber": Subscriber.from_dict,
    "subscriberDetail": SubscriberDetail.from_dict,
    "device": Device.from_dict,
    "notification": NotificationAck.from_dict,
    "notificationDetail": NotificationDetail.from_dict,
    "topicSend": TopicSendResult.from_dict,
    "broadcast": Broadcast.from_dict,
    "session": SessionTokens.from_dict,
    "revoke": RevokeResult.from_dict,
}


def case(name):
    return next(entry for entry in CASES if entry["name"] == name)


@pytest.mark.parametrize("entry", CASES, ids=[entry["name"] for entry in CASES])
def test_fixture_mapping_drops_or_renames_a_field(entry):
    assert asdict(MAPPERS[entry["mapper"]](entry["wire"])) == entry["expected"]


def test_upsert_wire_body_includes_explicit_nulls_and_omits_unset_keys(harness):
    harness.queue(json_response(case("subscriber populated")["wire"], status=201))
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
    assert subscriber.external_id == case("subscriber populated")["expected"]["external_id"]
    assert subscriber.data == case("subscriber populated")["expected"]["data"]


def test_list_builds_filtered_cursor_query_and_maps_cursor_and_null_data(harness):
    harness.queue(json_response({"data": [case("subscriber populated")["wire"]], "next_cursor": None}))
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
    assert page.data[0].external_id == case("subscriber populated")["expected"]["external_id"]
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


def test_subscriber_detail_get_maps_devices_from_the_fixture(harness):
    detail_case = case("subscriber detail populated")
    harness.queue(json_response(detail_case["wire"]))
    detail = harness.client().subscribers.get("sub-1")
    assert detail.devices[0].push_token == detail_case["expected"]["devices"][0]["push_token"]


def test_device_register_and_delete_wire_and_response(harness):
    device_case = case("device populated")
    harness.queue(json_response(device_case["wire"], status=200))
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
    assert device.push_token == device_case["expected"]["push_token"]
    assert device.subscriber_id == device_case["expected"]["subscriber_id"]
    assert client.devices.delete("dev-1") is None
    assert harness.requests[1].method == "DELETE"
    assert harness.requests[1].url.path == "/api/v1/devices/dev-1"


def test_send_with_content_maps_fields_and_preserves_explicit_null_image_url(harness):
    notification_case = case("notification populated")
    harness.queue(json_response(notification_case["wire"], status=202))
    notification = harness.client().notifications.send(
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
    assert notification.title == notification_case["expected"]["title"]
    assert notification.priority == notification_case["expected"]["priority"]


def test_send_template_variants_map_variant_field_and_omit_other_fields(harness):
    notification_wire = case("notification populated")["wire"]
    harness.queue(json_response(notification_wire, status=202))
    harness.queue(json_response(notification_wire, status=202))
    harness.queue(json_response(notification_wire, status=202))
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


def test_notification_detail_get_maps_summary_and_deliveries_from_the_fixture(harness):
    detail_case = case("notification detail populated")
    harness.queue(json_response(detail_case["wire"]))
    detail = harness.client().notifications.get("notif-1")
    assert detail.delivery_summary.total == detail_case["expected"]["delivery_summary"]["total"]
    assert detail.deliveries[0].channel == detail_case["expected"]["deliveries"][0]["channel"]


def test_topics_send_encodes_slug_and_maps_null_lists(harness):
    topic_case = case("topic send null lists")
    harness.queue(json_response(topic_case["wire"], status=202))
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
    assert result.subscriber_count == topic_case["expected"]["subscriber_count"]
    assert result.channels == topic_case["expected"]["channels"]


def test_broadcasts_create_posts_audience_and_maps_response(harness):
    broadcast_case = case("broadcast populated")
    harness.queue(json_response(broadcast_case["wire"], status=202))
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
    assert result.status == broadcast_case["expected"]["status"]
    assert result.subscriber_count == broadcast_case["expected"]["subscriber_count"]


def test_broadcasts_list_and_cancel(harness):
    wire = case("broadcast populated")["wire"]
    harness.queue(json_response({"data": [wire], "next_cursor": "cur-1"}))
    harness.queue(json_response({**wire, "status": "cancelled"}))
    client = harness.client()
    page = client.broadcasts.list(cursor="cur-0", limit=1)
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/broadcasts?cursor=cur-0&limit=1"
    assert page.next_cursor == "cur-1"
    assert page.data[0].status == case("broadcast populated")["expected"]["status"]
    cancelled = client.broadcasts.cancel("bc-1")
    assert str(harness.requests[1].url) == "https://api.example.test/api/v1/broadcasts/bc-1/cancel"
    assert harness.requests[1].method == "POST"
    assert cancelled.status == "cancelled"


def test_session_mint_and_revoke_map_response_fields(harness):
    session_case = case("session populated")
    revoke_case = case("revoke populated")
    harness.queue(json_response(session_case["wire"]))
    harness.queue(json_response(revoke_case["wire"]))
    client = harness.client()
    session = client.in_app.create_session(subscriber_external_id="user_123", expires_in=600)
    assert body_of(harness.requests[0]) == {
        "subscriber_external_id": "user_123",
        "expires_in": 600,
    }
    assert session.access_token == session_case["expected"]["access_token"]
    revoked = client.in_app.revoke_session(subscriber_external_id="user_123")
    assert harness.requests[1].url.path == "/api/v1/in-app/sessions/revoke"
    assert harness.requests[1].method == "POST"
    assert body_of(harness.requests[1]) == {"subscriber_external_id": "user_123"}
    assert revoked.revoked_count == revoke_case["expected"]["revoked_count"]


def test_missing_required_wire_field_raises_key_error(harness):
    broken_subscriber_wire = copy.deepcopy(case("subscriber populated")["wire"])
    del broken_subscriber_wire["id"]
    harness.queue(json_response(broken_subscriber_wire, status=201))
    with pytest.raises(KeyError):
        harness.client().subscribers.upsert(external_id="user_123")
    broken_detail_wire = copy.deepcopy(case("notification detail populated")["wire"])
    del broken_detail_wire["delivery_summary"]
    harness.queue(json_response(broken_detail_wire))
    with pytest.raises(KeyError):
        harness.client().notifications.get("notif-1")


def test_base_url_trailing_slash_trimmed_and_auth_headers_sent(harness):
    harness.queue(json_response(case("subscriber populated")["wire"], status=201))
    harness.queue(json_response({"data": [], "next_cursor": None}))
    client = harness.client(base_url="https://api.example.test/")
    client.subscribers.upsert(external_id="user_123")
    client.subscribers.list()
    assert str(harness.requests[0].url) == "https://api.example.test/api/v1/subscribers"
    assert harness.requests[0].method == "POST"
    assert harness.requests[0].headers["Authorization"] == f"Bearer {API_KEY}"
    assert harness.requests[0].headers["Content-Type"] == "application/json"
    assert harness.requests[1].headers["Authorization"] == f"Bearer {API_KEY}"
