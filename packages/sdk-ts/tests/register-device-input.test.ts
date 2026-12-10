// registering with both subscriber identities is rejected at compile time
// registering with neither subscriber identity is rejected at compile time
// register wire drops the subscriber identity key that the input omits
import assert from "node:assert/strict";
import { test } from "node:test";
import type { RegisterDeviceInput } from "../src/index.js";
import { registerDeviceToWire } from "../src/mappers.js";

const withExternalId: RegisterDeviceInput = {
  subscriberExternalId: "user_123",
  platform: "ios",
  pushToken: "push-token-1",
};

const withSubscriberId: RegisterDeviceInput = {
  subscriberId: "sub-1",
  platform: "android",
  pushToken: "push-token-2",
};

// @ts-expect-error
const withBothIdentities: RegisterDeviceInput = { subscriberExternalId: "user_123", subscriberId: "sub-1", platform: "ios", pushToken: "push-token-3" };

// @ts-expect-error
const withNeitherIdentity: RegisterDeviceInput = { platform: "ios", pushToken: "push-token-4" };

test("register wire carries exactly the subscriber identity the input supplies", () => {
  assert.deepEqual(registerDeviceToWire(withExternalId), {
    platform: "ios",
    push_token: "push-token-1",
    subscriber_external_id: "user_123",
  });
  assert.deepEqual(registerDeviceToWire(withSubscriberId), {
    platform: "android",
    push_token: "push-token-2",
    subscriber_id: "sub-1",
  });
});
