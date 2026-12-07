// malformed push token is rejected before any HTTP request with invalid-token-format and device deactivation
// payload always carries to/title/body with the message priority and default sound, passes data through, and extracts badge and channelId
// payload priority is high only for a high-priority message and normal otherwise, including empty priority
// payload omits data and image when empty, and ignores an unparseable badge value
// use_fcm_v1 adds useFcmV1=true by default and when true, omits it when false, and preserves an existing endpoint query
// Authorization header carries the access_token secret and is absent when the secret is empty
// success ticket id is read from object data.id and from array data[0].id, and a missing ticket id stays sent with an empty external id
// top-level errors[0] codes map through the fixed table with upstream message preference and exact retry and deactivation flags
// data.status error tickets map through the same fixed table as top-level errors
// HTTP 429 maps to rate-limit-exceeded retryable, HTTP 5xx maps to provider-server-error retryable, and other HTTP errors are terminal
// HTTP 200 with malformed JSON maps to invalid-json-response terminal
// unparseable provider config maps to invalid-provider-config terminal before any HTTP request
// network timeout maps to request-timeout retryable and connection failure maps to connection-error retryable
// cancelled context is the only path that returns a non-nil error instead of a mapped result
// registry validates valid and empty configs, names unknown provider types, and rejects secret fields inside config
// resolve secrets returns present env values, names missing or empty env vars without leaking values, and accepts absent refs
// fake provider records every message under concurrency and returns its configured result and error

package providers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ossydotpy/noti/server/internal/providers"
)

type recordedRequest struct {
	method string
	rawURL string
	query  url.Values
	header http.Header
	body   []byte
}

type recordingUpstream struct {
	mu           sync.Mutex
	requests     []recordedRequest
	statusCode   int
	responseBody string
	delay        time.Duration
}

func (u *recordingUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.requests = append(u.requests, recordedRequest{
		method: r.Method,
		rawURL: r.URL.String(),
		query:  r.URL.Query(),
		header: r.Header.Clone(),
		body:   body,
	})
	u.mu.Unlock()
	if u.delay > 0 {
		select {
		case <-time.After(u.delay):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	status := u.statusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, u.responseBody)
}

func (u *recordingUpstream) recorded() []recordedRequest {
	u.mu.Lock()
	defer u.mu.Unlock()
	requests := make([]recordedRequest, len(u.requests))
	copy(requests, u.requests)
	return requests
}

func validMessage() providers.Message {
	return providers.Message{
		Channel:  "push",
		To:       "ExponentPushToken[abc123XYZ_-]",
		Title:    "Hi",
		Body:     "Hello",
		ImageURL: "https://example.com/img.png",
		Priority: "normal",
		Data:     map[string]string{"badge": "3", "channelId": "chan-1", "custom": "v"},
	}
}

func cfgFor(endpoint string) string {
	encoded, _ := json.Marshal(map[string]string{"endpoint": endpoint})
	return string(encoded)
}

func assertFailedResult(t *testing.T, got providers.Result, wantCode string, wantRetryable, wantDeactivate bool) {
	t.Helper()
	if got.Status != "failed" {
		t.Fatalf("status: got %q, want %q (result %+v)", got.Status, "failed", got)
	}
	if got.ErrorCode != wantCode {
		t.Fatalf("error code: got %q, want %q (result %+v)", got.ErrorCode, wantCode, got)
	}
	if got.Retryable != wantRetryable {
		t.Fatalf("retryable for %q: got %v, want %v", wantCode, got.Retryable, wantRetryable)
	}
	if got.DeactivateDevice != wantDeactivate {
		t.Fatalf("deactivate device for %q: got %v, want %v", wantCode, got.DeactivateDevice, wantDeactivate)
	}
}

func assertSentResult(t *testing.T, got providers.Result, wantExternalID string) {
	t.Helper()
	if got.Status != "sent" {
		t.Fatalf("status: got %q, want %q (result %+v)", got.Status, "sent", got)
	}
	if got.ExternalID != wantExternalID {
		t.Fatalf("external id: got %q, want %q", got.ExternalID, wantExternalID)
	}
	if got.ErrorCode != "" || got.ErrorMessage != "" || got.Retryable || got.DeactivateDevice {
		t.Fatalf("sent result carries error fields: %+v", got)
	}
}

func TestExpoProvider(t *testing.T) {
	provider := providers.NewExpoProvider()
	if provider.Key() != "expo" {
		t.Fatalf("key: got %q, want %q", provider.Key(), "expo")
	}
	if provider.Channel() != "push" {
		t.Fatalf("channel: got %q, want %q", provider.Channel(), "push")
	}
	if provider.ConfigSchema() == nil {
		t.Fatal("config schema is nil")
	}

	t.Run("malformed push token is rejected before any HTTP request with invalid-token-format and device deactivation", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		for _, token := range []string{"", "abc", "ExponentPushToken[]", "ExponentPushToken[has space]", "ExponentPushToken[ok]extra", "exponentPushToken[abc]"} {
			msg := validMessage()
			msg.To = token
			got, err := provider.Send(context.Background(), msg, json.RawMessage(cfgFor(server.URL)), map[string]string{"access_token": "secret-token-123"})
			if err != nil {
				t.Fatalf("token %q: unexpected error %v", token, err)
			}
			assertFailedResult(t, got, "invalid-token-format", false, true)
			if got.ErrorMessage != "invalid-token-format" {
				t.Fatalf("token %q: error message got %q, want %q", token, got.ErrorMessage, "invalid-token-format")
			}
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("payload always carries to/title/body with normal priority for a normal message and default sound, passes data through, and extracts badge and channelId", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "ticket-1")
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		if requests[0].method != http.MethodPost {
			t.Fatalf("method: got %q, want POST", requests[0].method)
		}
		if ct := requests[0].header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("content type: got %q, want application/json", ct)
		}
		var payload map[string]any
		if err := json.Unmarshal(requests[0].body, &payload); err != nil {
			t.Fatalf("payload is not JSON: %v (%s)", err, requests[0].body)
		}
		if payload["to"] != "ExponentPushToken[abc123XYZ_-]" {
			t.Fatalf("payload to: got %v", payload["to"])
		}
		if payload["title"] != "Hi" {
			t.Fatalf("payload title: got %v", payload["title"])
		}
		if payload["body"] != "Hello" {
			t.Fatalf("payload body: got %v", payload["body"])
		}
		if payload["priority"] != "normal" {
			t.Fatalf("payload priority: got %v, want normal", payload["priority"])
		}
		if payload["sound"] != "default" {
			t.Fatalf("payload sound: got %v, want default", payload["sound"])
		}
		if payload["image"] != "https://example.com/img.png" {
			t.Fatalf("payload image: got %v", payload["image"])
		}
		if payload["badge"] != float64(3) {
			t.Fatalf("payload badge: got %v, want 3", payload["badge"])
		}
		if payload["channelId"] != "chan-1" {
			t.Fatalf("payload channelId: got %v, want chan-1", payload["channelId"])
		}
		data, ok := payload["data"].(map[string]any)
		if !ok {
			t.Fatalf("payload data: got %v", payload["data"])
		}
		if data["badge"] != "3" || data["channelId"] != "chan-1" || data["custom"] != "v" || len(data) != 3 {
			t.Fatalf("payload data passthrough: got %v", data)
		}
	})

	t.Run("payload omits data and image when empty, and ignores an unparseable badge value", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		msg := providers.Message{Channel: "push", To: "ExponentPushToken[abc]", Data: map[string]string{"badge": "not-a-number"}}
		got, err := provider.Send(context.Background(), msg, json.RawMessage(cfgFor(server.URL)), nil)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "ticket-1")
		var payload map[string]any
		if err := json.Unmarshal(upstream.recorded()[0].body, &payload); err != nil {
			t.Fatalf("payload is not JSON: %v", err)
		}
		title, hasTitle := payload["title"]
		body, hasBody := payload["body"]
		if !hasTitle || title != "" {
			t.Fatalf("payload title: got %v present=%v, want empty string present", title, hasTitle)
		}
		if !hasBody || body != "" {
			t.Fatalf("payload body: got %v present=%v, want empty string present", body, hasBody)
		}
		if _, present := payload["badge"]; present {
			t.Fatalf("payload badge from unparseable value: got %v, want absent", payload["badge"])
		}
		if _, present := payload["image"]; present {
			t.Fatalf("payload image: got %v, want absent", payload["image"])
		}
		data, ok := payload["data"].(map[string]any)
		if !ok || data["badge"] != "not-a-number" {
			t.Fatalf("payload data: got %v", payload["data"])
		}
		msg.Data = nil
		if _, err := provider.Send(context.Background(), msg, json.RawMessage(cfgFor(server.URL)), nil); err != nil {
			t.Fatalf("send without data: %v", err)
		}
		var second map[string]any
		if err := json.Unmarshal(upstream.recorded()[1].body, &second); err != nil {
			t.Fatalf("payload is not JSON: %v", err)
		}
		if _, present := second["data"]; present {
			t.Fatalf("payload data: got %v, want absent", second["data"])
		}
	})

	t.Run("payload priority is high only for a high-priority message and normal otherwise, including empty priority", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		cases := []struct {
			priority string
			want     string
		}{
			{"normal", "normal"},
			{"high", "high"},
			{"", "normal"},
		}
		for _, tc := range cases {
			msg := validMessage()
			msg.Priority = tc.priority
			if _, err := provider.Send(context.Background(), msg, json.RawMessage(cfgFor(server.URL)), nil); err != nil {
				t.Fatalf("priority %q: send: %v", tc.priority, err)
			}
		}
		requests := upstream.recorded()
		if len(requests) != len(cases) {
			t.Fatalf("upstream saw %d requests, want %d", len(requests), len(cases))
		}
		for i, tc := range cases {
			var payload map[string]any
			if err := json.Unmarshal(requests[i].body, &payload); err != nil {
				t.Fatalf("priority %q: payload is not JSON: %v", tc.priority, err)
			}
			if payload["priority"] != tc.want {
				t.Fatalf("priority %q: payload priority got %v, want %s", tc.priority, payload["priority"], tc.want)
			}
		}
	})

	t.Run("use_fcm_v1 adds useFcmV1=true by default and when true, omits it when false, and preserves an existing endpoint query", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		cases := []struct {
			name    string
			cfg     string
			wantAll bool
			wantFoo string
		}{
			{"default config", cfgFor(server.URL), true, ""},
			{"explicit true", `{"endpoint":"` + server.URL + `","use_fcm_v1":true}`, true, ""},
			{"explicit false", `{"endpoint":"` + server.URL + `","use_fcm_v1":false}`, false, ""},
			{"existing query", `{"endpoint":"` + server.URL + `?foo=bar","use_fcm_v1":true}`, true, "bar"},
		}
		for _, tc := range cases {
			got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(tc.cfg), nil)
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertSentResult(t, got, "ticket-1")
		}
		requests := upstream.recorded()
		if len(requests) != len(cases) {
			t.Fatalf("upstream saw %d requests, want %d", len(requests), len(cases))
		}
		for i, tc := range cases {
			values := requests[i].query.Get("useFcmV1")
			if tc.wantAll && values != "true" {
				t.Fatalf("%s: useFcmV1 got %q, want true (url %s)", tc.name, values, requests[i].rawURL)
			}
			if !tc.wantAll {
				if _, present := requests[i].query["useFcmV1"]; present {
					t.Fatalf("%s: useFcmV1 present with %q, want absent (url %s)", tc.name, values, requests[i].rawURL)
				}
			}
			if tc.wantFoo != "" && requests[i].query.Get("foo") != tc.wantFoo {
				t.Fatalf("%s: foo got %q, want %q", tc.name, requests[i].query.Get("foo"), tc.wantFoo)
			}
		}
	})

	t.Run("Authorization header carries the access_token secret and is absent when the secret is empty", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		if _, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), map[string]string{"access_token": "secret-token-123"}); err != nil {
			t.Fatalf("send with secret: %v", err)
		}
		if _, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), map[string]string{}); err != nil {
			t.Fatalf("send without secret: %v", err)
		}
		requests := upstream.recorded()
		if len(requests) != 2 {
			t.Fatalf("upstream saw %d requests, want 2", len(requests))
		}
		if got := requests[0].header.Get("Authorization"); got != "Bearer secret-token-123" {
			t.Fatalf("authorization with secret: got %q", got)
		}
		if got := requests[1].header.Get("Authorization"); got != "" {
			t.Fatalf("authorization without secret: got %q, want empty", got)
		}
	})

	t.Run("success ticket id is read from object data.id and from array data[0].id, and a missing ticket id stays sent with an empty external id", func(t *testing.T) {
		cases := []struct {
			name         string
			responseBody string
			wantID       string
		}{
			{"object", `{"data":{"id":"ticket-object","status":"ok"}}`, "ticket-object"},
			{"array", `{"data":[{"id":"ticket-array","status":"ok"}]}`, "ticket-array"},
			{"missing", `{"data":{"status":"ok"}}`, ""},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertSentResult(t, got, tc.wantID)
		}
	})

	t.Run("top-level errors[0] codes map through the fixed table with upstream message preference and exact retry and deactivation flags", func(t *testing.T) {
		cases := []struct {
			upstreamCode string
			wantCode     string
			retryable    bool
			deactivate   bool
		}{
			{"DeviceNotRegistered", "registration-token-not-registered", false, true},
			{"InvalidCredentials", "invalid-credentials", false, false},
			{"InvalidExpoPushToken", "invalid-token-format", false, true},
			{"MessageTooBig", "payload-too-large", false, false},
			{"MessageRateExceeded", "rate-limit-exceeded", true, false},
			{"InvalidProvider", "invalid-provider", false, false},
			{"InternalServerError", "provider-server-error", true, false},
			{"SomeNewError", "somenewerror", false, false},
		}
		for _, tc := range cases {
			responseBody := `{"errors":[{"code":"` + tc.upstreamCode + `","message":"upstream says no"}]}`
			upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: responseBody}
			server := httptest.NewServer(upstream)
			got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.upstreamCode, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, tc.deactivate)
			if got.ErrorMessage != "upstream says no" {
				t.Fatalf("%s: error message got %q, want upstream message", tc.upstreamCode, got.ErrorMessage)
			}
		}
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"errors":[{"code":"DeviceNotRegistered"}]}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
		if err != nil {
			t.Fatalf("send without upstream message: %v", err)
		}
		assertFailedResult(t, got, "registration-token-not-registered", false, true)
		if got.ErrorMessage != "registration-token-not-registered" {
			t.Fatalf("error message without upstream message: got %q, want mapped code", got.ErrorMessage)
		}
	})

	t.Run("data.status error tickets map through the same fixed table as top-level errors", func(t *testing.T) {
		cases := []struct {
			upstreamCode string
			wantCode     string
			retryable    bool
			deactivate   bool
		}{
			{"DeviceNotRegistered", "registration-token-not-registered", false, true},
			{"MessageRateExceeded", "rate-limit-exceeded", true, false},
			{"BrandNewCode", "brandnewcode", false, false},
		}
		for _, tc := range cases {
			responseBody := `{"data":{"status":"error","message":"ticket exploded","details":{"error":"` + tc.upstreamCode + `"}}}`
			upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: responseBody}
			server := httptest.NewServer(upstream)
			got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.upstreamCode, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, tc.deactivate)
			if got.ErrorMessage != "ticket exploded" {
				t.Fatalf("%s: error message got %q, want ticket message", tc.upstreamCode, got.ErrorMessage)
			}
			arrayBody := `{"data":[{"status":"error","message":"ticket exploded","details":{"error":"` + tc.upstreamCode + `"}}]}`
			arrayUpstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: arrayBody}
			arrayServer := httptest.NewServer(arrayUpstream)
			arrayGot, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(arrayServer.URL)), nil)
			arrayServer.Close()
			if err != nil {
				t.Fatalf("%s array form: send: %v", tc.upstreamCode, err)
			}
			assertFailedResult(t, arrayGot, tc.wantCode, tc.retryable, tc.deactivate)
			if arrayGot.ErrorMessage != "ticket exploded" {
				t.Fatalf("%s array form: error message got %q, want ticket message", tc.upstreamCode, arrayGot.ErrorMessage)
			}
		}
	})

	t.Run("HTTP 429 maps to rate-limit-exceeded retryable, HTTP 5xx maps to provider-server-error retryable, and other HTTP errors are terminal", func(t *testing.T) {
		cases := []struct {
			status    int
			wantCode  string
			retryable bool
		}{
			{http.StatusTooManyRequests, "rate-limit-exceeded", true},
			{http.StatusInternalServerError, "provider-server-error", true},
			{http.StatusServiceUnavailable, "provider-server-error", true},
			{http.StatusBadRequest, "http-error-400", false},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: `{"detail":"nope"}`}
			server := httptest.NewServer(upstream)
			got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
			server.Close()
			if err != nil {
				t.Fatalf("status %d: send: %v", tc.status, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, false)
			if got.ErrorMessage != tc.wantCode {
				t.Fatalf("status %d: error message got %q, want %q", tc.status, got.ErrorMessage, tc.wantCode)
			}
		}
	})

	t.Run("HTTP 200 with malformed JSON maps to invalid-json-response terminal", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `not-json{`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-json-response", false, false)
	})

	t.Run("unparseable provider config maps to invalid-provider-config terminal before any HTTP request", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := provider.Send(context.Background(), validMessage(), json.RawMessage(`{"endpoint":`), nil)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-provider-config", false, false)
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("network timeout maps to request-timeout retryable and connection failure maps to connection-error retryable", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := &providers.ExpoProvider{HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}}
		got, err := slowProvider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
		if err != nil {
			t.Fatalf("timeout send: %v", err)
		}
		assertFailedResult(t, got, "request-timeout", true, false)

		closed := httptest.NewServer(&recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`})
		closedURL := closed.URL
		closed.Close()
		got, err = provider.Send(context.Background(), validMessage(), json.RawMessage(cfgFor(closedURL)), nil)
		if err != nil {
			t.Fatalf("connection failure send: %v", err)
		}
		assertFailedResult(t, got, "connection-error", true, false)
	})

	t.Run("cancelled context is the only path that returns a non-nil error instead of a mapped result", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":{"id":"ticket-1"}}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := provider.Send(ctx, validMessage(), json.RawMessage(cfgFor(server.URL)), nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled context: got error %v, want context.Canceled", err)
		}
	})

	t.Run("registry validates valid and empty configs, names unknown provider types, and rejects secret fields inside config", func(t *testing.T) {
		registry := providers.Bundled()
		if _, ok := registry.Get("expo"); !ok {
			t.Fatal("bundled registry does not contain expo")
		}
		if _, ok := registry.Get("missing-provider"); ok {
			t.Fatal("registry returned a provider for an unknown key")
		}
		for _, cfg := range []string{"", `{}`, `{"endpoint":"https://example.com/push","use_fcm_v1":false}`} {
			if err := registry.ValidateConfig("expo", json.RawMessage(cfg)); err != nil {
				t.Fatalf("valid cfg %q: %v", cfg, err)
			}
		}
		err := registry.ValidateConfig("missing-provider", json.RawMessage(`{}`))
		if err == nil || !strings.Contains(err.Error(), "missing-provider") {
			t.Fatalf("unknown provider error: got %v, want it to name missing-provider", err)
		}
		for _, cfg := range []string{`{"access_token":"secret"}`, `{"use_fcm_v1":"yes"}`, `{"unknown_field":true}`} {
			if err := registry.ValidateConfig("expo", json.RawMessage(cfg)); err == nil {
				t.Fatalf("cfg %q: got nil error, want validation failure", cfg)
			}
		}
	})

	t.Run("resolve secrets returns present env values, names missing or empty env vars without leaking values, and accepts absent refs", func(t *testing.T) {
		t.Setenv("NOTI_TEST_EXPO_TOKEN", "sentinel-secret-value")
		secrets, err := providers.ResolveSecrets(json.RawMessage(`{"access_token":"NOTI_TEST_EXPO_TOKEN"}`))
		if err != nil {
			t.Fatalf("present env: %v", err)
		}
		if secrets["access_token"] != "sentinel-secret-value" {
			t.Fatalf("resolved secret: got %q", secrets["access_token"])
		}
		_ = os.Unsetenv("NOTI_TEST_MISSING_SECRET")
		_, err = providers.ResolveSecrets(json.RawMessage(`{"access_token":"NOTI_TEST_MISSING_SECRET"}`))
		if err == nil || !strings.Contains(err.Error(), "NOTI_TEST_MISSING_SECRET") {
			t.Fatalf("missing env error: got %v, want it to name NOTI_TEST_MISSING_SECRET", err)
		}
		if strings.Contains(err.Error(), "sentinel-secret-value") {
			t.Fatalf("missing env error leaks a secret value: %v", err)
		}
		t.Setenv("NOTI_TEST_EMPTY_SECRET", "")
		_, err = providers.ResolveSecrets(json.RawMessage(`{"access_token":"NOTI_TEST_EMPTY_SECRET"}`))
		if err == nil || !strings.Contains(err.Error(), "NOTI_TEST_EMPTY_SECRET") {
			t.Fatalf("empty env error: got %v, want it to name NOTI_TEST_EMPTY_SECRET", err)
		}
		for _, refs := range []string{"", `null`, `{}`} {
			resolved, err := providers.ResolveSecrets(json.RawMessage(refs))
			if err != nil {
				t.Fatalf("refs %q: %v", refs, err)
			}
			if len(resolved) != 0 {
				t.Fatalf("refs %q: got %v, want empty map", refs, resolved)
			}
		}
	})

	t.Run("fake provider records every message under concurrency and returns its configured result and error", func(t *testing.T) {
		fake := providers.NewFakeProvider("fake-push", "push")
		if fake.Key() != "fake-push" || fake.Channel() != "push" {
			t.Fatalf("fake identity: got key %q channel %q", fake.Key(), fake.Channel())
		}
		if fake.ConfigSchema() == nil {
			t.Fatal("fake config schema is nil")
		}
		fake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-1"}
		msg := validMessage()
		got, err := fake.Send(context.Background(), msg, nil, nil)
		if err != nil {
			t.Fatalf("fake send: %v", err)
		}
		assertSentResult(t, got, "ext-1")
		sentinel := errors.New("fake boom")
		fake.SendError = sentinel
		if _, err := fake.Send(context.Background(), msg, nil, nil); !errors.Is(err, sentinel) {
			t.Fatalf("fake error: got %v, want sentinel", err)
		}
		fake.SendError = nil
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = fake.Send(context.Background(), msg, nil, nil)
			}()
		}
		wg.Wait()
		messages := fake.Messages()
		if len(messages) != 22 {
			t.Fatalf("recorded messages: got %d, want 22", len(messages))
		}
		if messages[0].To != msg.To || messages[0].Title != msg.Title || messages[0].Data["custom"] != "v" {
			t.Fatalf("first recorded message: got %+v", messages[0])
		}
		messages[0].Data["custom"] = "mutated"
		if fake.Messages()[0].Data["custom"] != "v" {
			t.Fatal("recorded messages are aliased to the accessor copy")
		}
		registry := providers.NewRegistry(fake)
		if err := registry.ValidateConfig("fake-push", json.RawMessage(`{"anything":true}`)); err != nil {
			t.Fatalf("fake registry validate: %v", err)
		}
	})
}
