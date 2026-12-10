---
name: new-provider
description: Add a notification provider to server/internal/providers. Use when implementing, registering, or testing a push or SMS integration alongside expo, fcm, apns, arkesel, and hubtel.
---

# Add a notification provider

Read `server/internal/providers/providers.go`, then copy the closest existing provider: `expo.go` or `fcm.go` for push, `arkesel.go` or `hubtel.go` for SMS. Change the wire details, keep the result and error vocabulary identical.

## 1. Pin the contract

- Record the provider type, config fields, and secret names in `packages/openapi.yaml` or in the commissioning report before writing code.
- `Channel()` returns an existing delivery channel: `"push"` or `"sms"`, and a provider lives on exactly one of them.

## 2. Implement `providers.Provider`

Create `server/internal/providers/<key>.go` with a struct and `New<Key>Provider()`:

- `Key() string` — the provider type stored in `providers.provider_type`, e.g. `"arkesel"`.
- `Channel() string` — `"push"` or `"sms"`.
- `ConfigSchema() *jsonschema.Schema` — the embedded, compiled schema from step 3.
- `Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error)`.

`Result` semantics:

- Success is `Result{Status: lifecycle.DeliverySent, ExternalID: <upstream id>}`, with empty error fields.
- Failure is built by `failedResult(errorCode, errorMessage, retryable, deactivateDevice)`, which sets `Status: lifecycle.DeliveryFailed`.
- `Retryable` is true for timeouts, connection failures, and HTTP 5xx. Push providers also map HTTP 429 and rate-limit upstream codes to retryable `rate-limit-exceeded`; SMS providers treat every non-5xx status (429 included) as terminal. It is false for config, auth, payload, and invalid-response failures.
- `DeactivateDevice` is true only when upstream reports a permanently invalid device token, e.g. Expo `DeviceNotRegistered`/`InvalidExpoPushToken`, FCM `UNREGISTERED`.
- Return a non-nil `error` only for cancellation (`ctx.Err()`); every upstream failure is a mapped `Result` with a nil error.

## 3. Config schema and secrets

- Add `server/internal/providers/schemas/<key>.json` with `"$schema": "https://json-schema.org/draft/2020-12/schema"`, `"type": "object"`, `"additionalProperties": false`, and `"required"` for non-secret fields. Constraints such as `maxLength`, `minLength`, and `pattern` live here (`schemas/arkesel.json`, `schemas/apns.json`).
- `additionalProperties: false` is what rejects secret fields inside config; `Registry.ValidateConfig` enforces it.
- Embed with `//go:embed schemas/<key>.json` and compile through `compileSchema(document, "<key>-config.json")`, as `expo.go` and `fcm.go` do.
- Secrets arrive as `secret_env_refs` (`{"api_key": "NOTI_ARKESEL_API_KEY"}`) and are resolved by `providers.ResolveSecrets` into a map keyed by the logical name. Read `secrets["api_key"]`; keep endpoints, sender IDs, and flags in config.
- Add the accepted logical secret names to `requiredSecretsByType` in `server/internal/cli/apply.go`. Unknown or missing keys fail `noti apply`.
- Redact secrets from every message that leaves the provider; `secrets["api_key"]` never appears in config, logs, or error text.

## 4. Map upstream failures

- Transport: `ctx.Err()` is returned as the error; timeouts map to `request-timeout` retryable (SMS providers detect them through `isRequestTimeout` in `sms_redact.go`; push providers inline `net.Error.Timeout()` / `context.DeadlineExceeded` checks); other transport failures map to `connection-error` retryable.
- HTTP classes: 5xx maps to `provider-server-error` retryable. Push providers map HTTP 429 to `rate-limit-exceeded` retryable (`expo.go`); SMS providers map every other non-success status, 429 included, to terminal `provider-error`. Push statuses without a specific mapping map to terminal `http-error-<status>`.
- Provider codes: keep a `map[string]<key>ErrorMapping` table translating upstream codes into the shared vocabulary (`registration-token-not-registered`, `invalid-token-format`, `invalid-credentials`, `payload-too-large`, `rate-limit-exceeded`, `provider-server-error`); unknown codes become their lowercased form and are terminal. See `expoErrorMappings` and `fcmErrorMappings`.
- Unparseable 2xx body maps to `invalid-json-response` terminal; unparseable config maps to `invalid-provider-config` terminal before any HTTP request.
- Sanitize error text with `redactSecrets(text, secretValues...)` from `sms_redact.go` and truncate upstream bodies to 200 runes (`truncateHubtelBody` in `hubtel.go`). Never place a raw secret, Authorization header, or unbounded body in `ErrorMessage`.

## 5. Client and context

- Give the struct `HTTPClient *http.Client` and a package default `default<Key>HTTPClient` so tests inject a short timeout. Expo, FCM, Arkesel, and Hubtel expose it through an `httpClient()` accessor; APNs resolves it through `clientFor(baseURL)`.
- Build every request with `http.NewRequestWithContext(ctx, ...)`. Existing defaults are 10s for SMS and 27s for push.
- `Send` returns `(Result{}, ctx.Err())` for cancellation and a retryable result for timeouts.

## 6. Register and confirm pick-up

- Add `New<Key>Provider()` to `Bundled()` in `providers.go`.
- `noti apply`, `noti provider test`, `noti status`, and delivery execution resolve providers from that registry.
- `internal/jobs/process.go` creates deliveries per channel; `internal/jobs/helpers.go#pickProvider` selects an active provider through `ListActiveProvidersForChannel`; `internal/jobs/execute.go` loads it by `provider_type` and calls `Send`. A provider with a matching `Channel()` is picked up with no job change.
- Implement `TestConnection(ctx context.Context, cfg json.RawMessage, secrets map[string]string) (bool, string)` when upstream exposes a balance or validate endpoint (`arkesel.go`, `hubtel.go`, `fcm.go`). `noti provider test` type-asserts `providers.Tester`.

## 7. Tests

Create `server/internal/providers/<key>_test.go` in package `providers_test`. Open it with the failure-mode header: one line per mode, nothing else. Reuse `recordingUpstream`, `assertSentResult`, and `assertFailedResult` from `expo_test.go`.

Cover the modes this provider exposes — the existing provider tests are the inventory to mirror:

- identity: `Key`, `Channel`, non-nil `ConfigSchema`, default endpoints
- payload shape: method, URL, headers, JSON fields, channel transforms (phone normalization, priority, data flags), and omission cases
- success: external id from each upstream response shape, empty external id when absent
- error table: every mapped upstream code with exact error code and retry/deactivate flags, plus an unknown code
- HTTP classes: 429, 5xx, other statuses; upstream message versus fallback message
- timeout against a delayed `recordingUpstream`, and a closed connection (`connection-error`)
- secret leak: an upstream body echoing the secret must not appear in `Result.ErrorMessage`
- invalid config: unparseable JSON yields `invalid-provider-config` with zero upstream requests
- config schema: valid variants accepted; missing, oversized, and secret fields rejected through `Registry.ValidateConfig`
- `TestConnection` when implemented: missing secret, success message, 401 and other statuses, timeout, refused connection
- cancellation: `Send` returns `context.Canceled` and no result

## 8. Verify

From `server/`:

```sh
GOFLAGS=-mod=vendor go vet ./internal/providers/
GOFLAGS=-mod=vendor go test -race ./internal/providers/
GOFLAGS=-mod=vendor go build ./...
```

When the change touches `requiredSecretsByType`, also run `GOFLAGS=-mod=vendor go test ./internal/cli/...` and exercise `noti apply --dry-run` against a provider fixture.
