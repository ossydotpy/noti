// provider identity is arkesel on sms with oracle default endpoints and a non-nil config schema
// phone normalization strips spaces dashes and plus signs, converts a leading zero only when not already prefixed with 233, and otherwise adds no prefix
// send payload carries trimmed sender, message, normalized recipients and sandbox on a POST with api-key and Accept headers
// HTTP 200 returns sent with data[0].id as external id and an empty external id when the id field is absent
// HTTP 200 with unparseable JSON is a terminal invalid-json-response
// non-5xx upstream errors are terminal provider-error carrying the redacted upstream message or the unknown Arkesel fallback
// HTTP 5xx upstream errors are retryable provider-server-error carrying the upstream message
// unparseable provider config is a terminal invalid-provider-config before any HTTP request
// network timeout and refused connections are retryable request-timeout and connection-error results, while a cancelled context returns its error
// config schema requires sender_id of at most 11 characters, allows optional sandbox, and rejects unknown and secret fields
// test connection without an api key fails before any HTTP request with API key is required
// test connection success reports the account balance or unknown, otherwise surfaces the upstream message or an invalid-response fallback
// test connection maps 401 to Invalid API key and other statuses to An error occurred
// test connection maps timeouts and other request failures to Connection timeout and Connection error

package providers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ossydotpy/noti/server/internal/providers"
)

const arkeselTestAPIKey = "arkesel-secret-key-123"

func arkeselConfigJSON(senderID string, sandbox bool) json.RawMessage {
	encoded, _ := json.Marshal(map[string]any{"sender_id": senderID, "sandbox": sandbox})
	return encoded
}

func arkeselProviderForURL(serverURL string) *providers.ArkeselProvider {
	return &providers.ArkeselProvider{BaseURL: serverURL, BalanceURL: serverURL}
}

func arkeselMessageFor(to string) providers.Message {
	return providers.Message{Channel: "sms", To: to, Title: "Hi", Body: "Hello there"}
}

func TestArkeselProvider(t *testing.T) {
	provider := providers.NewArkeselProvider()
	if provider.Key() != "arkesel" {
		t.Fatalf("key: got %q, want %q", provider.Key(), "arkesel")
	}
	if provider.Channel() != "sms" {
		t.Fatalf("channel: got %q, want %q", provider.Channel(), "sms")
	}
	if provider.ConfigSchema() == nil {
		t.Fatal("config schema is nil")
	}
	if provider.BaseURL != "https://sms.arkesel.com/api/v2/sms/send" {
		t.Fatalf("base url: got %q", provider.BaseURL)
	}
	if provider.BalanceURL != "https://sms.arkesel.com/api/v2/clients/balance-details" {
		t.Fatalf("balance url: got %q", provider.BalanceURL)
	}

	t.Run("phone normalization strips spaces dashes and plus signs and converts a leading zero only when not already prefixed with 233", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":[{"id":"msg-1"}]}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := arkeselProviderForURL(server.URL)
		cases := []struct {
			input string
			want  string
		}{
			{"+233 24-123 4567", "233241234567"},
			{"0241234567", "233241234567"},
			{"233241234567", "233241234567"},
			{"241234567", "241234567"},
			{"   0241234567", "233241234567"},
		}
		for _, tc := range cases {
			got, err := testProvider.Send(context.Background(), arkeselMessageFor(tc.input), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			if err != nil {
				t.Fatalf("input %q: send: %v", tc.input, err)
			}
			assertSentResult(t, got, "msg-1")
		}
		requests := upstream.recorded()
		if len(requests) != len(cases) {
			t.Fatalf("upstream saw %d requests, want %d", len(requests), len(cases))
		}
		for i, tc := range cases {
			var payload struct {
				Recipients []string `json:"recipients"`
			}
			if err := json.Unmarshal(requests[i].body, &payload); err != nil {
				t.Fatalf("input %q: payload is not JSON: %v (%s)", tc.input, err, requests[i].body)
			}
			if len(payload.Recipients) != 1 || payload.Recipients[0] != tc.want {
				t.Fatalf("input %q: recipients got %v, want [%s]", tc.input, payload.Recipients, tc.want)
			}
		}
	})

	t.Run("send payload carries trimmed sender message recipients and sandbox on a POST with api-key and Accept headers", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":[{"id":"msg-1"}]}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := arkeselProviderForURL(server.URL)
		secrets := map[string]string{"api_key": arkeselTestAPIKey}
		sends := []struct {
			cfg         json.RawMessage
			wantSandbox bool
		}{
			{arkeselConfigJSON("  MyApp  ", false), false},
			{arkeselConfigJSON("MyApp", true), true},
			{json.RawMessage(`{"sender_id":"MyApp"}`), false},
		}
		for _, send := range sends {
			got, err := testProvider.Send(context.Background(), arkeselMessageFor("0241234567"), send.cfg, secrets)
			if err != nil {
				t.Fatalf("cfg %s: send: %v", send.cfg, err)
			}
			assertSentResult(t, got, "msg-1")
		}
		requests := upstream.recorded()
		if len(requests) != len(sends) {
			t.Fatalf("upstream saw %d requests, want %d", len(requests), len(sends))
		}
		for i, send := range sends {
			if requests[i].method != http.MethodPost {
				t.Fatalf("send %d: method got %q, want POST", i, requests[i].method)
			}
			if got := requests[i].header.Get("api-key"); got != arkeselTestAPIKey {
				t.Fatalf("send %d: api-key header got %q", i, got)
			}
			if got := requests[i].header.Get("Accept"); got != "application/json" {
				t.Fatalf("send %d: Accept header got %q, want application/json", i, got)
			}
			if got := requests[i].header.Get("Content-Type"); got != "application/json" {
				t.Fatalf("send %d: Content-Type header got %q, want application/json", i, got)
			}
			var payload map[string]any
			if err := json.Unmarshal(requests[i].body, &payload); err != nil {
				t.Fatalf("send %d: payload is not JSON: %v (%s)", i, err, requests[i].body)
			}
			if payload["sender"] != "MyApp" {
				t.Fatalf("send %d: sender got %v, want MyApp", i, payload["sender"])
			}
			if payload["message"] != "Hello there" {
				t.Fatalf("send %d: message got %v, want Hello there", i, payload["message"])
			}
			recipients, ok := payload["recipients"].([]any)
			if !ok || len(recipients) != 1 || recipients[0] != "233241234567" {
				t.Fatalf("send %d: recipients got %v, want [233241234567]", i, payload["recipients"])
			}
			sandbox, present := payload["sandbox"]
			if !present || sandbox != send.wantSandbox {
				t.Fatalf("send %d: sandbox got %v present=%v, want %v", i, sandbox, present, send.wantSandbox)
			}
		}
	})

	t.Run("HTTP 200 returns sent with data[0].id and an empty external id when the id field is absent", func(t *testing.T) {
		cases := []struct {
			name         string
			responseBody string
			wantID       string
		}{
			{"with id", `{"data":[{"id":"msg-123"}]}`, "msg-123"},
			{"entry without id field", `{"data":[{}]}`, ""},
			{"empty data", `{"data":[]}`, ""},
			{"no data field", `{"status":"success"}`, ""},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertSentResult(t, got, tc.wantID)
		}
	})

	t.Run("HTTP 200 with unparseable JSON is terminal invalid-json-response", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `not-json{`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-json-response", false, false)
		if got.ErrorMessage != "invalid-json-response" {
			t.Fatalf("error message got %q, want invalid-json-response", got.ErrorMessage)
		}
	})

	t.Run("non-5xx upstream errors are terminal provider-error with upstream message or unknown fallback and secret redaction", func(t *testing.T) {
		cases := []struct {
			name         string
			status       int
			responseBody string
			wantMessage  string
		}{
			{"upstream message", http.StatusBadRequest, `{"message":"bad sender"}`, "bad sender"},
			{"missing message", http.StatusBadRequest, `{}`, "Unknown Arkesel error"},
			{"unparseable body", http.StatusUnprocessableEntity, `not-json`, "Unknown Arkesel error"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertFailedResult(t, got, "provider-error", false, false)
			if got.ErrorMessage != tc.wantMessage {
				t.Fatalf("%s: error message got %q, want %q", tc.name, got.ErrorMessage, tc.wantMessage)
			}
		}
		upstream := &recordingUpstream{statusCode: http.StatusBadRequest, responseBody: fmt.Sprintf(`{"message":"rejected key %s"}`, arkeselTestAPIKey)}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if err != nil {
			t.Fatalf("secret hygiene: send: %v", err)
		}
		assertFailedResult(t, got, "provider-error", false, false)
		if strings.Contains(got.ErrorMessage, arkeselTestAPIKey) {
			t.Fatalf("error message leaks the api key: %q", got.ErrorMessage)
		}
		if got.ErrorMessage != "rejected key ***" {
			t.Fatalf("error message got %q, want redacted upstream message", got.ErrorMessage)
		}
	})

	t.Run("HTTP 5xx upstream errors are retryable provider-server-error with upstream message", func(t *testing.T) {
		cases := []struct {
			status       int
			responseBody string
			wantMessage  string
		}{
			{http.StatusInternalServerError, `{"message":"upstream down"}`, "upstream down"},
			{http.StatusServiceUnavailable, `{}`, "Unknown Arkesel error"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			server.Close()
			if err != nil {
				t.Fatalf("status %d: send: %v", tc.status, err)
			}
			assertFailedResult(t, got, "provider-server-error", true, false)
			if got.ErrorMessage != tc.wantMessage {
				t.Fatalf("status %d: error message got %q, want %q", tc.status, got.ErrorMessage, tc.wantMessage)
			}
		}
	})

	t.Run("unparseable provider config is terminal invalid-provider-config before any HTTP request", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":[{"id":"msg-1"}]}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := arkeselProviderForURL(server.URL).Send(context.Background(), arkeselMessageFor("0241234567"), json.RawMessage(`{"sender_id":`), map[string]string{"api_key": arkeselTestAPIKey})
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-provider-config", false, false)
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("network timeout is retryable request-timeout and refused connection is retryable connection-error", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":[{"id":"msg-1"}]}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := &providers.ArkeselProvider{HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}, BaseURL: server.URL, BalanceURL: server.URL}
		got, err := slowProvider.Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if err != nil {
			t.Fatalf("timeout send: %v", err)
		}
		assertFailedResult(t, got, "request-timeout", true, false)

		closed := httptest.NewServer(&recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`})
		closedURL := closed.URL
		closed.Close()
		got, err = arkeselProviderForURL(closedURL).Send(context.Background(), arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if err != nil {
			t.Fatalf("refused send: %v", err)
		}
		assertFailedResult(t, got, "connection-error", true, false)
	})

	t.Run("cancelled context returns the context error instead of a result", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"data":[{"id":"msg-1"}]}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := arkeselProviderForURL(server.URL).Send(ctx, arkeselMessageFor("0241234567"), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled context: got error %v, want context.Canceled", err)
		}
	})

	t.Run("config schema requires sender_id of at most 11 characters, allows sandbox, and rejects unknown and secret fields", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewArkeselProvider())
		for _, cfg := range []string{`{"sender_id":"MyApp"}`, `{"sender_id":"12345678901"}`, `{"sender_id":"MyApp","sandbox":true}`} {
			if err := registry.ValidateConfig("arkesel", json.RawMessage(cfg)); err != nil {
				t.Fatalf("valid cfg %q: %v", cfg, err)
			}
		}
		for _, cfg := range []string{`{}`, `{"sender_id":"123456789012"}`, `{"sender_id":123}`, `{"sender_id":"MyApp","sandbox":"yes"}`, `{"sender_id":"MyApp","api_key":"secret"}`, `{"sender_id":"MyApp","unknown":true}`} {
			if err := registry.ValidateConfig("arkesel", json.RawMessage(cfg)); err == nil {
				t.Fatalf("invalid cfg %q: got nil error, want validation failure", cfg)
			}
		}
	})

	t.Run("test connection without an api key fails before any HTTP request with API key is required", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"status":"success","data":{"sms_balance":"1"}}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := arkeselProviderForURL(server.URL)
		for _, secrets := range []map[string]string{nil, {}, {"api_key": ""}, {"api_key": "   "}} {
			ok, message := testProvider.TestConnection(context.Background(), arkeselConfigJSON("MyApp", false), secrets)
			if ok || message != "API key is required" {
				t.Fatalf("secrets %v: got (%v, %q), want (false, API key is required)", secrets, ok, message)
			}
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("test connection reports the account balance or unknown on success and surfaces the upstream message or an invalid-response fallback otherwise", func(t *testing.T) {
		cases := []struct {
			name         string
			responseBody string
			wantOK       bool
			wantMessage  string
		}{
			{"string balance", `{"status":"success","data":{"sms_balance":"42.50"}}`, true, "Connection successful. Account balance: 42.50"},
			{"numeric balance", `{"status":"success","data":{"sms_balance":250}}`, true, "Connection successful. Account balance: 250"},
			{"missing balance", `{"status":"success","data":{}}`, true, "Connection successful. Account balance: unknown"},
			{"non-success with message", `{"status":"failed","message":"account locked"}`, false, "account locked"},
			{"non-success without message", `{"status":"failed"}`, false, "Invalid API response"},
			{"unparseable success body", `not-json`, false, "Invalid API response"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			ok, message := arkeselProviderForURL(server.URL).TestConnection(context.Background(), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			requests := upstream.recorded()
			server.Close()
			if ok != tc.wantOK || message != tc.wantMessage {
				t.Fatalf("%s: got (%v, %q), want (%v, %q)", tc.name, ok, message, tc.wantOK, tc.wantMessage)
			}
			if len(requests) != 1 {
				t.Fatalf("%s: upstream saw %d requests, want 1", tc.name, len(requests))
			}
			if requests[0].method != http.MethodGet {
				t.Fatalf("%s: method got %q, want GET", tc.name, requests[0].method)
			}
			if got := requests[0].header.Get("api-key"); got != arkeselTestAPIKey {
				t.Fatalf("%s: api-key header got %q", tc.name, got)
			}
			if got := requests[0].header.Get("Accept"); got != "application/json" {
				t.Fatalf("%s: Accept header got %q, want application/json", tc.name, got)
			}
		}
	})

	t.Run("test connection maps 401 to Invalid API key and other statuses to An error occurred", func(t *testing.T) {
		cases := []struct {
			status      int
			wantMessage string
		}{
			{http.StatusUnauthorized, "Invalid API key"},
			{http.StatusForbidden, "An error occurred"},
			{http.StatusInternalServerError, "An error occurred"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: `{"message":"nope"}`}
			server := httptest.NewServer(upstream)
			ok, message := arkeselProviderForURL(server.URL).TestConnection(context.Background(), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
			server.Close()
			if ok || message != tc.wantMessage {
				t.Fatalf("status %d: got (%v, %q), want (false, %q)", tc.status, ok, message, tc.wantMessage)
			}
		}
	})

	t.Run("test connection maps timeout to Connection timeout and refused connection to Connection error", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{"status":"success","data":{}}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := &providers.ArkeselProvider{HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}, BaseURL: server.URL, BalanceURL: server.URL}
		ok, message := slowProvider.TestConnection(context.Background(), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if ok || message != "Connection timeout" {
			t.Fatalf("timeout: got (%v, %q), want (false, Connection timeout)", ok, message)
		}

		closed := httptest.NewServer(&recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`})
		closedURL := closed.URL
		closed.Close()
		ok, message = arkeselProviderForURL(closedURL).TestConnection(context.Background(), arkeselConfigJSON("MyApp", false), map[string]string{"api_key": arkeselTestAPIKey})
		if ok || message != "Connection error" {
			t.Fatalf("refused: got (%v, %q), want (false, Connection error)", ok, message)
		}
	})
}
