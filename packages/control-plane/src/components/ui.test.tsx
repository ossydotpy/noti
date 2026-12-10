// api-validation-error-names-failing-fields
// api-error-without-fields-shows-plain-message

import { describe, expect, it } from "vitest";
import { ApiError } from "../api/client";
import { errorMessage } from "./ui";

describe("errorMessage", () => {
  it("names the failing fields of an api validation error", () => {
    const error = new ApiError(422, "validation_failed", "validation failed", {
      secret_env_refs: 'secret env var "TOKEN" for "access_token" is not set or empty',
    });
    expect(errorMessage(error)).toBe(
      'validation failed: secret_env_refs: secret env var "TOKEN" for "access_token" is not set or empty',
    );
  });

  it("shows the plain message when the api error has no fields", () => {
    expect(errorMessage(new ApiError(403, "forbidden", "read-scoped admin key cannot mutate", {}))).toBe(
      "read-scoped admin key cannot mutate",
    );
  });
});
