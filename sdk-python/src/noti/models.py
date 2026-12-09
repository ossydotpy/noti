from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass
from typing import Any, Generic, TypeVar


class _UnsetType:
    __slots__ = ()

    def __repr__(self) -> str:
        return "UNSET"

    def __bool__(self) -> bool:
        return False

    def __copy__(self) -> _UnsetType:
        return self

    def __deepcopy__(self, memo: dict) -> _UnsetType:
        return self


UNSET = _UnsetType()

T = TypeVar("T")


def _list_or_empty(value: Any) -> Any:
    return [] if value is None else value


def _dict_or_empty(value: Any) -> Any:
    return {} if value is None else value


@dataclass(frozen=True)
class Subscriber:
    id: str
    project_id: str
    external_id: str
    first_name: str | None
    last_name: str | None
    email: str | None
    phone_number: str | None
    timezone: str
    locale: str
    data: Any
    is_active: bool
    archived_at: str | None
    created_at: str
    updated_at: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> Subscriber:
        return cls(
            id=wire.get("id"),
            project_id=wire.get("project_id"),
            external_id=wire.get("external_id"),
            first_name=wire.get("first_name"),
            last_name=wire.get("last_name"),
            email=wire.get("email"),
            phone_number=wire.get("phone_number"),
            timezone=wire.get("timezone"),
            locale=wire.get("locale"),
            data=wire.get("data"),
            is_active=wire.get("is_active"),
            archived_at=wire.get("archived_at"),
            created_at=wire.get("created_at"),
            updated_at=wire.get("updated_at"),
        )


@dataclass(frozen=True)
class Device:
    id: str
    project_id: str
    subscriber_id: str
    push_token: str
    platform: str
    failure_count: int
    is_active: bool
    archived_at: str | None
    created_at: str
    updated_at: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> Device:
        return cls(
            id=wire.get("id"),
            project_id=wire.get("project_id"),
            subscriber_id=wire.get("subscriber_id"),
            push_token=wire.get("push_token"),
            platform=wire.get("platform"),
            failure_count=wire.get("failure_count"),
            is_active=wire.get("is_active"),
            archived_at=wire.get("archived_at"),
            created_at=wire.get("created_at"),
            updated_at=wire.get("updated_at"),
        )


@dataclass(frozen=True)
class SubscriberDetail(Subscriber):
    devices: list[Device]

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> SubscriberDetail:
        subscriber = Subscriber.from_dict(wire)
        return cls(
            id=subscriber.id,
            project_id=subscriber.project_id,
            external_id=subscriber.external_id,
            first_name=subscriber.first_name,
            last_name=subscriber.last_name,
            email=subscriber.email,
            phone_number=subscriber.phone_number,
            timezone=subscriber.timezone,
            locale=subscriber.locale,
            data=subscriber.data,
            is_active=subscriber.is_active,
            archived_at=subscriber.archived_at,
            created_at=subscriber.created_at,
            updated_at=subscriber.updated_at,
            devices=[Device.from_dict(device) for device in _list_or_empty(wire.get("devices"))],
        )


@dataclass(frozen=True)
class DeliverySummary:
    total: int
    pending: int
    sent: int
    delivered: int
    failed: int

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> DeliverySummary:
        return cls(
            total=wire.get("total"),
            pending=wire.get("pending"),
            sent=wire.get("sent"),
            delivered=wire.get("delivered"),
            failed=wire.get("failed"),
        )


@dataclass(frozen=True)
class Delivery:
    id: str
    project_id: str
    notification_id: str
    subscriber_id: str
    device_id: str | None
    channel: str
    target_address: str | None
    status: str
    provider_id: str | None
    provider_msg_id: str | None
    error_code: str | None
    error_message: str | None
    retry_count: int
    sent_at: str | None
    delivered_at: str | None
    failed_at: str | None
    created_at: str
    updated_at: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> Delivery:
        return cls(
            id=wire.get("id"),
            project_id=wire.get("project_id"),
            notification_id=wire.get("notification_id"),
            subscriber_id=wire.get("subscriber_id"),
            device_id=wire.get("device_id"),
            channel=wire.get("channel"),
            target_address=wire.get("target_address"),
            status=wire.get("status"),
            provider_id=wire.get("provider_id"),
            provider_msg_id=wire.get("provider_msg_id"),
            error_code=wire.get("error_code"),
            error_message=wire.get("error_message"),
            retry_count=wire.get("retry_count"),
            sent_at=wire.get("sent_at"),
            delivered_at=wire.get("delivered_at"),
            failed_at=wire.get("failed_at"),
            created_at=wire.get("created_at"),
            updated_at=wire.get("updated_at"),
        )


def _notification_kwargs(wire: Mapping[str, Any]) -> dict[str, Any]:
    return {
        "id": wire.get("id"),
        "project_id": wire.get("project_id"),
        "subscriber_id": wire.get("subscriber_id"),
        "channels": _list_or_empty(wire.get("channels")),
        "priority": wire.get("priority"),
        "status": wire.get("status"),
        "fallback_to_sms": wire.get("fallback_to_sms"),
        "title": wire.get("title"),
        "body": wire.get("body"),
        "data_payload": _dict_or_empty(wire.get("data_payload")),
        "image_url": wire.get("image_url"),
        "template_id": wire.get("template_id"),
        "scheduled_at": wire.get("scheduled_at"),
        "completed_at": wire.get("completed_at"),
        "delivery_count": wire.get("delivery_count"),
        "success_count": wire.get("success_count"),
        "failure_count": wire.get("failure_count"),
        "created_at": wire.get("created_at"),
        "updated_at": wire.get("updated_at"),
    }


@dataclass(frozen=True)
class NotificationAck:
    id: str
    project_id: str
    subscriber_id: str
    channels: list[str]
    priority: str
    status: str
    fallback_to_sms: bool
    title: str | None
    body: str | None
    data_payload: dict[str, Any]
    image_url: str | None
    template_id: str | None
    scheduled_at: str | None
    completed_at: str | None
    delivery_count: int
    success_count: int
    failure_count: int
    created_at: str
    updated_at: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> NotificationAck:
        return cls(**_notification_kwargs(wire))


Notification = NotificationAck


@dataclass(frozen=True)
class NotificationDetail(NotificationAck):
    delivery_summary: DeliverySummary
    deliveries: list[Delivery]

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> NotificationDetail:
        summary_wire = wire.get("delivery_summary")
        if summary_wire is None:
            summary_wire = {}
        return cls(
            **_notification_kwargs(wire),
            delivery_summary=DeliverySummary.from_dict(summary_wire),
            deliveries=[Delivery.from_dict(delivery) for delivery in _list_or_empty(wire.get("deliveries"))],
        )


@dataclass(frozen=True)
class TopicSendResult:
    topic_slug: str
    channels: list[str]
    subscriber_count: int
    notification_ids: list[str]

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> TopicSendResult:
        return cls(
            topic_slug=wire.get("topic_slug"),
            channels=_list_or_empty(wire.get("channels")),
            subscriber_count=wire.get("subscriber_count"),
            notification_ids=_list_or_empty(wire.get("notification_ids")),
        )


@dataclass(frozen=True)
class Broadcast:
    id: str
    project_id: str
    audience_type: str
    channels: list[str]
    priority: str
    status: str
    subscriber_count: int
    notifications_created: int
    scheduled_at: str | None
    completed_at: str | None
    created_at: str
    updated_at: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> Broadcast:
        return cls(
            id=wire.get("id"),
            project_id=wire.get("project_id"),
            audience_type=wire.get("audience_type"),
            channels=_list_or_empty(wire.get("channels")),
            priority=wire.get("priority"),
            status=wire.get("status"),
            subscriber_count=wire.get("subscriber_count"),
            notifications_created=wire.get("notifications_created"),
            scheduled_at=wire.get("scheduled_at"),
            completed_at=wire.get("completed_at"),
            created_at=wire.get("created_at"),
            updated_at=wire.get("updated_at"),
        )


@dataclass(frozen=True)
class SessionTokens:
    access_token: str
    refresh_token: str
    token_type: str
    expires_in: int
    subscriber_id: str
    external_id: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> SessionTokens:
        return cls(
            access_token=wire.get("access_token"),
            refresh_token=wire.get("refresh_token"),
            token_type=wire.get("token_type"),
            expires_in=wire.get("expires_in"),
            subscriber_id=wire.get("subscriber_id"),
            external_id=wire.get("external_id"),
        )


Session = SessionTokens


@dataclass(frozen=True)
class RevokeResult:
    revoked_count: int
    subscriber_id: str
    external_id: str

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any]) -> RevokeResult:
        return cls(
            revoked_count=wire.get("revoked_count"),
            subscriber_id=wire.get("subscriber_id"),
            external_id=wire.get("external_id"),
        )


RevokeSessionResult = RevokeResult


@dataclass(frozen=True)
class PaginatedList(Generic[T]):
    data: list[T]
    next_cursor: str | None

    @classmethod
    def from_dict(cls, wire: Mapping[str, Any], item_from_dict: Any = None) -> PaginatedList:
        items = _list_or_empty(wire.get("data"))
        if item_from_dict is not None:
            items = [item_from_dict(item) for item in items]
        return cls(data=items, next_cursor=wire.get("next_cursor"))


@dataclass(frozen=True)
class NotificationContent:
    title: str | None = None
    body: str | None = None
    data_payload: dict[str, Any] | None = None
    image_url: Any = UNSET


@dataclass(frozen=True)
class InAppOverrides:
    category: str | None = None
    action_url: Any = UNSET
    expires_at: Any = UNSET


def notification_content_to_wire(content: Any) -> dict[str, Any]:
    if isinstance(content, Mapping):
        content = NotificationContent(
            title=content.get("title"),
            body=content.get("body"),
            data_payload=content.get("data_payload"),
            image_url=content.get("image_url", UNSET),
        )
    wire: dict[str, Any] = {}
    if content.title is not None:
        wire["title"] = content.title
    if content.body is not None:
        wire["body"] = content.body
    if content.data_payload is not None:
        wire["data_payload"] = content.data_payload
    if content.image_url is not UNSET:
        wire["image_url"] = content.image_url
    return wire


def in_app_overrides_to_wire(in_app: Any) -> dict[str, Any]:
    if isinstance(in_app, Mapping):
        in_app = InAppOverrides(
            category=in_app.get("category"),
            action_url=in_app.get("action_url", UNSET),
            expires_at=in_app.get("expires_at", UNSET),
        )
    wire: dict[str, Any] = {}
    if in_app.category is not None:
        wire["category"] = in_app.category
    if in_app.action_url is not UNSET:
        wire["action_url"] = in_app.action_url
    if in_app.expires_at is not UNSET:
        wire["expires_at"] = in_app.expires_at
    return wire
