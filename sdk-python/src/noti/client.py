from __future__ import annotations

import json
import random
import re
import time
from collections.abc import Callable
from typing import Any
from urllib.parse import quote

import httpx

from .errors import NotiError
from .models import (
    UNSET,
    Broadcast,
    Device,
    InAppOverrides,
    NotificationAck,
    NotificationContent,
    NotificationDetail,
    PaginatedList,
    RevokeResult,
    SessionTokens,
    Subscriber,
    SubscriberDetail,
    TopicSendResult,
    in_app_overrides_to_wire,
    notification_content_to_wire,
)


def _send_wire(
    *,
    subscriber_external_id: Any = UNSET,
    channels: list[str],
    content: NotificationContent | dict[str, Any] | None = None,
    template_id: str | None = None,
    template_name: str | None = None,
    template_variables: dict[str, Any] | None = None,
    priority: str | None = None,
    fallback_to_sms: bool = False,
    scheduled_at: str | None = None,
    in_app: InAppOverrides | dict[str, Any] | None = None,
) -> dict[str, Any]:
    wire: dict[str, Any] = {}
    if subscriber_external_id is not UNSET:
        wire["subscriber_external_id"] = subscriber_external_id
    wire["channels"] = channels
    if priority is not None:
        wire["priority"] = priority
    wire["fallback_to_sms"] = fallback_to_sms
    if scheduled_at is not None:
        wire["scheduled_at"] = scheduled_at
    if template_variables is not None:
        wire["template_variables"] = template_variables
    if in_app is not None:
        wire["in_app"] = in_app_overrides_to_wire(in_app)
    if content is not None:
        wire["content"] = notification_content_to_wire(content)
    if template_id is not None:
        wire["template_id"] = template_id
    if template_name is not None:
        wire["template_name"] = template_name
    return wire


def _perform_send(client: Noti, path: str, wire: dict[str, Any], idempotency_key: str | None, factory: Callable[[Any], Any]) -> Any:
    headers = {"Idempotency-Key": idempotency_key} if idempotency_key is not None else None
    result = client._request(
        "POST",
        path,
        body=wire,
        headers=headers,
        retryable=idempotency_key is not None,
    )
    return factory(result)


class _Subscribers:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def upsert(
        self,
        *,
        external_id: str,
        first_name: Any = UNSET,
        last_name: Any = UNSET,
        email: Any = UNSET,
        phone_number: Any = UNSET,
        timezone: Any = UNSET,
        locale: Any = UNSET,
        data: Any = UNSET,
        is_active: Any = UNSET,
    ) -> Subscriber:
        wire: dict[str, Any] = {"external_id": external_id}
        for key, value in (
            ("first_name", first_name),
            ("last_name", last_name),
            ("email", email),
            ("phone_number", phone_number),
            ("timezone", timezone),
            ("locale", locale),
            ("data", data),
            ("is_active", is_active),
        ):
            if value is not UNSET:
                wire[key] = value
        result = self._client._request("POST", "/api/v1/subscribers", body=wire, retryable=False)
        return Subscriber.from_dict(result)

    def list(
        self,
        *,
        external_id: str | None = None,
        email: str | None = None,
        phone_number: str | None = None,
        cursor: str | None = None,
        limit: int | None = None,
    ) -> PaginatedList[Subscriber]:
        params: dict[str, Any] = {}
        if external_id is not None:
            params["external_id"] = external_id
        if email is not None:
            params["email"] = email
        if phone_number is not None:
            params["phone_number"] = phone_number
        if cursor is not None:
            params["cursor"] = cursor
        if limit is not None:
            params["limit"] = limit
        result = self._client._request("GET", "/api/v1/subscribers", params=params, retryable=True)
        return PaginatedList.from_dict(result, Subscriber.from_dict)

    def get(self, subscriber_id: str) -> SubscriberDetail:
        result = self._client._request(
            "GET",
            f"/api/v1/subscribers/{quote(subscriber_id, safe='')}",
            retryable=True,
        )
        return SubscriberDetail.from_dict(result)


class _Devices:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def register(
        self,
        *,
        platform: str,
        push_token: str,
        subscriber_external_id: Any = UNSET,
        subscriber_id: Any = UNSET,
    ) -> Device:
        wire: dict[str, Any] = {"platform": platform, "push_token": push_token}
        if subscriber_external_id is not UNSET:
            wire["subscriber_external_id"] = subscriber_external_id
        if subscriber_id is not UNSET:
            wire["subscriber_id"] = subscriber_id
        result = self._client._request("POST", "/api/v1/devices", body=wire, retryable=False)
        return Device.from_dict(result)

    def delete(self, device_id: str) -> None:
        self._client._request(
            "DELETE",
            f"/api/v1/devices/{quote(device_id, safe='')}",
            retryable=False,
        )


class _Notifications:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def send(
        self,
        *,
        subscriber_external_id: str,
        channels: list[str],
        content: NotificationContent | dict[str, Any] | None = None,
        template_id: str | None = None,
        template_name: str | None = None,
        template_variables: dict[str, Any] | None = None,
        priority: str | None = None,
        fallback_to_sms: bool = False,
        scheduled_at: str | None = None,
        in_app: InAppOverrides | dict[str, Any] | None = None,
        idempotency_key: str | None = None,
    ) -> NotificationAck:
        wire = _send_wire(
            subscriber_external_id=subscriber_external_id,
            channels=channels,
            content=content,
            template_id=template_id,
            template_name=template_name,
            template_variables=template_variables,
            priority=priority,
            fallback_to_sms=fallback_to_sms,
            scheduled_at=scheduled_at,
            in_app=in_app,
        )
        return _perform_send(self._client, "/api/v1/notifications/send", wire, idempotency_key, NotificationAck.from_dict)

    def get(self, notification_id: str) -> NotificationDetail:
        result = self._client._request(
            "GET",
            f"/api/v1/notifications/{quote(notification_id, safe='')}",
            retryable=True,
        )
        return NotificationDetail.from_dict(result)


class _Topics:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def send(
        self,
        *,
        slug: str,
        channels: list[str],
        content: NotificationContent | dict[str, Any] | None = None,
        template_id: str | None = None,
        template_name: str | None = None,
        template_variables: dict[str, Any] | None = None,
        priority: str | None = None,
        fallback_to_sms: bool = False,
        scheduled_at: str | None = None,
        in_app: InAppOverrides | dict[str, Any] | None = None,
        idempotency_key: str | None = None,
    ) -> TopicSendResult:
        wire = _send_wire(
            channels=channels,
            content=content,
            template_id=template_id,
            template_name=template_name,
            template_variables=template_variables,
            priority=priority,
            fallback_to_sms=fallback_to_sms,
            scheduled_at=scheduled_at,
            in_app=in_app,
        )
        return _perform_send(
            self._client,
            f"/api/v1/topics/{quote(slug, safe='')}/send",
            wire,
            idempotency_key,
            TopicSendResult.from_dict,
        )


class _Broadcasts:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def create(
        self,
        *,
        channels: list[str],
        content: NotificationContent | dict[str, Any] | None = None,
        template_id: str | None = None,
        template_name: str | None = None,
        template_variables: dict[str, Any] | None = None,
        priority: str | None = None,
        fallback_to_sms: bool = False,
        scheduled_at: str | None = None,
        in_app: InAppOverrides | dict[str, Any] | None = None,
        audience_type: str | None = None,
        idempotency_key: str | None = None,
    ) -> Broadcast:
        wire = _send_wire(
            channels=channels,
            content=content,
            template_id=template_id,
            template_name=template_name,
            template_variables=template_variables,
            priority=priority,
            fallback_to_sms=fallback_to_sms,
            scheduled_at=scheduled_at,
            in_app=in_app,
        )
        if audience_type is not None:
            wire["audience"] = {"type": audience_type}
        return _perform_send(self._client, "/api/v1/broadcasts", wire, idempotency_key, Broadcast.from_dict)

    def list(self, *, cursor: str | None = None, limit: int | None = None) -> PaginatedList[Broadcast]:
        params: dict[str, Any] = {}
        if cursor is not None:
            params["cursor"] = cursor
        if limit is not None:
            params["limit"] = limit
        result = self._client._request("GET", "/api/v1/broadcasts", params=params, retryable=True)
        return PaginatedList.from_dict(result, Broadcast.from_dict)

    def get(self, broadcast_id: str) -> Broadcast:
        result = self._client._request(
            "GET",
            f"/api/v1/broadcasts/{quote(broadcast_id, safe='')}",
            retryable=True,
        )
        return Broadcast.from_dict(result)

    def cancel(self, broadcast_id: str) -> Broadcast:
        result = self._client._request(
            "POST",
            f"/api/v1/broadcasts/{quote(broadcast_id, safe='')}/cancel",
            retryable=False,
        )
        return Broadcast.from_dict(result)


class _InApp:
    def __init__(self, client: Noti) -> None:
        self._client = client

    def create_session(
        self,
        *,
        subscriber_external_id: str,
        expires_in: int | None = None,
        refresh_expires_in: int | None = None,
    ) -> SessionTokens:
        wire: dict[str, Any] = {"subscriber_external_id": subscriber_external_id}
        if expires_in is not None:
            wire["expires_in"] = expires_in
        if refresh_expires_in is not None:
            wire["refresh_expires_in"] = refresh_expires_in
        result = self._client._request("POST", "/api/v1/in-app/sessions", body=wire, retryable=False)
        return SessionTokens.from_dict(result)

    def revoke_session(self, *, subscriber_external_id: str) -> RevokeResult:
        wire = {"subscriber_external_id": subscriber_external_id}
        result = self._client._request(
            "POST",
            "/api/v1/in-app/sessions/revoke",
            body=wire,
            retryable=False,
        )
        return RevokeResult.from_dict(result)


class Noti:
    def __init__(
        self,
        api_key: str,
        base_url: str = "http://127.0.0.1:8080",
        *,
        max_retries: int = 2,
        timeout: float = 10.0,
        transport: httpx.BaseTransport | None = None,
        sleep: Callable[[float], None] | None = None,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.max_retries = max_retries
        self._api_key = api_key
        self._sleep = sleep if sleep is not None else time.sleep
        self._http = httpx.Client(
            base_url=self.base_url,
            timeout=timeout,
            transport=transport,
            headers={"Authorization": f"Bearer {api_key}"},
        )
        self.subscribers = _Subscribers(self)
        self.devices = _Devices(self)
        self.notifications = _Notifications(self)
        self.topics = _Topics(self)
        self.broadcasts = _Broadcasts(self)
        self.in_app = _InApp(self)

    def __repr__(self) -> str:
        return f"Noti(base_url={self.base_url!r}, max_retries={self.max_retries!r})"

    def __enter__(self) -> Noti:
        return self

    def __exit__(self, exc_type: Any, exc_value: Any, traceback: Any) -> None:
        self.close()

    def close(self) -> None:
        self._http.close()

    def _redact(self, text: str) -> str:
        if len(self._api_key) == 0:
            return text
        return text.replace(self._api_key, "[redacted]")

    def _redact_value(self, value: Any) -> Any:
        if isinstance(value, str):
            return self._redact(value)
        if isinstance(value, dict):
            return {
                self._redact(key) if isinstance(key, str) else key: self._redact_value(item)
                for key, item in value.items()
            }
        if isinstance(value, list):
            return [self._redact_value(item) for item in value]
        return value

    def _error_from_body(self, status: int, text: str) -> NotiError:
        parsed: Any = None
        try:
            parsed = json.loads(text)
        except ValueError:
            parsed = None
        if (
            isinstance(parsed, dict)
            and isinstance(parsed.get("code"), str)
            and isinstance(parsed.get("title"), str)
            and isinstance(parsed.get("detail"), str)
            and isinstance(parsed.get("status"), int)
            and not isinstance(parsed.get("status"), bool)
        ):
            fields = parsed.get("fields")
            return NotiError(
                status=parsed["status"],
                code=self._redact(parsed["code"]),
                title=self._redact(parsed["title"]),
                detail=self._redact(parsed["detail"]),
                fields=self._redact_value(fields) if isinstance(fields, dict) else None,
                problem=self._redact_value(parsed),
            )
        return NotiError(
            status=status,
            code=f"http_{status}",
            title=f"HTTP {status}",
            detail=self._redact(text[:500]),
        )

    @staticmethod
    def _retry_after_seconds(response: httpx.Response) -> int | None:
        raw = response.headers.get("retry-after")
        if raw is None:
            return None
        trimmed = raw.strip()
        if re.fullmatch(r"[0-9]+", trimmed) is None:
            return None
        return int(trimmed)

    @staticmethod
    def _delay(attempt: int, retry_after_seconds: int | None) -> float:
        backoff = min(2.0, 0.1 * 2**attempt) + random.uniform(0, 0.1)
        if retry_after_seconds is None:
            return backoff
        return max(backoff, float(retry_after_seconds))

    def _request(
        self,
        method: str,
        path: str,
        *,
        body: Any = None,
        params: dict[str, Any] | None = None,
        headers: dict[str, str] | None = None,
        retryable: bool = False,
    ) -> Any:
        retries_allowed = self.max_retries if retryable else 0
        attempt = 0
        while True:
            request_kwargs: dict[str, Any] = {"params": params, "headers": headers}
            if body is not None:
                request_kwargs["json"] = body
            try:
                response = self._http.request(method, path, **request_kwargs)
            except httpx.RequestError as exc:
                error = NotiError(
                    status=0,
                    code="network_error",
                    title="Network error",
                    detail=self._redact(str(exc)),
                )
                if attempt >= retries_allowed:
                    raise error from exc
                self._sleep(self._delay(attempt, None))
                attempt += 1
                continue
            if 200 <= response.status_code < 300:
                if response.status_code == 204 or len(response.content) == 0:
                    return None
                try:
                    return response.json()
                except ValueError:
                    pass
                raise self._error_from_body(response.status_code, response.text)
            retry_after_seconds = self._retry_after_seconds(response)
            error = self._error_from_body(response.status_code, response.text)
            status_retryable = response.status_code == 429 or response.status_code >= 500
            if not status_retryable or attempt >= retries_allowed:
                raise error
            self._sleep(self._delay(attempt, retry_after_seconds))
            attempt += 1
