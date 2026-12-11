# problem+json errors preserve fields and a problem without fields leaves fields as None
# a 401 problem preserves its code, title, and detail
# a non-JSON error body becomes http_<status> with the body text sliced to 500 characters
# a network error becomes network_error with the original httpx error as the cause
# the api key never appears in the error string, the client repr, or any error attribute
import httpx
import pytest

from noti import NotiError
from conftest import API_KEY, json_response, problem_body, text_response


def test_problem_errors_preserve_fields_and_absent_fields_map_to_none(harness):
    harness.queue(
        json_response(
            problem_body(fields={"platform": "platform is invalid", "push_token": "push_token is required"}),
            status=422,
        )
    )
    harness.queue(json_response(problem_body(), status=422))
    client = harness.client(max_retries=0)
    with pytest.raises(NotiError) as caught:
        client.subscribers.get("sub-1")
    error = caught.value
    assert error.status == 422
    assert error.code == "validation_failed"
    assert error.title == "Validation failed"
    assert error.detail == "platform is invalid"
    assert error.fields == {
        "platform": "platform is invalid",
        "push_token": "push_token is required",
    }
    assert error.problem is not None
    assert error.problem["code"] == "validation_failed"
    assert error.problem["type"] == "about:blank"
    assert "validation_failed" in str(error)
    assert "422" in str(error)
    assert "platform is invalid" in str(error)
    with pytest.raises(NotiError) as caught_without_fields:
        client.subscribers.get("sub-1")
    assert caught_without_fields.value.fields is None
    assert caught_without_fields.value.problem is not None


def test_401_problem_preserves_code(harness):
    harness.queue(
        json_response(
            problem_body(status=401, code="invalid_api_key", title="Unauthorized", detail="bad key"),
            status=401,
        )
    )
    with pytest.raises(NotiError) as caught:
        harness.client(max_retries=0).subscribers.get("sub-1")
    assert caught.value.status == 401
    assert caught.value.code == "invalid_api_key"
    assert caught.value.title == "Unauthorized"
    assert caught.value.detail == "bad key"


def test_non_json_error_becomes_http_status_with_sliced_detail(harness):
    harness.queue(text_response("bad gateway exploded " * 30, status=502))
    with pytest.raises(NotiError) as caught:
        harness.client(max_retries=0).subscribers.get("sub-1")
    error = caught.value
    assert error.status == 502
    assert error.code == "http_502"
    assert error.title == "HTTP 502"
    assert len(error.detail) == 500
    assert error.detail.startswith("bad gateway exploded")
    assert error.fields is None
    assert error.problem is None


def test_network_error_becomes_network_error_with_cause(harness):
    cause = httpx.ConnectError("socket hang up")
    harness.queue(cause)
    with pytest.raises(NotiError) as caught:
        harness.client(max_retries=0).subscribers.get("sub-1")
    error = caught.value
    assert error.status == 0
    assert error.code == "network_error"
    assert error.title == "Network error"
    assert error.detail == "socket hang up"
    assert error.__cause__ is cause


def test_api_key_absent_from_error_surfaces_and_client_repr(harness):
    harness.queue(json_response(problem_body(detail=f"failed for key {API_KEY}"), status=422))
    harness.queue(text_response(f"plain failure {API_KEY}", status=500))
    harness.queue(httpx.ConnectError(f"dial failed for key {API_KEY}"))
    harness.queue(
        json_response(
            problem_body(fields={"push_token": f"bad {API_KEY}"}, detail="invalid"),
            status=422,
        )
    )
    client = harness.client(max_retries=0)
    errors = []
    for _ in range(4):
        with pytest.raises(NotiError) as caught:
            client.subscribers.get("sub-1")
        errors.append(caught.value)
    assert len(errors) == 4
    assert API_KEY not in repr(client)
    for error in errors:
        surfaces = [
            str(error),
            error.detail,
            error.title,
            error.code,
            str(error.fields),
            str(error.problem),
            repr(error.args),
        ]
        for surface in surfaces:
            assert API_KEY not in surface
