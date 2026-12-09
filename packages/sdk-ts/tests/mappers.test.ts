// explicit null scalars stay null and passthrough data keeps its own keys
// null list fields map to empty arrays
// upsert wire body includes explicit nulls and omits undefined keys
// send with content maps content, template variables, and in-app overrides preserving explicit null imageUrl
// send with templateId or templateName maps the variant field and omits the other variant fields
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { Noti } from "../src/index.js";
import {
  broadcastFromWire,
  deviceFromWire,
  notificationDetailFromWire,
  notificationFromWire,
  revokeSessionFromWire,
  sessionFromWire,
  subscriberDetailFromWire,
  subscriberFromWire,
  topicsSendFromWire,
} from "../src/mappers.js";
import {
  apiKey,
  baseUrl,
  bodyOf,
  createFakeFetch,
  createSleepRecorder,
  jsonStep,
} from "./fake.js";

const mapperFunctions = {
  subscriber: subscriberFromWire,
  subscriberDetail: subscriberDetailFromWire,
  device: deviceFromWire,
  notification: notificationFromWire,
  notificationDetail: notificationDetailFromWire,
  topicSend: topicsSendFromWire,
  broadcast: broadcastFromWire,
  session: sessionFromWire,
  revoke: revokeSessionFromWire,
};

type MapperName = keyof typeof mapperFunctions;

interface MapperCase {
  name: string;
  mapper: MapperName;
  wire: unknown;
  expected_ts: unknown;
}

function corpusPath(): URL {
  let dir = new URL(".", import.meta.url);
  for (let depth = 0; depth < 6; depth++) {
    const candidate = new URL("fixtures/mappers.json", dir);
    if (existsSync(candidate)) {
      return candidate;
    }
    dir = new URL("..", dir);
  }
  throw new Error("fixtures/mappers.json not found from " + import.meta.url);
}

const corpus = JSON.parse(readFileSync(corpusPath(), "utf8")) as { cases: MapperCase[] };

function caseByName(name: string): MapperCase {
  const found = corpus.cases.find((entry) => entry.name === name);
  if (found === undefined) {
    throw new Error(`missing fixture case: ${name}`);
  }
  return found;
}

for (const entry of corpus.cases) {
  test(`${entry.name} mapping drops or renames a field`, () => {
    const mapper = mapperFunctions[entry.mapper] as (wire: unknown) => unknown;
    assert.deepEqual(mapper(entry.wire), entry.expected_ts);
  });
}

test("upsert wire body includes explicit nulls and omits undefined keys", async () => {
  const fake = createFakeFetch([jsonStep(caseByName("subscriber populated").wire, 201)]);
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
  assert.deepEqual(bodyOf(fake.requests[0]), {
    external_id: "user_123",
    first_name: null,
    email: null,
    phone_number: null,
    timezone: "Europe/London",
    data: null,
  });
});

test("send with content maps content, template variables, and in-app overrides preserving explicit null imageUrl", async () => {
  const fake = createFakeFetch([jsonStep(caseByName("notification populated").wire, 202)]);
  const recorder = createSleepRecorder();
  const noti = new Noti({ apiKey, baseUrl, fetch: fake.fetchFn, sleep: recorder.sleep });
  await noti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push", "in_app"],
    priority: "high",
    fallbackToSms: true,
    scheduledAt: "2026-02-01T00:00:00Z",
    templateVariables: { name: "Ada" },
    content: { title: "Hi", body: "Hello", dataPayload: { a: 1 }, imageUrl: null },
    inApp: { category: "info", actionUrl: null, expiresAt: null },
  });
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
});

test("send with templateId or templateName maps the variant field and omits the other variant fields", async () => {
  const byIdFake = createFakeFetch([jsonStep(caseByName("notification populated").wire, 202)]);
  const byIdRecorder = createSleepRecorder();
  const byIdNoti = new Noti({ apiKey, baseUrl, fetch: byIdFake.fetchFn, sleep: byIdRecorder.sleep });
  await byIdNoti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push"],
    templateId: "tpl-1",
    templateVariables: { x: 2 },
  });
  assert.deepEqual(bodyOf(byIdFake.requests[0]), {
    subscriber_external_id: "user_123",
    channels: ["push"],
    template_variables: { x: 2 },
    template_id: "tpl-1",
  });

  const byNameFake = createFakeFetch([jsonStep(caseByName("notification populated").wire, 202)]);
  const byNameRecorder = createSleepRecorder();
  const byNameNoti = new Noti({ apiKey, baseUrl, fetch: byNameFake.fetchFn, sleep: byNameRecorder.sleep });
  await byNameNoti.notifications.send({
    subscriberExternalId: "user_123",
    channels: ["push"],
    templateName: "welcome",
  });
  assert.deepEqual(bodyOf(byNameFake.requests[0]), {
    subscriber_external_id: "user_123",
    channels: ["push"],
    template_name: "welcome",
  });
});
