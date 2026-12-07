// problem+json errors preserve fields and use detail as the message
// problem+json errors without fields leave fields undefined
// a non-JSON error body becomes http_<status> with the body text as detail
// a non-JSON error detail is sliced to 500 characters
// a network throw becomes network_error with the cause preserved
// the api key never appears in any thrown error string
import assert from "node:assert/strict";
import { test } from "node:test";
import { Noti, NotiError } from "../src/index.js";
import {
  apiKey,
  baseUrl,
  captureError,
  createFakeFetch,
  createSleepRecorder,
  jsonStep,
  textStep,
  throwingStep,
} from "./fake.js";

function problemBody(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    type: "about:blank",
    title: "Validation failed",
    status: 422,
    detail: "platform is invalid",
    code: "validation_failed",
    ...overrides,
  };
}

test("problem+json errors preserve fields and use detail as the message", async () => {
  const fake = createFakeFetch([
    jsonStep(
      problemBody({ fields: { platform: "platform is invalid", push_token: "push_token is required" } }),
      422,
      { "content-type": "application/problem+json" },
    ),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 0 });
  const error = await captureError(noti.subscribers.get("sub-1"));
  assert.ok(error instanceof NotiError);
  const notiError = error as NotiError;
  assert.equal(notiError.status, 422);
  assert.equal(notiError.code, "validation_failed");
  assert.equal(notiError.title, "Validation failed");
  assert.equal(notiError.detail, "platform is invalid");
  assert.equal(notiError.message, "platform is invalid");
  assert.deepEqual(notiError.fields, {
    platform: "platform is invalid",
    push_token: "push_token is required",
  });
  const problem = notiError.problem as Record<string, unknown>;
  assert.equal(problem.code, "validation_failed");
  assert.equal(problem.type, "about:blank");
});

test("problem+json errors without fields leave fields undefined", async () => {
  const fake = createFakeFetch([
    jsonStep(problemBody({ status: 404, title: "Not found", detail: "subscriber not found", code: "not_found" }), 404, {
      "content-type": "application/problem+json",
    }),
  ]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 0 });
  const error = (await captureError(noti.subscribers.get("sub-1"))) as NotiError;
  assert.equal(error.status, 404);
  assert.equal(error.code, "not_found");
  assert.equal(error.fields, undefined);
});

test("a non-JSON error body becomes http_<status> with the body text as detail", async () => {
  const fake = createFakeFetch([textStep("bad gateway exploded", 502)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 0 });
  const error = (await captureError(noti.subscribers.get("sub-1"))) as NotiError;
  assert.ok(error instanceof NotiError);
  assert.equal(error.status, 502);
  assert.equal(error.code, "http_502");
  assert.equal(error.title, "HTTP 502");
  assert.equal(error.detail, "bad gateway exploded");
  assert.equal(error.message, "bad gateway exploded");
});

test("a non-JSON error detail is sliced to 500 characters", async () => {
  const fake = createFakeFetch([textStep("x".repeat(600), 502)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 0 });
  const error = (await captureError(noti.subscribers.get("sub-1"))) as NotiError;
  assert.equal(error.detail.length, 500);
  assert.equal(error.detail, "x".repeat(500));
});

test("a network throw becomes network_error with the cause preserved", async () => {
  const cause = new Error("socket hang up");
  const fake = createFakeFetch([throwingStep(cause)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep, maxRetries: 0 });
  const error = (await captureError(noti.subscribers.get("sub-1"))) as NotiError;
  assert.ok(error instanceof NotiError);
  assert.equal(error.status, 0);
  assert.equal(error.code, "network_error");
  assert.equal(error.title, "Network error");
  assert.equal(error.detail, "socket hang up");
  assert.equal(error.message, "socket hang up");
  assert.strictEqual(error.cause, cause);
});

test("the api key never appears in any thrown error string", async () => {
  const errors: unknown[] = [];
  const problemFake = createFakeFetch([
    jsonStep(problemBody(), 422, { "content-type": "application/problem+json" }),
  ]);
  const problemRecorder = createSleepRecorder();
  const problemNoti = new Noti({
    apiKey,
    baseUrl,
    fetch: problemFake.fetchFn,
    sleep: problemRecorder.sleep,
    maxRetries: 0,
  });
  errors.push(await captureError(problemNoti.subscribers.get("sub-1")));
  const textFake = createFakeFetch([textStep("plain failure", 500)]);
  const textRecorder = createSleepRecorder();
  const textNoti = new Noti({
    apiKey,
    baseUrl,
    fetch: textFake.fetchFn,
    sleep: textRecorder.sleep,
    maxRetries: 0,
  });
  errors.push(await captureError(textNoti.subscribers.get("sub-1")));
  const networkFake = createFakeFetch([throwingStep(new Error(`dial failed for key ${apiKey}`))]);
  const networkRecorder = createSleepRecorder();
  const networkNoti = new Noti({
    apiKey,
    baseUrl,
    fetch: networkFake.fetchFn,
    sleep: networkRecorder.sleep,
    maxRetries: 0,
  });
  errors.push(await captureError(networkNoti.subscribers.get("sub-1")));
  assert.equal(errors.length, 3);
  for (const error of errors) {
    assert.ok(error instanceof NotiError);
    const notiError = error as NotiError;
    const rendered = [notiError.message, notiError.detail, notiError.title, String(notiError)].join("\n");
    assert.equal(rendered.includes(apiKey), false);
  }
});
