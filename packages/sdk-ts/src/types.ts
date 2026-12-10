import type { components } from "./schema.js";

export type WireSubscriber = components["schemas"]["SubscriberResponse"];
export type WireSubscriberDetail = components["schemas"]["SubscriberDetailResponse"];
export type WireDevice = components["schemas"]["DeviceResponse"];
export type WireNotification = components["schemas"]["NotificationResponse"];
export type WireNotificationDetail = components["schemas"]["NotificationDetailResponse"];
export type WireDelivery = components["schemas"]["DeliveryResponse"];
export type WireListSubscribers = components["schemas"]["ListSubscribersBody"];
export type WireTopicsSend = components["schemas"]["TopicsSendResponse"];
export type WireBroadcast = components["schemas"]["BroadcastResponse"];
export type WireListBroadcasts = components["schemas"]["ListBroadcastsBody"];
export type WireSession = components["schemas"]["SessionResponseBody"];
export type WireRevokeSession = components["schemas"]["RevokeSessionResponseBody"];

export type Channel = "push" | "sms" | "in_app";
export type Priority = "high" | "normal";
export type NotificationStatus = "scheduled" | "pending" | "processing" | "completed" | "failed";
export type DeliveryStatus = "pending" | "sent" | "delivered" | "failed";
export type BroadcastStatus = "pending" | "fanning_out" | "completed" | "failed" | "cancelled";

export interface Subscriber {
  id: string;
  projectId: string;
  externalId: string;
  firstName: string | null;
  lastName: string | null;
  email: string | null;
  phoneNumber: string | null;
  timezone: string;
  locale: string;
  data: unknown;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface SubscriberInput {
  externalId: string;
  firstName?: string | null;
  lastName?: string | null;
  email?: string | null;
  phoneNumber?: string | null;
  timezone?: string;
  locale?: string;
  data?: unknown;
  isActive?: boolean;
}

export interface ListSubscribersParams {
  externalId?: string;
  email?: string;
  phoneNumber?: string;
  cursor?: string;
  limit?: number;
}

export interface ListSubscribersResult {
  data: Subscriber[];
  nextCursor: string | null;
}

export interface Device {
  id: string;
  projectId: string;
  subscriberId: string;
  pushToken: string;
  platform: string;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

export type SubscriberDetail = Subscriber & { devices: Device[] };

export type RegisterDeviceInput = {
  platform: string;
  pushToken: string;
} &
  (
    | {
        subscriberExternalId: string;
        subscriberId?: never;
      }
    | {
        subscriberId: string;
        subscriberExternalId?: never;
      }
  );

export interface Notification {
  id: string;
  projectId: string;
  subscriberId: string;
  channels: Channel[];
  priority: Priority;
  status: NotificationStatus;
  fallbackToSms: boolean;
  title: string | null;
  body: string | null;
  dataPayload: Record<string, unknown>;
  imageUrl: string | null;
  templateId: string | null;
  scheduledAt: string | null;
  completedAt: string | null;
  deliveryCount: number;
  successCount: number;
  failureCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface Delivery {
  id: string;
  projectId: string;
  notificationId: string;
  subscriberId: string;
  deviceId: string | null;
  channel: Channel;
  targetAddress: string | null;
  status: DeliveryStatus;
  providerId: string | null;
  providerMsgId: string | null;
  errorCode: string | null;
  errorMessage: string | null;
  retryCount: number;
  sentAt: string | null;
  deliveredAt: string | null;
  failedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface DeliverySummary {
  total: number;
  pending: number;
  sent: number;
  delivered: number;
  failed: number;
}

export type NotificationDetail = Notification & {
  deliverySummary: DeliverySummary;
  deliveries: Delivery[];
};

export interface NotificationContent {
  title?: string;
  body?: string;
  dataPayload?: Record<string, unknown>;
  imageUrl?: string | null;
}

export interface InAppOverridesInput {
  category?: string;
  actionUrl?: string | null;
  expiresAt?: string | null;
}

export interface SendInputBase {
  channels: Channel[];
  priority?: Priority;
  fallbackToSms?: boolean;
  scheduledAt?: string;
  templateVariables?: Record<string, unknown>;
  idempotencyKey?: string;
  inApp?: InAppOverridesInput;
}

export type SendInput = SendInputBase &
  (
    | {
        subscriberExternalId: string;
        content: NotificationContent;
        templateId?: never;
        templateName?: never;
      }
    | {
        subscriberExternalId: string;
        templateId: string;
        content?: never;
        templateName?: never;
      }
    | {
        subscriberExternalId: string;
        templateName: string;
        content?: never;
        templateId?: never;
      }
  );

export type TopicsSendInput = { slug: string } &
  SendInputBase &
  (
    | {
        content: NotificationContent;
        templateId?: never;
        templateName?: never;
      }
    | {
        templateId: string;
        content?: never;
        templateName?: never;
      }
    | {
        templateName: string;
        content?: never;
        templateId?: never;
      }
  );

export interface TopicsSendResult {
  topicSlug: string;
  channels: Channel[];
  subscriberCount: number;
  notificationIds: string[];
}

export interface CreateSessionInput {
  subscriberExternalId: string;
  expiresIn?: number;
  refreshExpiresIn?: number;
}

export interface Session {
  accessToken: string;
  refreshToken: string;
  tokenType: string;
  expiresIn: number;
  subscriberId: string;
  externalId: string;
}

export interface RevokeSessionInput {
  subscriberExternalId: string;
}

export interface RevokeSessionResult {
  revokedCount: number;
  subscriberId: string;
  externalId: string;
}

export interface SubscribersApi {
  upsert(input: SubscriberInput): Promise<Subscriber>;
  list(params?: ListSubscribersParams): Promise<ListSubscribersResult>;
  get(id: string): Promise<SubscriberDetail>;
}

export interface DevicesApi {
  register(input: RegisterDeviceInput): Promise<Device>;
  delete(id: string): Promise<void>;
}

export interface NotificationsApi {
  send(input: SendInput): Promise<Notification>;
  get(id: string): Promise<NotificationDetail>;
}

export interface TopicsApi {
  send(input: TopicsSendInput): Promise<TopicsSendResult>;
}

export interface Broadcast {
  id: string;
  projectId: string;
  audienceType: string;
  channels: Channel[];
  priority: Priority;
  status: BroadcastStatus;
  subscriberCount: number;
  notificationsCreated: number;
  scheduledAt: string | null;
  completedAt: string | null;
  createdAt: string;
  updatedAt: string;
}

export type BroadcastInput = { audience?: { type?: string } } &
  SendInputBase &
  (
    | {
        content: NotificationContent;
        templateId?: never;
        templateName?: never;
      }
    | {
        templateId: string;
        content?: never;
        templateName?: never;
      }
    | {
        templateName: string;
        content?: never;
        templateId?: never;
      }
  );

export interface ListBroadcastsParams {
  cursor?: string;
  limit?: number;
}

export interface ListBroadcastsResult {
  data: Broadcast[];
  nextCursor: string | null;
}

export interface BroadcastsApi {
  create(input: BroadcastInput): Promise<Broadcast>;
  list(params?: ListBroadcastsParams): Promise<ListBroadcastsResult>;
  get(id: string): Promise<Broadcast>;
  cancel(id: string): Promise<Broadcast>;
}

export interface InAppApi {
  createSession(input: CreateSessionInput): Promise<Session>;
  revokeSession(input: RevokeSessionInput): Promise<RevokeSessionResult>;
}
