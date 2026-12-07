import json

import httpx
import pytest

from noti import Noti

API_KEY = "test-api-key-secret-123"
BASE_URL = "https://api.example.test"


class SleepRecorder:
    def __init__(self):
        self.delays = []

    def __call__(self, seconds):
        self.delays.append(seconds)


class Harness:
    def __init__(self):
        self.requests = []
        self.steps = []
        self.sleeps = SleepRecorder()
        self.transport = httpx.MockTransport(self._handle)

    def _handle(self, request):
        self.requests.append(request)
        if not self.steps:
            raise AssertionError("fake transport exhausted")
        step = self.steps.pop(0)
        if isinstance(step, Exception):
            raise step
        return step

    def queue(self, *steps):
        self.steps.extend(steps)

    def client(self, **overrides):
        kwargs = {
            "api_key": API_KEY,
            "base_url": BASE_URL,
            "transport": self.transport,
            "sleep": self.sleeps,
        }
        kwargs.update(overrides)
        return Noti(**kwargs)


@pytest.fixture
def harness():
    return Harness()


def json_response(body, status=200, headers=None):
    return httpx.Response(status, json=body, headers=headers or {})


def text_response(body, status, headers=None):
    return httpx.Response(status, text=body, headers=headers or {})


def problem_body(**overrides):
    body = {
        "type": "about:blank",
        "title": "Validation failed",
        "status": 422,
        "detail": "platform is invalid",
        "code": "validation_failed",
    }
    body.update(overrides)
    return body


def server_problem(detail, status=500):
    return {
        "type": "about:blank",
        "title": "Internal error",
        "status": status,
        "detail": detail,
        "code": "internal_error",
    }


def body_of(request):
    return json.loads(request.content.decode())


def subscriber_wire(**overrides):
    wire = {
        "id": "sub-1",
        "project_id": "proj-1",
        "external_id": "user_123",
        "first_name": "Ada",
        "last_name": "Lovelace",
        "email": "ada@example.test",
        "phone_number": "+10000000000",
        "timezone": "Europe/London",
        "locale": "en-GB",
        "data": {"tier": "gold"},
        "is_active": True,
        "archived_at": None,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-02T00:00:00Z",
    }
    wire.update(overrides)
    return wire


def device_wire(**overrides):
    wire = {
        "id": "dev-1",
        "project_id": "proj-1",
        "subscriber_id": "sub-1",
        "push_token": "push-token-1",
        "platform": "ios",
        "failure_count": 0,
        "is_active": True,
        "archived_at": None,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-02T00:00:00Z",
    }
    wire.update(overrides)
    return wire


def notification_wire(**overrides):
    wire = {
        "id": "notif-1",
        "project_id": "proj-1",
        "subscriber_id": "sub-1",
        "channels": ["push", "in_app"],
        "priority": "normal",
        "status": "pending",
        "fallback_to_sms": False,
        "title": "Hello",
        "body": "Body text",
        "data_payload": {"deep": True},
        "image_url": None,
        "template_id": None,
        "scheduled_at": None,
        "completed_at": None,
        "delivery_count": 2,
        "success_count": 1,
        "failure_count": 0,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-02T00:00:00Z",
    }
    wire.update(overrides)
    return wire


def delivery_wire(**overrides):
    wire = {
        "id": "del-1",
        "project_id": "proj-1",
        "notification_id": "notif-1",
        "subscriber_id": "sub-1",
        "device_id": None,
        "channel": "in_app",
        "target_address": None,
        "status": "delivered",
        "provider_id": None,
        "provider_msg_id": None,
        "error_code": None,
        "error_message": None,
        "retry_count": 0,
        "sent_at": "2026-01-01T00:00:01Z",
        "delivered_at": "2026-01-01T00:00:02Z",
        "failed_at": None,
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-02T00:00:00Z",
    }
    wire.update(overrides)
    return wire


def notification_detail_wire(**overrides):
    wire = notification_wire(status="completed")
    wire["delivery_summary"] = {
        "total": 1,
        "pending": 0,
        "sent": 0,
        "delivered": 1,
        "failed": 0,
    }
    wire["deliveries"] = [delivery_wire()]
    wire.update(overrides)
    return wire


def session_wire(**overrides):
    wire = {
        "access_token": "access-1",
        "refresh_token": "refresh-1",
        "token_type": "Bearer",
        "expires_in": 3600,
        "subscriber_id": "sub-1",
        "external_id": "user_123",
    }
    wire.update(overrides)
    return wire
