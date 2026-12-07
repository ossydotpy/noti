// provider identity and config schema enforce required project and client email fields and reject secret or unknown fields
// token exchange sends a verifiable RS256 jwt bearer assertion and authorizes the send request with the exchanged token
// access token is cached across sends and refetched when expiry falls inside the sixty second freeze margin
// private key secret with literal backslash-n sequences is unescaped before parsing
// private key secret encoded as PKCS1 RSA PEM is accepted as a fallback
// send payload carries token notification image data and high priority android and apns blocks
// send payload always carries notification title and body strings and omits image data and priority blocks when empty or normal
// successful send returns the FCM message name as the external id
// google error bodies classify by errorCode, metadata errorCode, reason, then status into explicit codes with exact retryable and deactivate flags and upstream message preference
// HTTP 500 with an unparseable error body maps to provider-server-error retryable
// network connection failure maps to connection-error retryable
// token endpoint failure maps to token-fetch-failed retryable and prevents any send request
// malformed private key maps to invalid-provider-config terminal before any HTTP request
// cancelled context returns the context error instead of a mapped result
// test connection succeeds on a dry run marked validate_only with a dummy token and no data
// test connection succeeds when the dry run error is UNREGISTERED
// test connection reports Firebase authentication failure on PERMISSION_DENIED
// test connection validation failure wording includes the token fetch failure code

package providers_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ossydotpy/noti/server/internal/providers"
)

type fcmRecordedRequest struct {
	method string
	rawURL string
	header http.Header
	body   string
	form   url.Values
}

type fcmRecordingUpstream struct {
	mu           sync.Mutex
	requests     []fcmRecordedRequest
	statusCode   int
	responseBody string
}

func (u *fcmRecordingUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	form := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		parsed, _ := url.ParseQuery(string(body))
		form = parsed
	}
	u.mu.Lock()
	u.requests = append(u.requests, fcmRecordedRequest{
		method: r.Method,
		rawURL: r.URL.String(),
		header: r.Header.Clone(),
		body:   string(body),
		form:   form,
	})
	u.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	status := u.statusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, u.responseBody)
}

func (u *fcmRecordingUpstream) recorded() []fcmRecordedRequest {
	u.mu.Lock()
	defer u.mu.Unlock()
	requests := make([]fcmRecordedRequest, len(u.requests))
	copy(requests, u.requests)
	return requests
}

type fcmFixture struct {
	provider      *providers.FCMProvider
	tokenUpstream *fcmRecordingUpstream
	sendUpstream  *fcmRecordingUpstream
	tokenURL      string
	cfg           json.RawMessage
	secrets       map[string]string
}

func fcmTokenResponseBody(expiresIn int) string {
	return fmt.Sprintf(`{"access_token":"test-access-token","expires_in":%d}`, expiresIn)
}

func newFCMFixture(t *testing.T, privateKeyPEM string, tokenStatus int, tokenBody string, sendStatus int, sendBody string) fcmFixture {
	t.Helper()
	tokenUpstream := &fcmRecordingUpstream{statusCode: tokenStatus, responseBody: tokenBody}
	tokenServer := httptest.NewServer(tokenUpstream)
	t.Cleanup(tokenServer.Close)
	sendUpstream := &fcmRecordingUpstream{statusCode: sendStatus, responseBody: sendBody}
	sendServer := httptest.NewServer(sendUpstream)
	t.Cleanup(sendServer.Close)
	provider := providers.NewFCMProvider()
	provider.BaseURL = sendServer.URL
	cfgBytes, err := json.Marshal(map[string]string{
		"project_id":   "my-app",
		"client_email": "firebase-admin@my-app.iam.gserviceaccount.com",
		"token_uri":    tokenServer.URL,
	})
	if err != nil {
		t.Fatalf("marshal fcm config: %v", err)
	}
	return fcmFixture{
		provider:      provider,
		tokenUpstream: tokenUpstream,
		sendUpstream:  sendUpstream,
		tokenURL:      tokenServer.URL,
		cfg:           json.RawMessage(cfgBytes),
		secrets:       map[string]string{"private_key": privateKeyPEM},
	}
}

func fcmPushMessage() providers.Message {
	return providers.Message{
		Channel:  "push",
		To:       "device-token-123",
		Title:    "Hi",
		Body:     "Hello",
		ImageURL: "https://example.com/img.png",
		Priority: "normal",
		Data:     map[string]string{"k": "v", "custom": "x"},
	}
}

func fcmSentMessageMap(t *testing.T, body string) map[string]any {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatalf("payload is not JSON: %v (%s)", err, body)
	}
	message, ok := envelope["message"].(map[string]any)
	if !ok {
		t.Fatalf("payload message: got %v", envelope["message"])
	}
	return message
}

func fcmNotificationMap(t *testing.T, message map[string]any) map[string]any {
	t.Helper()
	notification, ok := message["notification"].(map[string]any)
	if !ok {
		t.Fatalf("payload notification: got %v", message["notification"])
	}
	return notification
}

func TestFCMProvider(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	pkcs8DER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS8 key: %v", err)
	}
	pkcs8PEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8DER}))
	pkcs1PEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	escapedPEM := strings.ReplaceAll(pkcs8PEM, "\n", "\\n")

	t.Run("provider identity and config schema enforce required project and client email fields and reject secret or unknown fields", func(t *testing.T) {
		provider := providers.NewFCMProvider()
		if provider.Key() != "fcm" {
			t.Fatalf("key: got %q, want %q", provider.Key(), "fcm")
		}
		if provider.Channel() != "push" {
			t.Fatalf("channel: got %q, want %q", provider.Channel(), "push")
		}
		if provider.ConfigSchema() == nil {
			t.Fatal("config schema is nil")
		}
		registry := providers.NewRegistry(provider)
		for _, cfg := range []string{
			`{"project_id":"my-app","client_email":"firebase-admin@my-app.iam.gserviceaccount.com"}`,
			`{"project_id":"my-app","client_email":"firebase-admin@my-app.iam.gserviceaccount.com","token_uri":"https://oauth2.googleapis.com/token"}`,
		} {
			if err := registry.ValidateConfig("fcm", json.RawMessage(cfg)); err != nil {
				t.Fatalf("valid cfg %q: %v", cfg, err)
			}
		}
		for _, cfg := range []string{
			`{}`,
			`{"project_id":"my-app"}`,
			`{"client_email":"firebase-admin@my-app.iam.gserviceaccount.com"}`,
			`{"project_id":"","client_email":"firebase-admin@my-app.iam.gserviceaccount.com"}`,
			`{"project_id":"my-app","client_email":""}`,
			`{"project_id":"my-app","client_email":"firebase-admin@my-app.iam.gserviceaccount.com","private_key":"secret"}`,
			`{"project_id":"my-app","client_email":"firebase-admin@my-app.iam.gserviceaccount.com","unknown":true}`,
		} {
			if err := registry.ValidateConfig("fcm", json.RawMessage(cfg)); err == nil {
				t.Fatalf("cfg %q: got nil error, want validation failure", cfg)
			}
		}
	})

	t.Run("token exchange sends a verifiable RS256 jwt bearer assertion and authorizes the send request with the exchanged token", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/abc123")
		tokenRequests := fixture.tokenUpstream.recorded()
		if len(tokenRequests) != 1 {
			t.Fatalf("token upstream saw %d requests, want 1", len(tokenRequests))
		}
		if tokenRequests[0].method != http.MethodPost {
			t.Fatalf("token method: got %q, want POST", tokenRequests[0].method)
		}
		if ct := tokenRequests[0].header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Fatalf("token content type: got %q, want application/x-www-form-urlencoded", ct)
		}
		if grantType := tokenRequests[0].form.Get("grant_type"); grantType != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			t.Fatalf("grant_type: got %q", grantType)
		}
		assertion := tokenRequests[0].form.Get("assertion")
		parts := strings.Split(assertion, ".")
		if len(parts) != 3 {
			t.Fatalf("assertion parts: got %d, want 3 (%q)", len(parts), assertion)
		}
		headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
		if err != nil {
			t.Fatalf("decode assertion header: %v", err)
		}
		var header struct {
			Alg string `json:"alg"`
			Typ string `json:"typ"`
		}
		if err := json.Unmarshal(headerBytes, &header); err != nil {
			t.Fatalf("parse assertion header: %v", err)
		}
		if header.Alg != "RS256" || header.Typ != "JWT" {
			t.Fatalf("assertion header: got %+v, want alg RS256 typ JWT", header)
		}
		claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatalf("decode assertion claims: %v", err)
		}
		var claims struct {
			Iss   string `json:"iss"`
			Scope string `json:"scope"`
			Aud   string `json:"aud"`
			Iat   int64  `json:"iat"`
			Exp   int64  `json:"exp"`
		}
		if err := json.Unmarshal(claimsBytes, &claims); err != nil {
			t.Fatalf("parse assertion claims: %v", err)
		}
		if claims.Iss != "firebase-admin@my-app.iam.gserviceaccount.com" {
			t.Fatalf("assertion iss: got %q", claims.Iss)
		}
		if claims.Scope != "https://www.googleapis.com/auth/firebase.messaging" {
			t.Fatalf("assertion scope: got %q", claims.Scope)
		}
		if claims.Aud != fixture.tokenURL {
			t.Fatalf("assertion aud: got %q, want %q", claims.Aud, fixture.tokenURL)
		}
		if claims.Exp-claims.Iat != 3600 {
			t.Fatalf("assertion lifetime: got %d, want 3600", claims.Exp-claims.Iat)
		}
		if diff := time.Now().Unix() - claims.Iat; diff < -60 || diff > 60 {
			t.Fatalf("assertion iat: got %d, want within 60s of now", claims.Iat)
		}
		signature, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Fatalf("decode assertion signature: %v", err)
		}
		hashed := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], signature); err != nil {
			t.Fatalf("verify assertion signature: %v", err)
		}
		sendRequests := fixture.sendUpstream.recorded()
		if len(sendRequests) != 1 {
			t.Fatalf("send upstream saw %d requests, want 1", len(sendRequests))
		}
		if got := sendRequests[0].header.Get("Authorization"); got != "Bearer test-access-token" {
			t.Fatalf("send authorization: got %q, want Bearer test-access-token", got)
		}
		if ct := sendRequests[0].header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("send content type: got %q, want application/json", ct)
		}
		parsedURL, err := url.Parse(sendRequests[0].rawURL)
		if err != nil {
			t.Fatalf("parse send url: %v", err)
		}
		if parsedURL.Path != "/v1/projects/my-app/messages:send" {
			t.Fatalf("send path: got %q, want /v1/projects/my-app/messages:send", parsedURL.Path)
		}
	})

	t.Run("access token is cached across sends and refetched when expiry falls inside the sixty second freeze margin", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		for i := 0; i < 2; i++ {
			got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
			if err != nil {
				t.Fatalf("cached send %d: %v", i, err)
			}
			assertSentResult(t, got, "projects/my-app/messages/abc123")
		}
		if count := len(fixture.tokenUpstream.recorded()); count != 1 {
			t.Fatalf("token upstream saw %d requests for cached sends, want 1", count)
		}
		if count := len(fixture.sendUpstream.recorded()); count != 2 {
			t.Fatalf("send upstream saw %d requests, want 2", count)
		}
		shortLived := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(30), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		for i := 0; i < 2; i++ {
			got, err := shortLived.provider.Send(context.Background(), fcmPushMessage(), shortLived.cfg, shortLived.secrets)
			if err != nil {
				t.Fatalf("short-lived send %d: %v", i, err)
			}
			assertSentResult(t, got, "projects/my-app/messages/abc123")
		}
		if count := len(shortLived.tokenUpstream.recorded()); count != 2 {
			t.Fatalf("token upstream saw %d requests for near-expiry sends, want 2", count)
		}
	})

	t.Run("private key secret with literal backslash-n sequences is unescaped before parsing", func(t *testing.T) {
		fixture := newFCMFixture(t, escapedPEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/abc123")
		if count := len(fixture.tokenUpstream.recorded()); count != 1 {
			t.Fatalf("token upstream saw %d requests, want 1", count)
		}
	})

	t.Run("private key secret encoded as PKCS1 RSA PEM is accepted as a fallback", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs1PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/abc123")
		if count := len(fixture.tokenUpstream.recorded()); count != 1 {
			t.Fatalf("token upstream saw %d requests, want 1", count)
		}
	})

	t.Run("send payload carries token notification image data and high priority android and apns blocks", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		msg := fcmPushMessage()
		msg.Priority = "high"
		got, err := fixture.provider.Send(context.Background(), msg, fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/abc123")
		requests := fixture.sendUpstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("send upstream saw %d requests, want 1", len(requests))
		}
		message := fcmSentMessageMap(t, requests[0].body)
		if message["token"] != "device-token-123" {
			t.Fatalf("payload token: got %v", message["token"])
		}
		notification := fcmNotificationMap(t, message)
		if notification["title"] != "Hi" || notification["body"] != "Hello" || notification["image"] != "https://example.com/img.png" {
			t.Fatalf("payload notification: got %v", notification)
		}
		data, ok := message["data"].(map[string]any)
		if !ok || data["k"] != "v" || data["custom"] != "x" || len(data) != 2 {
			t.Fatalf("payload data: got %v", message["data"])
		}
		android, ok := message["android"].(map[string]any)
		if !ok || android["priority"] != "HIGH" {
			t.Fatalf("payload android: got %v", message["android"])
		}
		apns, ok := message["apns"].(map[string]any)
		if !ok {
			t.Fatalf("payload apns: got %v", message["apns"])
		}
		headers, ok := apns["headers"].(map[string]any)
		if !ok || headers["apns-priority"] != "10" {
			t.Fatalf("payload apns headers: got %v", apns["headers"])
		}
	})

	t.Run("send payload always carries notification title and body strings and omits image data and priority blocks when empty or normal", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		msg := providers.Message{Channel: "push", To: "device-token-123", Priority: "normal"}
		got, err := fixture.provider.Send(context.Background(), msg, fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/abc123")
		requests := fixture.sendUpstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("send upstream saw %d requests, want 1", len(requests))
		}
		message := fcmSentMessageMap(t, requests[0].body)
		notification := fcmNotificationMap(t, message)
		title, hasTitle := notification["title"]
		body, hasBody := notification["body"]
		if !hasTitle || title != "" {
			t.Fatalf("payload notification title: got %v present=%v, want empty string present", title, hasTitle)
		}
		if !hasBody || body != "" {
			t.Fatalf("payload notification body: got %v present=%v, want empty string present", body, hasBody)
		}
		if _, present := notification["image"]; present {
			t.Fatalf("payload notification image: got %v, want absent", notification["image"])
		}
		if _, present := message["data"]; present {
			t.Fatalf("payload data: got %v, want absent", message["data"])
		}
		if _, present := message["android"]; present {
			t.Fatalf("payload android: got %v, want absent", message["android"])
		}
		if _, present := message["apns"]; present {
			t.Fatalf("payload apns: got %v, want absent", message["apns"])
		}
	})

	t.Run("successful send returns the FCM message name as the external id", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/xyz789"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "projects/my-app/messages/xyz789")
	})

	t.Run("google error bodies classify by errorCode then status into explicit codes with exact retryable and deactivate flags and upstream message preference", func(t *testing.T) {
		cases := []struct {
			name        string
			status      int
			body        string
			wantCode    string
			retryable   bool
			deactivate  bool
			wantMessage string
		}{
			{"UNREGISTERED via errorCode detail", http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","message":"token gone","details":[{"type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"UNREGISTERED","errorCode":"UNREGISTERED"}]}}`, "registration-token-not-registered", false, true, "token gone"},
			{"UNREGISTERED via errorCode detail without upstream message", http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`, "registration-token-not-registered", false, true, "registration-token-not-registered"},
			{"UNREGISTERED via metadata errorCode detail", http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","message":"token gone","details":[{"type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"UNREGISTERED","metadata":{"errorCode":"UNREGISTERED"}}]}}`, "registration-token-not-registered", false, true, "token gone"},
			{"UNREGISTERED via reason detail", http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","message":"token gone","details":[{"type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"UNREGISTERED"}]}}`, "registration-token-not-registered", false, true, "token gone"},
			{"INVALID_ARGUMENT via errorCode detail", http.StatusBadRequest, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"bad payload","details":[{"type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"INVALID_ARGUMENT","errorCode":"INVALID_ARGUMENT"}]}}`, "invalid-argument", false, false, "bad payload"},
			{"SENDER_ID_MISMATCH via status", http.StatusBadRequest, `{"error":{"code":400,"status":"SENDER_ID_MISMATCH","message":"sender mismatch"}}`, "sender-id-mismatch", false, false, "sender mismatch"},
			{"QUOTA_EXCEEDED via status", http.StatusTooManyRequests, `{"error":{"code":429,"status":"QUOTA_EXCEEDED","message":"quota done"}}`, "quota-exceeded", true, false, "quota done"},
			{"RESOURCE_EXHAUSTED via status", http.StatusTooManyRequests, `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"quota done"}}`, "quota-exceeded", true, false, "quota done"},
			{"UNAVAILABLE via status", http.StatusServiceUnavailable, `{"error":{"code":503,"status":"UNAVAILABLE","message":"try later"}}`, "unavailable", true, false, "try later"},
			{"UNAUTHENTICATED via status", http.StatusUnauthorized, `{"error":{"code":401,"status":"UNAUTHENTICATED","message":"bad credentials"}}`, "unauthenticated", false, false, "bad credentials"},
			{"PERMISSION_DENIED via status", http.StatusForbidden, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"forbidden"}}`, "permission-denied", false, false, "forbidden"},
			{"unknown status via status", http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","message":"missing"}}`, "not_found", false, false, "missing"},
			{"unknown code via errorCode detail", http.StatusBadRequest, `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"weird","details":[{"errorCode":"SOME_NEW_ERROR"}]}}`, "some_new_error", false, false, "weird"},
		}
		for _, tc := range cases {
			fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), tc.status, tc.body)
			got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, tc.deactivate)
			if got.ErrorMessage != tc.wantMessage {
				t.Fatalf("%s: error message got %q, want %q", tc.name, got.ErrorMessage, tc.wantMessage)
			}
		}
	})

	t.Run("HTTP 500 with an unparseable error body maps to provider-server-error retryable", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusInternalServerError, `not-json{`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "provider-server-error", true, false)
		if got.ErrorMessage != "provider-server-error" {
			t.Fatalf("error message got %q, want provider-server-error", got.ErrorMessage)
		}
	})

	t.Run("network connection failure maps to connection-error retryable", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		closed := httptest.NewServer(&fcmRecordingUpstream{statusCode: http.StatusOK, responseBody: `{}`})
		closedURL := closed.URL
		closed.Close()
		fixture.provider.BaseURL = closedURL
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "connection-error", true, false)
		if got.ErrorMessage != "connection-error" {
			t.Fatalf("error message got %q, want connection-error", got.ErrorMessage)
		}
		if count := len(fixture.tokenUpstream.recorded()); count != 1 {
			t.Fatalf("token upstream saw %d requests, want 1", count)
		}
	})

	t.Run("token endpoint failure maps to token-fetch-failed retryable and prevents any send request", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusInternalServerError, `{"error":"boom"}`, http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "token-fetch-failed", true, false)
		if got.ErrorMessage != "token-fetch-failed" {
			t.Fatalf("error message got %q, want token-fetch-failed", got.ErrorMessage)
		}
		if count := len(fixture.sendUpstream.recorded()); count != 0 {
			t.Fatalf("send upstream saw %d requests, want 0", count)
		}
	})

	t.Run("malformed private key maps to invalid-provider-config terminal before any HTTP request", func(t *testing.T) {
		fixture := newFCMFixture(t, "not a pem at all", http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		got, err := fixture.provider.Send(context.Background(), fcmPushMessage(), fixture.cfg, fixture.secrets)
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-provider-config", false, false)
		if got.ErrorMessage != "invalid-provider-config" {
			t.Fatalf("error message got %q, want invalid-provider-config", got.ErrorMessage)
		}
		if count := len(fixture.tokenUpstream.recorded()); count != 0 {
			t.Fatalf("token upstream saw %d requests, want 0", count)
		}
		if count := len(fixture.sendUpstream.recorded()); count != 0 {
			t.Fatalf("send upstream saw %d requests, want 0", count)
		}
	})

	t.Run("cancelled context returns the context error instead of a mapped result", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := fixture.provider.Send(ctx, fcmPushMessage(), fixture.cfg, fixture.secrets)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled context: got error %v, want context.Canceled", err)
		}
	})

	t.Run("test connection succeeds on a dry run marked validate_only with a dummy token and no data", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		valid, message := fixture.provider.TestConnection(context.Background(), fixture.cfg, fixture.secrets)
		if !valid || message != "Credentials are valid." {
			t.Fatalf("test connection: got (%v, %q), want (true, Credentials are valid.)", valid, message)
		}
		requests := fixture.sendUpstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("send upstream saw %d requests, want 1", len(requests))
		}
		parsedURL, err := url.Parse(requests[0].rawURL)
		if err != nil {
			t.Fatalf("parse send url: %v", err)
		}
		if parsedURL.Path != "/v1/projects/my-app/messages:send" {
			t.Fatalf("send path: got %q, want /v1/projects/my-app/messages:send", parsedURL.Path)
		}
		if got := parsedURL.Query().Get("validate_only"); got != "true" {
			t.Fatalf("validate_only: got %q, want true (url %s)", got, requests[0].rawURL)
		}
		payloadMessage := fcmSentMessageMap(t, requests[0].body)
		if payloadMessage["token"] != "dummy-token-for-validation" {
			t.Fatalf("dry run token: got %v", payloadMessage["token"])
		}
		notification := fcmNotificationMap(t, payloadMessage)
		if notification["title"] != "Test" || notification["body"] != "Test" {
			t.Fatalf("dry run notification: got %v", notification)
		}
		if _, present := payloadMessage["data"]; present {
			t.Fatalf("dry run data: got %v, want absent", payloadMessage["data"])
		}
	})

	t.Run("test connection succeeds when the dry run error is UNREGISTERED", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND","message":"token gone","details":[{"type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"UNREGISTERED","errorCode":"UNREGISTERED"}]}}`)
		valid, message := fixture.provider.TestConnection(context.Background(), fixture.cfg, fixture.secrets)
		if !valid || message != "Credentials are valid (successfully authenticated with Firebase)." {
			t.Fatalf("test connection: got (%v, %q), want (true, Credentials are valid (successfully authenticated with Firebase).)", valid, message)
		}
	})

	t.Run("test connection reports Firebase authentication failure on PERMISSION_DENIED", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusOK, fcmTokenResponseBody(3600), http.StatusForbidden, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"The caller does not have permission"}}`)
		valid, message := fixture.provider.TestConnection(context.Background(), fixture.cfg, fixture.secrets)
		if valid || message != "Firebase authentication failed: The caller does not have permission" {
			t.Fatalf("test connection: got (%v, %q), want (false, Firebase authentication failed: The caller does not have permission)", valid, message)
		}
	})

	t.Run("test connection validation failure wording includes the token fetch failure code", func(t *testing.T) {
		fixture := newFCMFixture(t, pkcs8PEM, http.StatusInternalServerError, `{"error":"boom"}`, http.StatusOK, `{"name":"projects/my-app/messages/abc123"}`)
		valid, message := fixture.provider.TestConnection(context.Background(), fixture.cfg, fixture.secrets)
		if valid || message != "Validation failed: token-fetch-failed" {
			t.Fatalf("test connection: got (%v, %q), want (false, Validation failed: token-fetch-failed)", valid, message)
		}
		if count := len(fixture.sendUpstream.recorded()); count != 0 {
			t.Fatalf("send upstream saw %d requests, want 0", count)
		}
	})
}
