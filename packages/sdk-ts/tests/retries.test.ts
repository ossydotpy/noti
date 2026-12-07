// a GET that fails with 500 then succeeds is retried once with a recorded sleep
// a GET that fails with 429 honours the Retry-After header through the injected sleep
// a GET that fails with 400 is not retried
// a GET network throw is retried and then succeeds
// a send without an idempotency key is not retried on 500
// a send with an idempotency key is retried on 500 and sends the header on every attempt
// a session mint is not retried on 500
// exhausted retries throw the last error after 1 plus maxRetries attempts
import assert from "node:assert/strict";
import { test } from "node:test";
import { Noti, NotiError } from "../src/index.js";
import {
  apiKey,
  baseUrl,
  captureError,
  createFakeFetch,
  createSleepRecorder,
  headersOf,
  jsonStep,
  notificationWire,
  sessionWire,
  subscriberWire,
  textStep,
  throwingStep,
} from "./fake.js";

function serverProblem(detail: string): Record<string, unknown> {
  return {
    type: "about:blank",
    title: "Internal error",
    status: 500,
    detail,
    code: "internal_error",
  };
}

test("a GET that fails with 500 then succeeds is retried once with a recorded sleep", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("boom"), 500, { "content-type": "application/problem+json" }),
    jsonStep({ data: [subscriberWire()], next_cursor: "cur-2" }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const result = await noti.subscribers.list({});
  assert.equal(result.nextCursor, "cur-2");
  assert.equal(result.data[0].id, "sub-1");
  assert.equal(fake.requests.length, 2);
  assert.equal(recorder.delays.length, 1);
  assert.ok(recorder.delays[0] >= 100);
  assert.ok(recorder.delays[0] < 200);
});

test("a GET that fails with 429 honours the Retry-After header through the injected sleep", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("slow down"), 429, {
      "content-type": "application/problem+json",
      "retry-after": "2",
    }),
    jsonStep({ data: [], next_cursor: null }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.subscribers.list({});
  assert.equal(fake.requests.length, 2);
  assert.equal(recorder.delays.length, 1);
  assert.ok(recorder.delays[0] >= 2000);
});

test("a GET that fails with 400 is not retried", async () => {
  const fake = createFakeFetch([
    jsonStep({ ...serverProblem("bad request"), status: 400, code: "bad_request" }, 400, {
      "content-type": "application/problem+json",
    }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const error = (await captureError(noti.subscribers.list({}))) as NotiError;
  assert.equal(error.status, 400);
  assert.equal(fake.requests.length, 1);
  assert.deepEqual(recorder.delays, []);
});

test("a GET network throw is retried and then succeeds", async () => {
  const fake = createFakeFetch([
    throwingStep(new Error("connection reset")),
    jsonStep({ data: [], next_cursor: null }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.subscribers.list({});
  assert.equal(fake.requests.length, 2);
  assert.equal(recorder.delays.length, 1);
});

test("a send without an idempotency key is not retried on 500", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("boom"), 500, { "content-type": "application/problem+json" }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const error = (await captureError(
    noti.notifications.send({
      subscriberExternalId: "user_123",
      channels: ["push"],
      content: { title: "Hi", body: "Hello" },
    }),
  )) as NotiError;
  assert.equal(error.status, 500);
  assert.equal(fake.requests.length, 1);
  assert.deepEqual(recorder.delays, []);
  assert.equal(headersOf(fake.requests[0])["Idempotency-Key"], undefined);
});

test("a send with an idempotency key is retried on 500 and sends the header on every attempt", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("boom"), 500, { "content-type": "application/problem+json" }),
    jsonStep(notificationWire(), 202),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const notification = await noti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push"],
    content: { title: "Hi", body: "Hello" },
    idempotencyKey: "send-key-1",
  });
  assert.equal(notification.id, "notif-1");
  assert.equal(fake.requests.length, 2);
  assert.equal(recorder.delays.length, 1);
  assert.equal(headersOf(fake.requests[0])["Idempotency-Key"], "send-key-1");
  assert.equal(headersOf(fake.requests[1])["Idempotency-Key"], "send-key-1");
  assert.equal(String(fake.requests[0].init?.body).includes("send-key-1"), false);
  assert.equal(String(fake.requests[1].init?.body).includes("send-key-1"), false);
});

test("a session mint is not retried on 500", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("boom"), 500, { "content-type": "application/problem+json" }),
    jsonStep(sessionWire()),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  const error = (await captureError(
    noti.inApp.createSession({ subscriberExternalId: "user_123" }),
  )) as NotiError;
  assert.equal(error.code, "internal_error");
  assert.equal(fake.requests.length, 1);
  assert.deepEqual(recorder.delays, []);
});

test("exhausted retries throw the last error after 1 plus maxRetries attempts", async () => {
  const fake = createFakeFetch([
    jsonStep(serverProblem("first"), 500, { "content-type": "application/problem+json" }),
    textStep("second failure", 502),
    jsonStep({ ...serverProblem("third"), status: 503 }, 503, {
      "content-type": "application/problem+json",
    }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 2 });
  const error = (await captureError(noti.subscribers.list({}))) as NotiError;
  assert.ok(error instanceof NotiError);
  assert.equal(error.status, 503);
  assert.equal(error.detail, "third");
  assert.equal(fake.requests.length, 3);
  assert.equal(recorder.delays.length, 2);
});
