// upsert wire body includes explicit nulls and omits undefined keys
// upsert response maps fields to camelCase preserving data passthrough and null timestamps
// device register wire body maps platform and pushToken and omits undefined subscriber identifiers
// send with content maps content, template variables, and in-app overrides preserving explicit null imageUrl
// send with templateId omits content and templateName from the wire body
// send with templateName omits content and templateId from the wire body
// createSession wire body omits undefined expiries and maps the response to camelCase
import assert from "node:assert/strict";
import { test } from "node:test";
import { Noti } from "../src/index.js";
import {
  apiKey,
  baseUrl,
  bodyOf,
  createFakeFetch,
  createSleepRecorder,
  deviceWire,
  jsonStep,
  notificationWire,
  sessionWire,
  subscriberWire,
} from "./fake.js";

test("upsert wire body includes explicit nulls and omits undefined keys", async () => {
  const fake = createFakeFetch([jsonStep(subscriberWire(), 201)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.subscribers.upsert({
    externalId: "user_123",
    firstName: null,
    email: null,
    phoneNumber: null,
    data: null,
    timezone: "Europe/London",
  });
  const body = bodyOf(fake.requests[0]);
  assert.deepEqual(body, {
    external_id: "user_123",
    first_name: null,
    email: null,
    phone_number: null,
    timezone: "Europe/London",
    data: null,
  });
});

test("upsert response maps fields to camelCase preserving data passthrough and null timestamps", async () => {
  const fake = createFakeFetch([jsonStep(subscriberWire({ archived_at: null, first_name: null }))]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const subscriber = await noti.subscribers.upsert({ externalId: "user_123" });
  assert.deepEqual(subscriber, {
    id: "sub-1",
    projectId: "proj-1",
    externalId: "user_123",
    firstName: null,
    lastName: "Lovelace",
    email: "ada@example.test",
    phoneNumber: "+10000000000",
    timezone: "Europe/London",
    locale: "en-GB",
    data: { tier: "gold" },
    isActive: true,
    archivedAt: null,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-02T00:00:00Z",
  });
});

test("device register wire body maps platform and pushToken and omits undefined subscriber identifiers", async () => {
  const fake = createFakeFetch([jsonStep(deviceWire(), 201)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const device = await noti.devices.register({
    subscriberExternalId: "user_123",
    platform: "ios",
    pushToken: "push-token-1",
  });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/devices");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), {
    subscriber_external_id: "user_123",
    platform: "ios",
    push_token: "push-token-1",
  });
  assert.equal(device.pushToken, "push-token-1");
  assert.equal(device.projectId, "proj-1");
  assert.equal(device.failureCount, 2);
  assert.equal(device.archivedAt, null);
});

test("send with content maps content, template variables, and in-app overrides preserving explicit null imageUrl", async () => {
  const fake = createFakeFetch([jsonStep(notificationWire(), 202)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const notification = await noti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push", "in_app"],
    priority: "high",
    fallbackToSms: true,
    scheduledAt: "2026-02-01T00:00:00Z",
    templateVariables: { name: "Ada" },
    content: { title: "Hi", body: "Hello", dataPayload: { a: 1 }, imageUrl: null },
    inApp: { category: "info", actionUrl: null, expiresAt: null },
  });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/notifications/send");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), {
    subscriber_external_id: "user_123",
    channels: ["push", "in_app"],
    priority: "high",
    fallback_to_sms: true,
    scheduled_at: "2026-02-01T00:00:00Z",
    template_variables: { name: "Ada" },
    content: { title: "Hi", body: "Hello", data_payload: { a: 1 }, image_url: null },
    in_app: { category: "info", action_url: null, expires_at: null },
  });
  assert.equal(notification.deliveryCount, 2);
  assert.equal(notification.successCount, 1);
  assert.equal(notification.fallbackToSms, false);
  assert.equal(notification.dataPayload.deep, true);
  assert.equal(notification.templateId, null);
  assert.equal(notification.scheduledAt, null);
});

test("send with templateId omits content and templateName from the wire body", async () => {
  const fake = createFakeFetch([jsonStep(notificationWire(), 202)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push"],
    templateId: "tpl-1",
    templateVariables: { x: 2 },
  });
  assert.deepEqual(bodyOf(fake.requests[0]), {
    subscriber_external_id: "user_123",
    channels: ["push"],
    template_variables: { x: 2 },
    template_id: "tpl-1",
  });
});

test("send with templateName omits content and templateId from the wire body", async () => {
  const fake = createFakeFetch([jsonStep(notificationWire(), 202)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push"],
    templateName: "welcome",
  });
  assert.deepEqual(bodyOf(fake.requests[0]), {
    subscriber_external_id: "user_123",
    channels: ["push"],
    template_name: "welcome",
  });
});

test("createSession wire body omits undefined expiries and maps the response to camelCase", async () => {
  const fake = createFakeFetch([jsonStep(sessionWire())]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const session = await noti.inApp.createSession({ subscriberExternalId: "user_123" });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/in-app/sessions");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), { subscriber_external_id: "user_123" });
  assert.deepEqual(session, {
    accessToken: "access-1",
    refreshToken: "refresh-1",
    tokenType: "Bearer",
    expiresIn: 3600,
    subscriberId: "sub-1",
    externalId: "user_123",
  });
});
