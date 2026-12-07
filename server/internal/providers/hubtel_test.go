// provider identity is hubtel on sms with oracle default endpoints and a non-nil config schema
// phone formatting passes through a leading plus, converts a leading zero, prefixes a bare 233 number with plus, and prefixes other numbers with +233
// send issues a GET carrying clientid, clientsecret, from, to and content query parameters with proper encoding
// HTTP 201 returns sent with an empty external id
// HTTP 5xx upstream errors are retryable provider-server-error and other non-201 errors are terminal provider-error
// upstream error bodies are redacted and truncated in the Hubtel error message so neither credential value appears
// network timeout and refused connections are retryable request-timeout and connection-error results without secret or URL text, while a cancelled context returns its error
// unparseable provider config is a terminal invalid-provider-config before any HTTP request
// config schema requires a non-empty sender_id and rejects unknown and secret fields
// test connection without both credentials fails before any HTTP request
// test connection sends Basic credentials for client id and secret with limit 1 and maps 200 to success and 401 to Invalid credentials
// test connection maps other statuses to an API error HTTP code and timeouts and request failures to Connection timeout and Connection error

package providers_test

import (
	"context"
	"encoding/base64"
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

const hubtelTestClientID = "hubtel-client-id-123"

const hubtelTestClientSecret = "hubtel-client-secret-456"

func hubtelConfigJSON(senderID string) json.RawMessage {
	encoded, _ := json.Marshal(map[string]any{"sender_id": senderID})
	return encoded
}

func hubtelProviderForURL(serverURL string) *providers.HubtelProvider {
	return &providers.HubtelProvider{BaseURL: serverURL, MessagesURL: serverURL}
}

func hubtelTestSecrets() map[string]string {
	return map[string]string{"client_id": hubtelTestClientID, "client_secret": hubtelTestClientSecret}
}

func hubtelMessageFor(to, body string) providers.Message {
	return providers.Message{Channel: "sms", To: to, Title: "Hi", Body: body}
}

func TestHubtelProvider(t *testing.T) {
	provider := providers.NewHubtelProvider()
	if provider.Key() != "hubtel" {
		t.Fatalf("key: got %q, want %q", provider.Key(), "hubtel")
	}
	if provider.Channel() != "sms" {
		t.Fatalf("channel: got %q, want %q", provider.Channel(), "sms")
	}
	if provider.ConfigSchema() == nil {
		t.Fatal("config schema is nil")
	}
	if provider.BaseURL != "https://sms.hubtel.com/v1/messages/send" {
		t.Fatalf("base url: got %q", provider.BaseURL)
	}
	if provider.MessagesURL != "https://sms.hubtel.com/v1/messages" {
		t.Fatalf("messages url: got %q", provider.MessagesURL)
	}

	t.Run("phone formatting passes through a leading plus, converts a leading zero, prefixes a bare 233 number with plus, and prefixes other numbers with +233", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusCreated, responseBody: ``}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := hubtelProviderForURL(server.URL)
		cases := []struct {
			input string
			want  string
		}{
			{"+233241234567", "+233241234567"},
			{"0241234567", "+233241234567"},
			{"233555000111", "+233555000111"},
			{"555000111", "+233555000111"},
		}
		for _, tc := range cases {
			got, err := testProvider.Send(context.Background(), hubtelMessageFor(tc.input, "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
			if err != nil {
				t.Fatalf("input %q: send: %v", tc.input, err)
			}
			assertSentResult(t, got, "")
		}
		requests := upstream.recorded()
		if len(requests) != len(cases) {
			t.Fatalf("upstream saw %d requests, want %d", len(requests), len(cases))
		}
		for i, tc := range cases {
			if got := requests[i].query.Get("to"); got != tc.want {
				t.Fatalf("input %q: to got %q, want %q", tc.input, got, tc.want)
			}
		}
	})

	t.Run("send issues a GET carrying clientid clientsecret from to and content query parameters with proper encoding", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusCreated, responseBody: ``}
		server := httptest.NewServer(upstream)
		defer server.Close()
		body := "Hello & welcome + now"
		got, err := hubtelProviderForURL(server.URL).Send(context.Background(), hubtelMessageFor("0241234567", body), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "")
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		request := requests[0]
		if request.method != http.MethodGet {
			t.Fatalf("method got %q, want GET", request.method)
		}
		if got := request.query.Get("clientid"); got != hubtelTestClientID {
			t.Fatalf("clientid got %q, want %q", got, hubtelTestClientID)
		}
		clientSecretValues, present := request.query["clientsecret"]
		if !present || len(clientSecretValues) != 1 || clientSecretValues[0] != hubtelTestClientSecret {
			t.Fatalf("clientsecret got %v present=%v, want the secret present exactly once", clientSecretValues, present)
		}
		if got := request.query.Get("from"); got != "MyApp" {
			t.Fatalf("from got %q, want MyApp", got)
		}
		if got := request.query.Get("to"); got != "+233241234567" {
			t.Fatalf("to got %q, want +233241234567", got)
		}
		if got := request.query.Get("content"); got != body {
			t.Fatalf("content got %q, want %q", got, body)
		}
	})

	t.Run("HTTP 201 returns sent with an empty external id", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusCreated, responseBody: `{"MessageId":"ignored"}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := hubtelProviderForURL(server.URL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "")
	})

	t.Run("HTTP 5xx upstream errors are retryable provider-server-error and other non-201 errors are terminal provider-error", func(t *testing.T) {
		cases := []struct {
			status        int
			responseBody  string
			wantCode      string
			wantRetryable bool
			wantMessage   string
		}{
			{http.StatusInternalServerError, "upstream exploded", "provider-server-error", true, "Hubtel error: 500 upstream exploded"},
			{http.StatusServiceUnavailable, "upstream down", "provider-server-error", true, "Hubtel error: 503 upstream down"},
			{http.StatusBadRequest, "bad request body", "provider-error", false, "Hubtel error: 400 bad request body"},
			{http.StatusOK, "not created", "provider-error", false, "Hubtel error: 200 not created"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := hubtelProviderForURL(server.URL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
			server.Close()
			if err != nil {
				t.Fatalf("status %d: send: %v", tc.status, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.wantRetryable, false)
			if got.ErrorMessage != tc.wantMessage {
				t.Fatalf("status %d: error message got %q, want %q", tc.status, got.ErrorMessage, tc.wantMessage)
			}
		}
	})

	t.Run("upstream error bodies are redacted and truncated so neither credential value appears in the Hubtel error message", func(t *testing.T) {
		leakBody := fmt.Sprintf("leak %s and %s end", hubtelTestClientSecret, hubtelTestClientID)
		upstream := &recordingUpstream{statusCode: http.StatusBadRequest, responseBody: leakBody}
		server := httptest.NewServer(upstream)
		got, err := hubtelProviderForURL(server.URL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		server.Close()
		if err != nil {
			t.Fatalf("secret hygiene: send: %v", err)
		}
		assertFailedResult(t, got, "provider-error", false, false)
		if strings.Contains(got.ErrorMessage, hubtelTestClientSecret) {
			t.Fatalf("error message leaks the client secret: %q", got.ErrorMessage)
		}
		if strings.Contains(got.ErrorMessage, hubtelTestClientID) {
			t.Fatalf("error message leaks the client id: %q", got.ErrorMessage)
		}
		if !strings.Contains(got.ErrorMessage, "***") {
			t.Fatalf("error message got %q, want a redaction marker", got.ErrorMessage)
		}
		if !strings.HasPrefix(got.ErrorMessage, "Hubtel error: 400 ") {
			t.Fatalf("error message got %q, want the Hubtel error prefix", got.ErrorMessage)
		}

		longUpstream := &recordingUpstream{statusCode: http.StatusBadRequest, responseBody: strings.Repeat("x", 250)}
		longServer := httptest.NewServer(longUpstream)
		defer longServer.Close()
		got, err = hubtelProviderForURL(longServer.URL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("truncation: send: %v", err)
		}
		assertFailedResult(t, got, "provider-error", false, false)
		wantLength := len("Hubtel error: 400 ") + 200
		if len(got.ErrorMessage) != wantLength {
			t.Fatalf("truncated error message length got %d, want %d (%q)", len(got.ErrorMessage), wantLength, got.ErrorMessage)
		}
		if strings.Contains(got.ErrorMessage, strings.Repeat("x", 201)) {
			t.Fatalf("error message was not truncated to 200 body characters: %q", got.ErrorMessage)
		}
	})

	t.Run("network timeout and refused connections are retryable without secret or URL text and a cancelled context returns its error", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusCreated, responseBody: ``, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := &providers.HubtelProvider{HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}, BaseURL: server.URL, MessagesURL: server.URL}
		got, err := slowProvider.Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("timeout send: %v", err)
		}
		assertFailedResult(t, got, "request-timeout", true, false)
		if got.ErrorMessage != "request-timeout" {
			t.Fatalf("timeout error message got %q, want request-timeout", got.ErrorMessage)
		}
		for _, leaked := range []string{hubtelTestClientSecret, hubtelTestClientID, "clientsecret", "clientid", server.URL} {
			if strings.Contains(got.ErrorMessage, leaked) {
				t.Fatalf("timeout error message leaks %q: %q", leaked, got.ErrorMessage)
			}
		}

		closed := httptest.NewServer(&recordingUpstream{statusCode: http.StatusCreated, responseBody: ``})
		closedURL := closed.URL
		closed.Close()
		got, err = hubtelProviderForURL(closedURL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("refused send: %v", err)
		}
		assertFailedResult(t, got, "connection-error", true, false)
		if got.ErrorMessage != "connection-error" {
			t.Fatalf("refused error message got %q, want connection-error", got.ErrorMessage)
		}
		for _, leaked := range []string{hubtelTestClientSecret, hubtelTestClientID, "clientsecret", "clientid", closedURL} {
			if strings.Contains(got.ErrorMessage, leaked) {
				t.Fatalf("refused error message leaks %q: %q", leaked, got.ErrorMessage)
			}
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err = hubtelProviderForURL(server.URL).Send(ctx, hubtelMessageFor("0241234567", "Hello"), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled context: got error %v, want context.Canceled", err)
		}
	})

	t.Run("unparseable provider config is terminal invalid-provider-config before any HTTP request", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusCreated, responseBody: ``}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := hubtelProviderForURL(server.URL).Send(context.Background(), hubtelMessageFor("0241234567", "Hello"), json.RawMessage(`{"sender_id":`), hubtelTestSecrets())
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-provider-config", false, false)
		if strings.Contains(got.ErrorMessage, hubtelTestClientSecret) {
			t.Fatalf("error message leaks the client secret: %q", got.ErrorMessage)
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("config schema requires a non-empty sender_id and rejects unknown and secret fields", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewHubtelProvider())
		for _, cfg := range []string{`{"sender_id":"MyApp"}`, `{"sender_id":"A longer sender"}`} {
			if err := registry.ValidateConfig("hubtel", json.RawMessage(cfg)); err != nil {
				t.Fatalf("valid cfg %q: %v", cfg, err)
			}
		}
		for _, cfg := range []string{`{}`, `{"sender_id":""}`, `{"sender_id":42}`, `{"sender_id":"MyApp","client_id":"id"}`, `{"sender_id":"MyApp","client_secret":"secret"}`, `{"sender_id":"MyApp","unknown":true}`} {
			if err := registry.ValidateConfig("hubtel", json.RawMessage(cfg)); err == nil {
				t.Fatalf("invalid cfg %q: got nil error, want validation failure", cfg)
			}
		}
	})

	t.Run("test connection without both credentials fails before any HTTP request", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := hubtelProviderForURL(server.URL)
		for _, secrets := range []map[string]string{
			nil,
			{},
			{"client_id": hubtelTestClientID},
			{"client_secret": hubtelTestClientSecret},
			{"client_id": "", "client_secret": hubtelTestClientSecret},
			{"client_id": hubtelTestClientID, "client_secret": ""},
		} {
			ok, message := testProvider.TestConnection(context.Background(), hubtelConfigJSON("MyApp"), secrets)
			if ok || message != "Client ID and Client Secret are required" {
				t.Fatalf("secrets %v: got (%v, %q), want (false, Client ID and Client Secret are required)", secrets, ok, message)
			}
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("test connection sends Basic credentials for client id and secret with limit 1 and maps 200 to success", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`}
		server := httptest.NewServer(upstream)
		defer server.Close()
		ok, message := hubtelProviderForURL(server.URL).TestConnection(context.Background(), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if !ok || message != "Connection successful. Credentials are valid." {
			t.Fatalf("got (%v, %q), want (true, Connection successful. Credentials are valid.)", ok, message)
		}
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		if requests[0].method != http.MethodGet {
			t.Fatalf("method got %q, want GET", requests[0].method)
		}
		if got := requests[0].query.Get("limit"); got != "1" {
			t.Fatalf("limit got %q, want 1", got)
		}
		authorization := requests[0].header.Get("Authorization")
		if !strings.HasPrefix(authorization, "Basic ") {
			t.Fatalf("authorization got %q, want a Basic header", authorization)
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(authorization, "Basic "))
		if err != nil {
			t.Fatalf("authorization is not valid base64: %v", err)
		}
		if string(decoded) != hubtelTestClientID+":"+hubtelTestClientSecret {
			t.Fatalf("decoded authorization got %q, want client id and secret joined by a colon", decoded)
		}
	})

	t.Run("test connection maps 401 to Invalid credentials and other statuses to an API error HTTP code", func(t *testing.T) {
		cases := []struct {
			status      int
			wantMessage string
		}{
			{http.StatusUnauthorized, "Invalid credentials"},
			{http.StatusForbidden, "API error: HTTP 403"},
			{http.StatusInternalServerError, "API error: HTTP 500"},
		}
		for _, tc := range cases {
			upstream := &recordingUpstream{statusCode: tc.status, responseBody: `{}`}
			server := httptest.NewServer(upstream)
			ok, message := hubtelProviderForURL(server.URL).TestConnection(context.Background(), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
			server.Close()
			if ok || message != tc.wantMessage {
				t.Fatalf("status %d: got (%v, %q), want (false, %q)", tc.status, ok, message, tc.wantMessage)
			}
		}
	})

	t.Run("test connection maps timeout to Connection timeout and refused connection to Connection error", func(t *testing.T) {
		upstream := &recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := &providers.HubtelProvider{HTTPClient: &http.Client{Timeout: 100 * time.Millisecond}, BaseURL: server.URL, MessagesURL: server.URL}
		ok, message := slowProvider.TestConnection(context.Background(), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if ok || message != "Connection timeout" {
			t.Fatalf("timeout: got (%v, %q), want (false, Connection timeout)", ok, message)
		}
		if strings.Contains(message, hubtelTestClientSecret) || strings.Contains(message, "clientsecret") {
			t.Fatalf("timeout message leaks credentials: %q", message)
		}

		closed := httptest.NewServer(&recordingUpstream{statusCode: http.StatusOK, responseBody: `{}`})
		closedURL := closed.URL
		closed.Close()
		ok, message = hubtelProviderForURL(closedURL).TestConnection(context.Background(), hubtelConfigJSON("MyApp"), hubtelTestSecrets())
		if ok || message != "Connection error" {
			t.Fatalf("refused: got (%v, %q), want (false, Connection error)", ok, message)
		}
		if strings.Contains(message, hubtelTestClientSecret) || strings.Contains(message, "clientsecret") {
			t.Fatalf("refused message leaks credentials: %q", message)
		}
	})
}
