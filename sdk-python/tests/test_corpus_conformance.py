# a corpus wire violates the pinned response schema it claims to conform to
import json
from pathlib import Path

import pytest
import yaml
from jsonschema import Draft202012Validator
from referencing import Registry, Resource
from referencing.jsonschema import DRAFT202012

ROOT = Path(__file__).resolve().parents[2]

SCHEMAS = {
    "subscriber": "SubscriberResponse",
    "subscriberDetail": "SubscriberDetailResponse",
    "device": "DeviceResponse",
    "notification": "NotificationResponse",
    "notificationDetail": "NotificationDetailResponse",
    "topicSend": "TopicsSendResponse",
    "broadcast": "BroadcastResponse",
    "session": "SessionResponseBody",
    "revoke": "RevokeSessionResponseBody",
}


def load_spec():
    return yaml.safe_load((ROOT / "packages" / "openapi.yaml").read_text(encoding="utf-8"))


CASES = json.loads((ROOT / "packages" / "fixtures" / "mappers.json").read_text(encoding="utf-8"))["cases"]


@pytest.mark.parametrize("entry", CASES, ids=[entry["name"] for entry in CASES])
def test_corpus_wire_conforms_to_pinned_schema(entry):
    spec = load_spec()
    schema_name = SCHEMAS[entry["mapper"]]
    document = {"components": spec["components"]}
    resource = Resource.from_contents(document, default_specification=DRAFT202012)
    registry = Registry().with_resource("https://noti.invalid/openapi", resource)
    validator = Draft202012Validator(
        {"$ref": f"https://noti.invalid/openapi#/components/schemas/{schema_name}"}, registry=registry
    )
    errors = sorted(validator.iter_errors(entry["wire"]), key=lambda error: list(error.path))
    assert errors == [], f"{entry['name']} wire violates {schema_name}: {[error.message for error in errors]}"
