import { HttpClient } from "./http.js";
import {
  createSessionToWire,
  deviceFromWire,
  notificationDetailFromWire,
  notificationFromWire,
  notificationSendToWire,
  registerDeviceToWire,
  revokeSessionFromWire,
  revokeSessionToWire,
  sessionFromWire,
  subscriberDetailFromWire,
  subscriberFromWire,
  subscriberToWire,
  broadcastFromWire,
  broadcastToWire,
  topicSendToWire,
  topicsSendFromWire,
} from "./mappers.js";
import type {
  BroadcastsApi,
  DevicesApi,
  InAppApi,
  ListBroadcastsParams,
  ListSubscribersParams,
  NotificationsApi,
  SubscribersApi,
  TopicsApi,
  WireDevice,
  WireListSubscribers,
  WireNotification,
  WireNotificationDetail,
  WireBroadcast,
  WireListBroadcasts,
  WireRevokeSession,
  WireSession,
  WireSubscriber,
  WireSubscriberDetail,
  WireTopicsSend,
} from "./types.js";

export { NotiError } from "./errors.js";
export type { NotiErrorInit } from "./errors.js";
export type {
  Broadcast,
  BroadcastInput,
  BroadcastStatus,
  BroadcastsApi,
  Channel,
  CreateSessionInput,
  ListBroadcastsResult,
  Delivery,
  DeliveryStatus,
  DeliverySummary,
  Device,
  InAppApi,
  InAppOverridesInput,
  ListBroadcastsParams,
  ListSubscribersParams,
  ListSubscribersResult,
  Notification,
  NotificationContent,
  NotificationStatus,
  NotificationDetail,
  NotificationsApi,
  Priority,
  RegisterDeviceInput,
  RevokeSessionInput,
  RevokeSessionResult,
  SendInput,
  SendInputBase,
  Session,
  Subscriber,
  SubscriberDetail,
  SubscriberInput,
  SubscribersApi,
  TopicsApi,
  TopicsSendInput,
  TopicsSendResult,
} from "./types.js";

export interface NotiOptions {
  apiKey: string;
  baseUrl: string;
  maxRetries?: number;
  fetch?: typeof fetch;
  sleep?: (ms: number) => Promise<void>;
}

export class Noti {
  readonly subscribers: SubscribersApi;
  readonly devices: DevicesApi;
  readonly notifications: NotificationsApi;
  readonly topics: TopicsApi;
  readonly broadcasts: BroadcastsApi;
  readonly inApp: InAppApi;

  constructor(opts: NotiOptions) {
    const http = new HttpClient({
      apiKey: opts.apiKey,
      baseUrl: opts.baseUrl.replace(/\/+$/, ""),
      maxRetries: opts.maxRetries ?? 2,
      fetchFn: opts.fetch ?? globalThis.fetch,
      sleepFn:
        opts.sleep ??
        ((ms: number) =>
          new Promise<void>((resolve) => {
            setTimeout(resolve, ms);
          })),
    });

    this.subscribers = {
      upsert: async (input) => {
        const wire = await http.request<WireSubscriber>({
          method: "POST",
          path: "/api/v1/subscribers",
          body: subscriberToWire(input),
          retryable: false,
        });
        return subscriberFromWire(wire);
      },
      list: async (params: ListSubscribersParams = {}) => {
        const query = new URLSearchParams();
        if (params.externalId !== undefined) {
          query.set("external_id", params.externalId);
        }
        if (params.email !== undefined) {
          query.set("email", params.email);
        }
        if (params.phoneNumber !== undefined) {
          query.set("phone_number", params.phoneNumber);
        }
        if (params.cursor !== undefined) {
          query.set("cursor", params.cursor);
        }
        if (params.limit !== undefined) {
          query.set("limit", String(params.limit));
        }
        const queryString = query.toString();
        const path =
          queryString.length > 0 ? `/api/v1/subscribers?${queryString}` : "/api/v1/subscribers";
        const wire = await http.request<WireListSubscribers>({
          method: "GET",
          path,
          retryable: true,
        });
        return {
          data: (wire.data ?? []).map(subscriberFromWire),
          nextCursor: wire.next_cursor ?? null,
        };
      },
      get: async (id) => {
        const wire = await http.request<WireSubscriberDetail>({
          method: "GET",
          path: `/api/v1/subscribers/${encodeURIComponent(id)}`,
          retryable: true,
        });
        return subscriberDetailFromWire(wire);
      },
    };

    this.devices = {
      register: async (input) => {
        const wire = await http.request<WireDevice>({
          method: "POST",
          path: "/api/v1/devices",
          body: registerDeviceToWire(input),
          retryable: false,
        });
        return deviceFromWire(wire);
      },
      delete: async (id) => {
        await http.request<void>({
          method: "DELETE",
          path: `/api/v1/devices/${encodeURIComponent(id)}`,
          retryable: false,
        });
      },
    };

    this.notifications = {
      send: async (input) => {
        const wire = await http.request<WireNotification>({
          method: "POST",
          path: "/api/v1/notifications/send",
          body: notificationSendToWire(input),
          headers:
            input.idempotencyKey !== undefined
              ? { "Idempotency-Key": input.idempotencyKey }
              : undefined,
          retryable: input.idempotencyKey !== undefined,
        });
        return notificationFromWire(wire);
      },
      get: async (id) => {
        const wire = await http.request<WireNotificationDetail>({
          method: "GET",
          path: `/api/v1/notifications/${encodeURIComponent(id)}`,
          retryable: true,
        });
        return notificationDetailFromWire(wire);
      },
    };

    this.topics = {
      send: async (input) => {
        const wire = await http.request<WireTopicsSend>({
          method: "POST",
          path: `/api/v1/topics/${encodeURIComponent(input.slug)}/send`,
          body: topicSendToWire(input),
          headers:
            input.idempotencyKey !== undefined
              ? { "Idempotency-Key": input.idempotencyKey }
              : undefined,
          retryable: input.idempotencyKey !== undefined,
        });
        return topicsSendFromWire(wire);
      },
    };

    this.broadcasts = {
      create: async (input) => {
        const wire = await http.request<WireBroadcast>({
          method: "POST",
          path: "/api/v1/broadcasts",
          body: broadcastToWire(input),
          headers:
            input.idempotencyKey !== undefined
              ? { "Idempotency-Key": input.idempotencyKey }
              : undefined,
          retryable: input.idempotencyKey !== undefined,
        });
        return broadcastFromWire(wire);
      },
      list: async (params: ListBroadcastsParams = {}) => {
        const query = new URLSearchParams();
        if (params.cursor !== undefined) {
          query.set("cursor", params.cursor);
        }
        if (params.limit !== undefined) {
          query.set("limit", String(params.limit));
        }
        const queryString = query.toString();
        const path = queryString.length > 0 ? `/api/v1/broadcasts?${queryString}` : "/api/v1/broadcasts";
        const wire = await http.request<WireListBroadcasts>({
          method: "GET",
          path,
          retryable: true,
        });
        return {
          data: (wire.data ?? []).map(broadcastFromWire),
          nextCursor: wire.next_cursor ?? null,
        };
      },
      get: async (id) => {
        const wire = await http.request<WireBroadcast>({
          method: "GET",
          path: `/api/v1/broadcasts/${encodeURIComponent(id)}`,
          retryable: true,
        });
        return broadcastFromWire(wire);
      },
      cancel: async (id) => {
        const wire = await http.request<WireBroadcast>({
          method: "POST",
          path: `/api/v1/broadcasts/${encodeURIComponent(id)}/cancel`,
          retryable: false,
        });
        return broadcastFromWire(wire);
      },
    };

    this.inApp = {
      createSession: async (input) => {
        const wire = await http.request<WireSession>({
          method: "POST",
          path: "/api/v1/in-app/sessions",
          body: createSessionToWire(input),
          retryable: false,
        });
        return sessionFromWire(wire);
      },
      revokeSession: async (input) => {
        const wire = await http.request<WireRevokeSession>({
          method: "POST",
          path: "/api/v1/in-app/sessions/revoke",
          body: revokeSessionToWire(input),
          retryable: false,
        });
        return revokeSessionFromWire(wire);
      },
    };
  }
}
