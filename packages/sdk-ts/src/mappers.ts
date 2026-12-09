import type {
  CreateSessionInput,
  Delivery,
  Device,
  InAppOverridesInput,
  Notification,
  NotificationContent,
  NotificationDetail,
  RegisterDeviceInput,
  RevokeSessionInput,
  RevokeSessionResult,
  SendInput,
  SendInputBase,
  Session,
  Subscriber,
  SubscriberDetail,
  SubscriberInput,
  Broadcast,
  BroadcastInput,
  TopicsSendInput,
  TopicsSendResult,
  WireDelivery,
  WireDevice,
  WireNotification,
  WireNotificationDetail,
  WireRevokeSession,
  WireSession,
  WireSubscriber,
  WireSubscriberDetail,
  WireBroadcast,
  WireTopicsSend,
} from "./types.js";

export function subscriberToWire(input: SubscriberInput): Record<string, unknown> {
  const wire: Record<string, unknown> = { external_id: input.externalId };
  if (input.firstName !== undefined) {
    wire.first_name = input.firstName;
  }
  if (input.lastName !== undefined) {
    wire.last_name = input.lastName;
  }
  if (input.email !== undefined) {
    wire.email = input.email;
  }
  if (input.phoneNumber !== undefined) {
    wire.phone_number = input.phoneNumber;
  }
  if (input.timezone !== undefined) {
    wire.timezone = input.timezone;
  }
  if (input.locale !== undefined) {
    wire.locale = input.locale;
  }
  if (input.data !== undefined) {
    wire.data = input.data;
  }
  if (input.isActive !== undefined) {
    wire.is_active = input.isActive;
  }
  return wire;
}

export function subscriberFromWire(wire: WireSubscriber): Subscriber {
  return {
    id: wire.id,
    projectId: wire.project_id,
    externalId: wire.external_id,
    firstName: wire.first_name,
    lastName: wire.last_name,
    email: wire.email,
    phoneNumber: wire.phone_number,
    timezone: wire.timezone,
    locale: wire.locale,
    data: wire.data,
    isActive: wire.is_active,
    archivedAt: wire.archived_at,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  };
}

export function subscriberDetailFromWire(wire: WireSubscriberDetail): SubscriberDetail {
  return {
    ...subscriberFromWire(wire),
    devices: (wire.devices ?? []).map(deviceFromWire),
  };
}

export function deviceFromWire(wire: WireDevice): Device {
  return {
    id: wire.id,
    projectId: wire.project_id,
    subscriberId: wire.subscriber_id,
    pushToken: wire.push_token,
    platform: wire.platform,
    failureCount: wire.failure_count,
    isActive: wire.is_active,
    archivedAt: wire.archived_at,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  };
}

export function registerDeviceToWire(input: RegisterDeviceInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {
    platform: input.platform,
    push_token: input.pushToken,
  };
  if (input.subscriberExternalId !== undefined) {
    wire.subscriber_external_id = input.subscriberExternalId;
  }
  if (input.subscriberId !== undefined) {
    wire.subscriber_id = input.subscriberId;
  }
  return wire;
}

export function notificationFromWire(wire: WireNotification): Notification {
  return {
    id: wire.id,
    projectId: wire.project_id,
    subscriberId: wire.subscriber_id,
    channels: wire.channels ?? [],
    priority: wire.priority,
    status: wire.status,
    fallbackToSms: wire.fallback_to_sms,
    title: wire.title,
    body: wire.body,
    dataPayload: wire.data_payload ?? {},
    imageUrl: wire.image_url,
    templateId: wire.template_id,
    scheduledAt: wire.scheduled_at,
    completedAt: wire.completed_at,
    deliveryCount: wire.delivery_count,
    successCount: wire.success_count,
    failureCount: wire.failure_count,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  };
}

function deliveryFromWire(wire: WireDelivery): Delivery {
  return {
    id: wire.id,
    projectId: wire.project_id,
    notificationId: wire.notification_id,
    subscriberId: wire.subscriber_id,
    deviceId: wire.device_id,
    channel: wire.channel,
    targetAddress: wire.target_address,
    status: wire.status,
    providerId: wire.provider_id,
    providerMsgId: wire.provider_msg_id,
    errorCode: wire.error_code,
    errorMessage: wire.error_message,
    retryCount: wire.retry_count,
    sentAt: wire.sent_at,
    deliveredAt: wire.delivered_at,
    failedAt: wire.failed_at,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  };
}

export function notificationDetailFromWire(wire: WireNotificationDetail): NotificationDetail {
  return {
    ...notificationFromWire(wire),
    deliverySummary: {
      total: wire.delivery_summary.total,
      pending: wire.delivery_summary.pending,
      sent: wire.delivery_summary.sent,
      delivered: wire.delivery_summary.delivered,
      failed: wire.delivery_summary.failed,
    },
    deliveries: (wire.deliveries ?? []).map(deliveryFromWire),
  };
}

export function topicsSendFromWire(wire: WireTopicsSend): TopicsSendResult {
  return {
    topicSlug: wire.topic_slug,
    channels: wire.channels ?? [],
    subscriberCount: wire.subscriber_count,
    notificationIds: wire.notification_ids ?? [],
  };
}

export function broadcastFromWire(wire: WireBroadcast): Broadcast {
  return {
    id: wire.id,
    projectId: wire.project_id,
    audienceType: wire.audience_type,
    channels: wire.channels ?? [],
    priority: wire.priority,
    status: wire.status,
    subscriberCount: wire.subscriber_count,
    notificationsCreated: wire.notifications_created,
    scheduledAt: wire.scheduled_at,
    completedAt: wire.completed_at,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  };
}

export function sessionFromWire(wire: WireSession): Session {
  return {
    accessToken: wire.access_token,
    refreshToken: wire.refresh_token,
    tokenType: wire.token_type,
    expiresIn: wire.expires_in,
    subscriberId: wire.subscriber_id,
    externalId: wire.external_id,
  };
}

export function revokeSessionFromWire(wire: WireRevokeSession): RevokeSessionResult {
  return {
    revokedCount: wire.revoked_count,
    subscriberId: wire.subscriber_id,
    externalId: wire.external_id,
  };
}

function contentToWire(content: NotificationContent): Record<string, unknown> {
  const wire: Record<string, unknown> = {};
  if (content.title !== undefined) {
    wire.title = content.title;
  }
  if (content.body !== undefined) {
    wire.body = content.body;
  }
  if (content.dataPayload !== undefined) {
    wire.data_payload = content.dataPayload;
  }
  if (content.imageUrl !== undefined) {
    wire.image_url = content.imageUrl;
  }
  return wire;
}

function inAppOverridesToWire(inApp: InAppOverridesInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {};
  if (inApp.category !== undefined) {
    wire.category = inApp.category;
  }
  if (inApp.actionUrl !== undefined) {
    wire.action_url = inApp.actionUrl;
  }
  if (inApp.expiresAt !== undefined) {
    wire.expires_at = inApp.expiresAt;
  }
  return wire;
}

function applySendFields(wire: Record<string, unknown>, input: SendInputBase): void {
  wire.channels = input.channels;
  if (input.priority !== undefined) {
    wire.priority = input.priority;
  }
  if (input.fallbackToSms !== undefined) {
    wire.fallback_to_sms = input.fallbackToSms;
  }
  if (input.scheduledAt !== undefined) {
    wire.scheduled_at = input.scheduledAt;
  }
  if (input.templateVariables !== undefined) {
    wire.template_variables = input.templateVariables;
  }
  if (input.inApp !== undefined) {
    wire.in_app = inAppOverridesToWire(input.inApp);
  }
}

function applySendVariant(
  wire: Record<string, unknown>,
  variant: { content?: NotificationContent; templateId?: string; templateName?: string },
): void {
  if (variant.content !== undefined) {
    wire.content = contentToWire(variant.content);
  }
  if (variant.templateId !== undefined) {
    wire.template_id = variant.templateId;
  }
  if (variant.templateName !== undefined) {
    wire.template_name = variant.templateName;
  }
}

export function notificationSendToWire(input: SendInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {
    subscriber_external_id: input.subscriberExternalId,
  };
  applySendFields(wire, input);
  applySendVariant(wire, input);
  return wire;
}

export function topicSendToWire(input: TopicsSendInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {};
  applySendFields(wire, input);
  applySendVariant(wire, input);
  return wire;
}

export function broadcastToWire(input: BroadcastInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {};
  if (input.audience !== undefined) {
    const audience: Record<string, unknown> = {};
    if (input.audience.type !== undefined) {
      audience.type = input.audience.type;
    }
    wire.audience = audience;
  }
  applySendFields(wire, input);
  applySendVariant(wire, input);
  return wire;
}

export function createSessionToWire(input: CreateSessionInput): Record<string, unknown> {
  const wire: Record<string, unknown> = {
    subscriber_external_id: input.subscriberExternalId,
  };
  if (input.expiresIn !== undefined) {
    wire.expires_in = input.expiresIn;
  }
  if (input.refreshExpiresIn !== undefined) {
    wire.refresh_expires_in = input.refreshExpiresIn;
  }
  return wire;
}

export function revokeSessionToWire(input: RevokeSessionInput): Record<string, unknown> {
  return { subscriber_external_id: input.subscriberExternalId };
}
