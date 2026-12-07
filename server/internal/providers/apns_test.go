// a device token that is not exactly sixty-four hex characters is rejected before provider-token work or any HTTP request, and a valid token reaches the upstream
// the bearer JWT header carries the uppercased key id, the claims carry the uppercased team id and issued-at time, the ES256 signature verifies, and the cached token is reused verbatim on the next send
// a PKCS8-wrapped EC auth key signs the provider token when SEC1 parsing fails
// payload carries the alert and default sound plus numeric badge and content flags, numeric relevance score, string APS keys, top-level data passthrough, and no apns-prefixed keys anywhere
// non-numeric badge, content-available and relevance-score values stay strings in the APS payload
// a background push with content-available one and empty title and body drops alert and sound and defaults to background push type with priority five
// explicit apns push type, priority and collapse id data values override the computed headers, including over the background defaults
// the request posts to the device path with the bundle topic, alert push type and priority ten headers
// a successful send reads the external id from the apns-id response header and stays sent with an empty external id when the header is absent
// every documented APNs reason maps to its fixed code with exact retryable and deactivation flags and an error message equal to the code
// an unknown reason at HTTP 500 or above maps to retryable provider-server-error while an unknown reason below 500 is terminal and lowercased, with unparseable bodies falling back to the HTTP status code
// an empty base URL selects the sandbox endpoint when use_sandbox is set and the production endpoint otherwise
// a network connection failure maps to connection-error retryable and a client timeout maps to request-timeout retryable
// a cancelled context is the only path that returns a non-nil error instead of a mapped result
// an unparseable auth key maps to invalid-provider-config terminal before any HTTP request
// unparseable provider config maps to invalid-provider-config terminal before any HTTP request
// the config schema requires ten character alphanumeric team and key ids and a bundle id, and rejects secret and unknown fields and a non-boolean use_sandbox

package providers_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ossydotpy/noti/server/internal/providers"
)

const apnsTestTeamID = "abc123xyz9"
const apnsTestKeyID = "def456uvwx"
const apnsTestBundleID = "com.example.app"
const apnsTestToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type apnsRecordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type apnsRecordingUpstream struct {
	mu           sync.Mutex
	requests     []apnsRecordedRequest
	statusCode   int
	responseBody string
	apnsID       string
	delay        time.Duration
}

func (u *apnsRecordingUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.requests = append(u.requests, apnsRecordedRequest{
		method: r.Method,
		path:   r.URL.Path,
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
	if u.apnsID != "" {
		w.Header().Set("apns-id", u.apnsID)
	}
	status := u.statusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, u.responseBody)
}

func (u *apnsRecordingUpstream) recorded() []apnsRecordedRequest {
	u.mu.Lock()
	defer u.mu.Unlock()
	requests := make([]apnsRecordedRequest, len(u.requests))
	copy(requests, u.requests)
	return requests
}

type apnsRoundTripper struct {
	mu   sync.Mutex
	urls []string
}

func (rt *apnsRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	rt.urls = append(rt.urls, req.URL.String())
	rt.mu.Unlock()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("")),
		Request:    req,
	}, nil
}

func (rt *apnsRoundTripper) recordedURLs() []string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	urls := make([]string, len(rt.urls))
	copy(urls, rt.urls)
	return urls
}

func apnsAuthKeyPEM(t *testing.T) (string, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal EC key: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), key
}

func apnsPKCS8AuthKeyPEM(t *testing.T, key *ecdsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS8 key: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func apnsConfigJSON(useSandbox bool) string {
	encoded, _ := json.Marshal(map[string]any{
		"team_id":     apnsTestTeamID,
		"key_id":      apnsTestKeyID,
		"bundle_id":   apnsTestBundleID,
		"use_sandbox": useSandbox,
	})
	return string(encoded)
}

func apnsMessage() providers.Message {
	return providers.Message{
		Channel: "push",
		To:      apnsTestToken,
		Title:   "Hi",
		Body:    "Hello",
		Data:    map[string]string{"custom": "v"},
	}
}

func apnsProviderFor(baseURL string) *providers.APNsProvider {
	provider := providers.NewAPNsProvider()
	provider.BaseURL = baseURL
	return provider
}

func apnsSecrets(authKey string) map[string]string {
	return map[string]string{"auth_key": authKey}
}

func decodeAPNsPayload(t *testing.T, body []byte) (map[string]any, map[string]any) {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("payload is not JSON: %v (%s)", err, body)
	}
	aps, ok := payload["aps"].(map[string]any)
	if !ok {
		t.Fatalf("payload aps: got %v", payload["aps"])
	}
	return payload, aps
}

func TestAPNsProvider(t *testing.T) {
	provider := providers.NewAPNsProvider()
	if provider.Key() != "apns" {
		t.Fatalf("key: got %q, want %q", provider.Key(), "apns")
	}
	if provider.Channel() != "push" {
		t.Fatalf("channel: got %q, want %q", provider.Channel(), "push")
	}
	if provider.ConfigSchema() == nil {
		t.Fatal("config schema is nil")
	}
	authKey, signingKey := apnsAuthKeyPEM(t)

	t.Run("a device token that is not exactly sixty-four hex characters is rejected before provider-token work or any HTTP request, and a valid token reaches the upstream", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		for _, token := range []string{strings.Repeat("a", 63), strings.Repeat("g", 64), strings.Repeat("a", 65), ""} {
			msg := apnsMessage()
			msg.To = token
			got, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
			if err != nil {
				t.Fatalf("token %q: unexpected error %v", token, err)
			}
			assertFailedResult(t, got, "invalid-token-format", false, true)
			if got.ErrorMessage != "invalid-token-format" {
				t.Fatalf("token %q: error message got %q, want invalid-token-format", token, got.ErrorMessage)
			}
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
		got, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("valid token send: %v", err)
		}
		assertSentResult(t, got, "")
		if count := len(upstream.recorded()); count != 1 {
			t.Fatalf("upstream saw %d requests, want 1", count)
		}
	})

	t.Run("the bearer JWT header carries the uppercased key id, the claims carry the uppercased team id and issued-at time, the ES256 signature verifies, and the cached token is reused verbatim on the next send", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		before := time.Now().Unix()
		if _, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("first send: %v", err)
		}
		after := time.Now().Unix()
		if _, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("second send: %v", err)
		}
		requests := upstream.recorded()
		if len(requests) != 2 {
			t.Fatalf("upstream saw %d requests, want 2", len(requests))
		}
		authorization := requests[0].header.Get("Authorization")
		if !strings.HasPrefix(authorization, "bearer ") {
			t.Fatalf("authorization: got %q, want bearer prefix", authorization)
		}
		if authorization != requests[1].header.Get("Authorization") {
			t.Fatalf("cached token not reused: first %q, second %q", authorization, requests[1].header.Get("Authorization"))
		}
		segments := strings.Split(strings.TrimPrefix(authorization, "bearer "), ".")
		if len(segments) != 3 {
			t.Fatalf("jwt segments: got %d, want 3 (%q)", len(segments), authorization)
		}
		headerBytes, err := base64.RawURLEncoding.DecodeString(segments[0])
		if err != nil {
			t.Fatalf("decode jwt header: %v", err)
		}
		var header struct {
			Alg string `json:"alg"`
			Kid string `json:"kid"`
		}
		if err := json.Unmarshal(headerBytes, &header); err != nil {
			t.Fatalf("jwt header is not JSON: %v", err)
		}
		if header.Alg != "ES256" {
			t.Fatalf("jwt alg: got %q, want ES256", header.Alg)
		}
		if want := strings.ToUpper(apnsTestKeyID); header.Kid != want {
			t.Fatalf("jwt kid: got %q, want %q", header.Kid, want)
		}
		claimsBytes, err := base64.RawURLEncoding.DecodeString(segments[1])
		if err != nil {
			t.Fatalf("decode jwt claims: %v", err)
		}
		var claims struct {
			Iss string `json:"iss"`
			Iat int64  `json:"iat"`
		}
		if err := json.Unmarshal(claimsBytes, &claims); err != nil {
			t.Fatalf("jwt claims are not JSON: %v", err)
		}
		if want := strings.ToUpper(apnsTestTeamID); claims.Iss != want {
			t.Fatalf("jwt iss: got %q, want %q", claims.Iss, want)
		}
		if claims.Iat < before || claims.Iat > after {
			t.Fatalf("jwt iat: got %d, want between %d and %d", claims.Iat, before, after)
		}
		signature, err := base64.RawURLEncoding.DecodeString(segments[2])
		if err != nil {
			t.Fatalf("decode jwt signature: %v", err)
		}
		if len(signature) != 64 {
			t.Fatalf("jwt signature length: got %d, want 64", len(signature))
		}
		digest := sha256.Sum256([]byte(segments[0] + "." + segments[1]))
		r := new(big.Int).SetBytes(signature[:32])
		s := new(big.Int).SetBytes(signature[32:])
		if !ecdsa.Verify(&signingKey.PublicKey, digest[:], r, s) {
			t.Fatal("jwt ES256 signature does not verify against the generated key")
		}
	})

	t.Run("a PKCS8-wrapped EC auth key signs the provider token when SEC1 parsing fails", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		got, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(apnsPKCS8AuthKeyPEM(t, signingKey)))
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "")
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		authorization := requests[0].header.Get("Authorization")
		if !strings.HasPrefix(authorization, "bearer ") || len(strings.Split(strings.TrimPrefix(authorization, "bearer "), ".")) != 3 {
			t.Fatalf("authorization is not a three-segment bearer JWT: %q", authorization)
		}
	})

	t.Run("payload carries the alert and default sound plus numeric badge and content flags, numeric relevance score, string APS keys, top-level data passthrough, and no apns-prefixed keys anywhere", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		msg := apnsMessage()
		msg.Data = map[string]string{
			"badge":              "3",
			"content-available":  "1",
			"mutable-content":    "1",
			"category":           "CAT-1",
			"thread-id":          "thread-1",
			"target-content-id":  "target-1",
			"interruption-level": "active",
			"relevance-score":    "0.5",
			"custom":             "v",
			"apns-collapse-id":   "collapse-1",
			"apns-custom-x":      "nope",
		}
		got, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "")
		payload, aps := decodeAPNsPayload(t, upstream.recorded()[0].body)
		alert, ok := aps["alert"].(map[string]any)
		if !ok {
			t.Fatalf("aps alert: got %v", aps["alert"])
		}
		if alert["title"] != "Hi" || alert["body"] != "Hello" {
			t.Fatalf("aps alert: got %v", alert)
		}
		if aps["sound"] != "default" {
			t.Fatalf("aps sound: got %v, want default", aps["sound"])
		}
		if aps["badge"] != float64(3) {
			t.Fatalf("aps badge: got %v (%T), want numeric 3", aps["badge"], aps["badge"])
		}
		if aps["content-available"] != float64(1) {
			t.Fatalf("aps content-available: got %v (%T), want numeric 1", aps["content-available"], aps["content-available"])
		}
		if aps["mutable-content"] != float64(1) {
			t.Fatalf("aps mutable-content: got %v (%T), want numeric 1", aps["mutable-content"], aps["mutable-content"])
		}
		if aps["relevance-score"] != float64(0.5) {
			t.Fatalf("aps relevance-score: got %v (%T), want numeric 0.5", aps["relevance-score"], aps["relevance-score"])
		}
		for key, want := range map[string]string{
			"category":           "CAT-1",
			"thread-id":          "thread-1",
			"target-content-id":  "target-1",
			"interruption-level": "active",
		} {
			if aps[key] != want {
				t.Fatalf("aps %s: got %v, want %q", key, aps[key], want)
			}
		}
		if payload["custom"] != "v" {
			t.Fatalf("payload custom passthrough: got %v, want v", payload["custom"])
		}
		for key := range payload {
			if strings.HasPrefix(key, "apns-") {
				t.Fatalf("payload carries apns-prefixed key %q", key)
			}
		}
		for key := range aps {
			if strings.HasPrefix(key, "apns-") {
				t.Fatalf("aps carries apns-prefixed key %q", key)
			}
		}
	})

	t.Run("non-numeric badge, content-available and relevance-score values stay strings in the APS payload", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		msg := apnsMessage()
		msg.Data = map[string]string{
			"badge":             "high",
			"content-available": "soon",
			"mutable-content":   "maybe",
			"relevance-score":   "high",
		}
		if _, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("send: %v", err)
		}
		_, aps := decodeAPNsPayload(t, upstream.recorded()[0].body)
		for key, want := range map[string]string{
			"badge":             "high",
			"content-available": "soon",
			"mutable-content":   "maybe",
			"relevance-score":   "high",
		} {
			if aps[key] != want {
				t.Fatalf("aps %s: got %v (%T), want string %q", key, aps[key], aps[key], want)
			}
		}
	})

	t.Run("a background push with content-available one and empty title and body drops alert and sound and defaults to background push type with priority five", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		msg := providers.Message{
			Channel: "push",
			To:      apnsTestToken,
			Data:    map[string]string{"content-available": "1"},
		}
		got, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertSentResult(t, got, "")
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		_, aps := decodeAPNsPayload(t, requests[0].body)
		if _, present := aps["alert"]; present {
			t.Fatalf("aps alert: got %v, want absent", aps["alert"])
		}
		if _, present := aps["sound"]; present {
			t.Fatalf("aps sound: got %v, want absent", aps["sound"])
		}
		if aps["content-available"] != float64(1) {
			t.Fatalf("aps content-available: got %v, want numeric 1", aps["content-available"])
		}
		if got := requests[0].header.Get("apns-push-type"); got != "background" {
			t.Fatalf("apns-push-type: got %q, want background", got)
		}
		if got := requests[0].header.Get("apns-priority"); got != "5" {
			t.Fatalf("apns-priority: got %q, want 5", got)
		}
	})

	t.Run("explicit apns push type, priority and collapse id data values override the computed headers, including over the background defaults", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		msg := providers.Message{
			Channel: "push",
			To:      apnsTestToken,
			Data: map[string]string{
				"content-available": "1",
				"apns-push-type":    "alert",
				"apns-priority":     "9",
				"apns-collapse-id":  "collapse-9",
			},
		}
		if _, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("background override send: %v", err)
		}
		msg = apnsMessage()
		msg.Data = map[string]string{
			"apns-push-type": "background",
			"apns-priority":  "7",
		}
		if _, err := testProvider.Send(context.Background(), msg, json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("alert override send: %v", err)
		}
		requests := upstream.recorded()
		if len(requests) != 2 {
			t.Fatalf("upstream saw %d requests, want 2", len(requests))
		}
		if got := requests[0].header.Get("apns-push-type"); got != "alert" {
			t.Fatalf("first apns-push-type: got %q, want alert", got)
		}
		if got := requests[0].header.Get("apns-priority"); got != "9" {
			t.Fatalf("first apns-priority: got %q, want 9", got)
		}
		if got := requests[0].header.Get("apns-collapse-id"); got != "collapse-9" {
			t.Fatalf("first apns-collapse-id: got %q, want collapse-9", got)
		}
		_, aps := decodeAPNsPayload(t, requests[0].body)
		if _, present := aps["alert"]; present {
			t.Fatalf("first payload aps alert: got %v, want absent for empty title and body", aps["alert"])
		}
		if got := requests[1].header.Get("apns-push-type"); got != "background" {
			t.Fatalf("second apns-push-type: got %q, want background", got)
		}
		if got := requests[1].header.Get("apns-priority"); got != "7" {
			t.Fatalf("second apns-priority: got %q, want 7", got)
		}
	})

	t.Run("the request posts to the device path with the bundle topic, alert push type and priority ten headers", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		if _, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("send: %v", err)
		}
		requests := upstream.recorded()
		if len(requests) != 1 {
			t.Fatalf("upstream saw %d requests, want 1", len(requests))
		}
		if requests[0].method != http.MethodPost {
			t.Fatalf("method: got %q, want POST", requests[0].method)
		}
		if want := "/3/device/" + apnsTestToken; requests[0].path != want {
			t.Fatalf("path: got %q, want %q", requests[0].path, want)
		}
		if got := requests[0].header.Get("apns-topic"); got != apnsTestBundleID {
			t.Fatalf("apns-topic: got %q, want %q", got, apnsTestBundleID)
		}
		if got := requests[0].header.Get("apns-push-type"); got != "alert" {
			t.Fatalf("apns-push-type: got %q, want alert", got)
		}
		if got := requests[0].header.Get("apns-priority"); got != "10" {
			t.Fatalf("apns-priority: got %q, want 10", got)
		}
		if got := requests[0].header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("content type: got %q, want application/json", got)
		}
	})

	t.Run("a successful send reads the external id from the apns-id response header and stays sent with an empty external id when the header is absent", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK, apnsID: "apns-id-abc-123"}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		got, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("send with apns-id: %v", err)
		}
		assertSentResult(t, got, "apns-id-abc-123")

		bareUpstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		bareServer := httptest.NewServer(bareUpstream)
		defer bareServer.Close()
		got, err = apnsProviderFor(bareServer.URL).Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("send without apns-id: %v", err)
		}
		assertSentResult(t, got, "")
	})

	t.Run("every documented APNs reason maps to its fixed code with exact retryable and deactivation flags and an error message equal to the code", func(t *testing.T) {
		cases := []struct {
			reason     string
			status     int
			wantCode   string
			retryable  bool
			deactivate bool
		}{
			{"BadDeviceToken", http.StatusBadRequest, "registration-token-not-registered", false, true},
			{"Unregistered", http.StatusGone, "registration-token-not-registered", false, true},
			{"ExpiredProviderToken", http.StatusUnauthorized, "invalid-credentials", false, false},
			{"InvalidProviderToken", http.StatusUnauthorized, "invalid-credentials", false, false},
			{"Forbidden", http.StatusForbidden, "invalid-credentials", false, false},
			{"PayloadTooLarge", http.StatusRequestEntityTooLarge, "payload-too-large", false, false},
			{"TooManyRequests", http.StatusTooManyRequests, "rate-limit-exceeded", true, false},
			{"InternalServerError", http.StatusInternalServerError, "provider-server-error", true, false},
			{"ServiceUnavailable", http.StatusServiceUnavailable, "provider-server-error", true, false},
			{"Shutdown", http.StatusServiceUnavailable, "provider-server-error", true, false},
		}
		for _, tc := range cases {
			upstream := &apnsRecordingUpstream{statusCode: tc.status, responseBody: `{"reason":"` + tc.reason + `"}`}
			server := httptest.NewServer(upstream)
			got, err := apnsProviderFor(server.URL).Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.reason, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, tc.deactivate)
			if got.ErrorMessage != tc.wantCode {
				t.Fatalf("%s: error message got %q, want mapped code %q", tc.reason, got.ErrorMessage, tc.wantCode)
			}
		}
	})

	t.Run("an unknown reason at HTTP 500 or above maps to retryable provider-server-error while an unknown reason below 500 is terminal and lowercased, with unparseable bodies falling back to the HTTP status code", func(t *testing.T) {
		cases := []struct {
			name         string
			status       int
			responseBody string
			wantCode     string
			retryable    bool
		}{
			{"unknown reason at 500", http.StatusInternalServerError, `{"reason":"MysteryFailure"}`, "provider-server-error", true},
			{"missing reason at 500", http.StatusInternalServerError, `{}`, "provider-server-error", true},
			{"unparseable body at 503", http.StatusServiceUnavailable, `not-json`, "provider-server-error", true},
			{"unknown reason at 400", http.StatusBadRequest, `{"reason":"WeirdReason"}`, "weirdreason", false},
			{"unparseable body at 400", http.StatusBadRequest, `not-json`, "http_400", false},
		}
		for _, tc := range cases {
			upstream := &apnsRecordingUpstream{statusCode: tc.status, responseBody: tc.responseBody}
			server := httptest.NewServer(upstream)
			got, err := apnsProviderFor(server.URL).Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
			server.Close()
			if err != nil {
				t.Fatalf("%s: send: %v", tc.name, err)
			}
			assertFailedResult(t, got, tc.wantCode, tc.retryable, false)
			if got.ErrorMessage != tc.wantCode {
				t.Fatalf("%s: error message got %q, want mapped code %q", tc.name, got.ErrorMessage, tc.wantCode)
			}
		}
	})

	t.Run("an empty base URL selects the sandbox endpoint when use_sandbox is set and the production endpoint otherwise", func(t *testing.T) {
		roundTripper := &apnsRoundTripper{}
		testProvider := providers.NewAPNsProvider()
		testProvider.HTTPClient = &http.Client{Transport: roundTripper}
		if _, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(true)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("sandbox send: %v", err)
		}
		if _, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey)); err != nil {
			t.Fatalf("production send: %v", err)
		}
		urls := roundTripper.recordedURLs()
		if len(urls) != 2 {
			t.Fatalf("round tripper saw %d requests, want 2", len(urls))
		}
		if want := "https://api.sandbox.push.apple.com/3/device/" + apnsTestToken; urls[0] != want {
			t.Fatalf("sandbox url: got %q, want %q", urls[0], want)
		}
		if want := "https://api.push.apple.com/3/device/" + apnsTestToken; urls[1] != want {
			t.Fatalf("production url: got %q, want %q", urls[1], want)
		}
	})

	t.Run("a network connection failure maps to connection-error retryable and a client timeout maps to request-timeout retryable", func(t *testing.T) {
		closed := httptest.NewServer(&apnsRecordingUpstream{statusCode: http.StatusOK})
		closedURL := closed.URL
		closed.Close()
		got, err := apnsProviderFor(closedURL).Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("connection failure send: %v", err)
		}
		assertFailedResult(t, got, "connection-error", true, false)
		if got.ErrorMessage != "connection-error" {
			t.Fatalf("connection failure error message: got %q, want connection-error", got.ErrorMessage)
		}

		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		slowProvider := apnsProviderFor(server.URL)
		slowProvider.HTTPClient = &http.Client{Timeout: 100 * time.Millisecond}
		got, err = slowProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("timeout send: %v", err)
		}
		assertFailedResult(t, got, "request-timeout", true, false)
		if got.ErrorMessage != "request-timeout" {
			t.Fatalf("timeout error message: got %q, want request-timeout", got.ErrorMessage)
		}
	})

	t.Run("a cancelled context is the only path that returns a non-nil error instead of a mapped result", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK, delay: 5 * time.Second}
		server := httptest.NewServer(upstream)
		defer server.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := apnsProviderFor(server.URL).Send(ctx, apnsMessage(), json.RawMessage(apnsConfigJSON(false)), apnsSecrets(authKey))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled context: got error %v, want context.Canceled", err)
		}
	})

	t.Run("an unparseable auth key maps to invalid-provider-config terminal before any HTTP request", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		testProvider := apnsProviderFor(server.URL)
		for name, secrets := range map[string]map[string]string{
			"not pem":           {"auth_key": "not a pem at all"},
			"missing secret":    {},
			"pem garbage bytes": {"auth_key": "-----BEGIN EC PRIVATE KEY-----\naGVsbG8=\n-----END EC PRIVATE KEY-----\n"},
		} {
			got, err := testProvider.Send(context.Background(), apnsMessage(), json.RawMessage(apnsConfigJSON(false)), secrets)
			if err != nil {
				t.Fatalf("%s: unexpected error %v", name, err)
			}
			assertFailedResult(t, got, "invalid-provider-config", false, false)
			if got.ErrorMessage != "invalid-provider-config" {
				t.Fatalf("%s: error message got %q, want invalid-provider-config", name, got.ErrorMessage)
			}
		}
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("unparseable provider config maps to invalid-provider-config terminal before any HTTP request", func(t *testing.T) {
		upstream := &apnsRecordingUpstream{statusCode: http.StatusOK}
		server := httptest.NewServer(upstream)
		defer server.Close()
		got, err := apnsProviderFor(server.URL).Send(context.Background(), apnsMessage(), json.RawMessage(`{"team_id":`), apnsSecrets(authKey))
		if err != nil {
			t.Fatalf("send: %v", err)
		}
		assertFailedResult(t, got, "invalid-provider-config", false, false)
		if count := len(upstream.recorded()); count != 0 {
			t.Fatalf("upstream saw %d requests, want 0", count)
		}
	})

	t.Run("the config schema requires ten character alphanumeric team and key ids and a bundle id, and rejects secret and unknown fields and a non-boolean use_sandbox", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewAPNsProvider())
		for _, cfg := range []string{
			apnsConfigJSON(false),
			apnsConfigJSON(true),
			`{"team_id":"` + apnsTestTeamID + `","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `"}`,
		} {
			if err := registry.ValidateConfig("apns", json.RawMessage(cfg)); err != nil {
				t.Fatalf("valid cfg %s: %v", cfg, err)
			}
		}
		for _, cfg := range []string{
			`{}`,
			`{"team_id":"ABC123XYZ","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `"}`,
			`{"team_id":"ABC-123456","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `"}`,
			`{"team_id":"` + apnsTestTeamID + `","key_id":"DEF456UVWX9","bundle_id":"` + apnsTestBundleID + `"}`,
			`{"team_id":"` + apnsTestTeamID + `","key_id":"` + apnsTestKeyID + `","bundle_id":""}`,
			`{"team_id":"` + apnsTestTeamID + `","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `","auth_key":"secret"}`,
			`{"team_id":"` + apnsTestTeamID + `","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `","unknown_field":true}`,
			`{"team_id":"` + apnsTestTeamID + `","key_id":"` + apnsTestKeyID + `","bundle_id":"` + apnsTestBundleID + `","use_sandbox":"yes"}`,
		} {
			if err := registry.ValidateConfig("apns", json.RawMessage(cfg)); err == nil {
				t.Fatalf("cfg %s: got nil error, want validation failure", cfg)
			}
		}
	})
}
