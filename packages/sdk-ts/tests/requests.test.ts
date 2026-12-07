// subscribers.list builds the filtered cursor URL and maps next_cursor null to nextCursor null
// subscribers.list maps an absent next_cursor to null and a null data array to an empty array
// subscribers.get hits the detail URL and flattens devices, mapping a null devices array to an empty array
// devices.delete sends DELETE and resolves void on 204
// notifications.get maps delivery summary and deliveries to camelCase
// topics.send encodes the slug in the URL and maps the response to camelCase
// a trailing slash on baseUrl is trimmed before requests are built
// every request carries the authorization header and JSON bodies carry a JSON content type
// in-app session creation and revocation hit their URLs with POST bodies and map camelCase responses
import assert from "node:assert/strict";
import { test } from "node:test";
import { Noti } from "../src/index.js";
import {
  apiKey,
  baseUrl,
  bodyOf,
  createFakeFetch,
  createSleepRecorder,
  deliveryWire,
  deviceWire,
  headersOf,
  jsonStep,
  notificationWire,
  subscriberWire,
  textStep,
} from "./fake.js";

test("subscribers.list builds the filtered cursor URL and maps next_cursor null to nextCursor null", async () => {
  const fake = createFakeFetch([jsonStep({ data: [subscriberWire()], next_cursor: null })]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.subscribers.list({
    externalId: "user_123",
    email: "ada@example.test",
    phoneNumber: "+10000000000",
    cursor: "cur-1",
    limit: 25,
  });
  assert.equal(
    fake.requests[0].url,
    "https://api.example.test/api/v1/subscribers?external_id=user_123&email=ada%40example.test&phone_number=%2B10000000000&cursor=cur-1&limit=25",
  );
  assert.equal(fake.requests[0].init?.method, "GET");
  assert.equal(result.nextCursor, null);
  assert.equal(result.data[0].externalId, "user_123");
});

test("subscribers.list maps an absent next_cursor to null and a null data array to an empty array", async () => {
  const fake = createFakeFetch([jsonStep({ data: null })]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.subscribers.list({});
  assert.deepEqual(result, { data: [], nextCursor: null });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/subscribers");
});

test("subscribers.get hits the detail URL and flattens devices, mapping a null devices array to an empty array", async () => {
  const fake = createFakeFetch([jsonStep({ ...subscriberWire(), devices: null })]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const detail = await noti.subscribers.get("sub-1");
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/subscribers/sub-1");
  assert.equal(fake.requests[0].init?.method, "GET");
  assert.equal(detail.id, "sub-1");
  assert.deepEqual(detail.devices, []);
  const fakeWithDevices = createFakeFetch([jsonStep({ ...subscriberWire(), devices: [deviceWire()] })]);
  const recorderWithDevices = createSleepRecorder();
  const notiWithDevices = new Noti({
    apiKey,
    baseUrl,
    fetch: fakeWithDevices.fetchFn,
    sleep: recorderWithDevices.sleep,
  });
  const withDevices = await notiWithDevices.subscribers.get("sub-1");
  assert.equal(withDevices.devices[0].pushToken, "push-token-1");
  assert.equal(withDevices.devices[0].subscriberId, "sub-1");
});

test("devices.delete sends DELETE and resolves void on 204", async () => {
  const fake = createFakeFetch([textStep("", 204)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.devices.delete("dev-1");
  assert.equal(result, undefined);
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/devices/dev-1");
  assert.equal(fake.requests[0].init?.method, "DELETE");
});

test("notifications.get maps delivery summary and deliveries to camelCase", async () => {
  const wire = {
    ...notificationWire(),
    delivery_summary: { total: 2, pending: 0, sent: 1, delivered: 1, failed: 0 },
    deliveries: [deliveryWire()],
  };
  const fake = createFakeFetch([jsonStep(wire)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const detail = await noti.notifications.get("notif-1");
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/notifications/notif-1");
  assert.deepEqual(detail.deliverySummary, { total: 2, pending: 0, sent: 1, delivered: 1, failed: 0 });
  assert.deepEqual(detail.deliveries, [
    {
      id: "del-1",
      projectId: "proj-1",
      notificationId: "notif-1",
      subscriberId: "sub-1",
      deviceId: "dev-1",
      channel: "push",
      targetAddress: "push-token-1",
      status: "sent",
      providerId: null,
      providerMsgId: "msg-1",
      errorCode: null,
      errorMessage: null,
      retryCount: 1,
      sentAt: "2026-01-01T01:00:00Z",
      deliveredAt: null,
      failedAt: null,
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-01-02T00:00:00Z",
    },
  ]);
  assert.equal(detail.id, "notif-1");
});

test("topics.send encodes the slug in the URL and maps the response to camelCase", async () => {
  const fake = createFakeFetch([
    jsonStep(
      {
        topic_slug: "my topic/x?",
        channels: ["push"],
        subscriber_count: 3,
        notification_ids: ["notif-1", "notif-2"],
      },
      202,
    ),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.topics.send({
    slug: "my topic/x?",
    channels: ["push"],
    content: { title: "News", body: "Hello" },
  });
  assert.equal(
    fake.requests[0].url,
    "https://api.example.test/api/v1/topics/my%20topic%2Fx%3F/send",
  );
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), {
    channels: ["push"],
    content: { title: "News", body: "Hello" },
  });
  assert.deepEqual(result, {
    topicSlug: "my topic/x?",
    channels: ["push"],
    subscriberCount: 3,
    notificationIds: ["notif-1", "notif-2"],
  });
});

test("a trailing slash on baseUrl is trimmed before requests are built", async () => {
  const fake = createFakeFetch([jsonStep({ data: [], next_cursor: null })]);
  const recorder = createSleepRecorder();
  const noti = new Noti({
    apiKey,
    baseUrl: "https://api.example.test///",
    fetch: fake.fetchFn,
    sleep: recorder.sleep,
  });
  await noti.subscribers.list({});
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/subscribers");
});

test("every request carries the authorization header and JSON bodies carry a JSON content type", async () => {
  const fake = createFakeFetch([
    jsonStep(subscriberWire(), 201),
    jsonStep({ data: [], next_cursor: null }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.subscribers.upsert({ externalId: "user_123" });
  await noti.subscribers.list({});
  assert.equal(headersOf(fake.requests[0]).Authorization, `Bearer ${apiKey}`);
  assert.equal(headersOf(fake.requests[0])["Content-Type"], "application/json");
  assert.equal(headersOf(fake.requests[1]).Authorization, `Bearer ${apiKey}`);
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/subscribers");
  assert.equal(fake.requests[0].init?.method, "POST");
});

test("in-app session creation and revocation hit their URLs with POST bodies and map camelCase responses", async () => {
  const fake = createFakeFetch([
    jsonStep({
      access_token: "access-1",
      refresh_token: "refresh-1",
      token_type: "Bearer",
      expires_in: 3600,
      subscriber_id: "sub-1",
      external_id: "user_123",
    }),
    jsonStep({ revoked_count: 2, subscriber_id: "sub-1", external_id: "user_123" }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const session = await noti.inApp.createSession({
    subscriberExternalId: "user_123",
    expiresIn: 600,
    refreshExpiresIn: 7200,
  });
  const revoked = await noti.inApp.revokeSession({ subscriberExternalId: "user_123" });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/in-app/sessions");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), {
    subscriber_external_id: "user_123",
    expires_in: 600,
    refresh_expires_in: 7200,
  });
  assert.equal(session.accessToken, "access-1");
  assert.equal(fake.requests[1].url, "https://api.example.test/api/v1/in-app/sessions/revoke");
  assert.equal(fake.requests[1].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[1]), { subscriber_external_id: "user_123" });
  assert.deepEqual(revoked, { revokedCount: 2, subscriberId: "sub-1", externalId: "user_123" });
});
