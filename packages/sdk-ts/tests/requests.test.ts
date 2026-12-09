// subscribers.list builds the filtered cursor URL and maps next_cursor null to nextCursor null
// topics.send encodes the slug in the URL and maps the response to camelCase
// broadcasts.create posts to /broadcasts with the audience and maps the response to camelCase
// broadcasts.list builds the cursor URL and broadcasts.cancel posts to the cancel URL
// every request carries the authorization header and JSON bodies carry a JSON content type
// in-app session revocation hits the revoke URL with a POST body and maps the camelCase response
import assert from "node:assert/strict";
import { test } from "node:test";
import { Noti } from "../src/index.js";
import {
  apiKey,
  baseUrl,
  bodyOf,
  createFakeFetch,
  createSleepRecorder,
  headersOf,
  jsonStep,
  subscriberWire,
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

test("broadcasts.create posts to /broadcasts with the audience and maps the response to camelCase", async () => {
  const fake = createFakeFetch([
    jsonStep(
      {
        id: "bc-1",
        project_id: "proj-1",
        audience_type: "all",
        channels: ["in_app"],
        priority: "normal",
        status: "pending",
        subscriber_count: 42,
        notifications_created: 0,
        scheduled_at: null,
        completed_at: null,
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      },
      202,
    ),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.broadcasts.create({
    audience: { type: "all" },
    channels: ["in_app"],
    content: { title: "T", body: "B" },
  });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/broadcasts");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), {
    audience: { type: "all" },
    channels: ["in_app"],
    content: { title: "T", body: "B" },
  });
  assert.equal(result.id, "bc-1");
  assert.equal(result.audienceType, "all");
  assert.equal(result.subscriberCount, 42);
  assert.equal(result.notificationsCreated, 0);
});

test("broadcasts.list builds the cursor URL and broadcasts.cancel posts to the cancel URL", async () => {
  const wire = {
    id: "bc-1",
    project_id: "proj-1",
    audience_type: "all",
    channels: ["in_app"],
    priority: "normal",
    status: "pending",
    subscriber_count: 42,
    notifications_created: 0,
    scheduled_at: null,
    completed_at: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
  const fake = createFakeFetch([jsonStep({ data: [wire], next_cursor: "cur-1" }), jsonStep({ ...wire, status: "cancelled" })]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const list = await noti.broadcasts.list({ cursor: "cur-0", limit: 1 });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/broadcasts?cursor=cur-0&limit=1");
  assert.equal(list.nextCursor, "cur-1");
  assert.equal(list.data[0].id, "bc-1");
  const cancelled = await noti.broadcasts.cancel("bc-1");
  assert.equal(fake.requests[1].url, "https://api.example.test/api/v1/broadcasts/bc-1/cancel");
  assert.equal(fake.requests[1].init?.method, "POST");
  assert.equal(cancelled.status, "cancelled");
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

test("in-app session revocation hits the revoke URL with a POST body and maps the camelCase response", async () => {
  const fake = createFakeFetch([
    jsonStep({ revoked_count: 2, subscriber_id: "sub-1", external_id: "user_123" }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const revoked = await noti.inApp.revokeSession({ subscriberExternalId: "user_123" });
  assert.equal(fake.requests[0].url, "https://api.example.test/api/v1/in-app/sessions/revoke");
  assert.equal(fake.requests[0].init?.method, "POST");
  assert.deepEqual(bodyOf(fake.requests[0]), { subscriber_external_id: "user_123" });
  assert.deepEqual(revoked, { revokedCount: 2, subscriberId: "sub-1", externalId: "user_123" });
});
