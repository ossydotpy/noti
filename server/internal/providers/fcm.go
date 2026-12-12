package providers

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/fcm.json
var fcmConfigSchemaDocument []byte

var fcmConfigSchema = compileSchema(fcmConfigSchemaDocument, "fcm-config.json")

const fcmDefaultBaseURL = "https://fcm.googleapis.com"

const fcmDefaultTokenURI = "https://oauth2.googleapis.com/token"

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

const fcmTokenExpiryMargin = 60 * time.Second

var defaultFCMHTTPClient = &http.Client{Timeout: 27 * time.Second}

type FCMProvider struct {
	HTTPClient *http.Client
	BaseURL    string

	mu     sync.Mutex
	tokens map[string]fcmCachedToken
}

type fcmCachedToken struct {
	token     string
	expiresAt time.Time
}

func NewFCMProvider() *FCMProvider {
	return &FCMProvider{tokens: make(map[string]fcmCachedToken)}
}

func (p *FCMProvider) Key() string {
	return "fcm"
}

func (p *FCMProvider) Channel() string {
	return "push"
}

func (p *FCMProvider) ConfigSchema() *jsonschema.Schema {
	return fcmConfigSchema
}

func (p *FCMProvider) SchemaDocument() []byte {
	return fcmConfigSchemaDocument
}

func (p *FCMProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return defaultFCMHTTPClient
}

type fcmConfig struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	TokenURI    string `json:"token_uri"`
}

func (c fcmConfig) tokenURI() string {
	if c.TokenURI == "" {
		return fcmDefaultTokenURI
	}
	return c.TokenURI
}

func parseFCMConfig(cfg json.RawMessage) (fcmConfig, bool) {
	var config fcmConfig
	if isEmptyConfig(cfg) {
		return config, true
	}
	if err := json.Unmarshal(cfg, &config); err != nil {
		return fcmConfig{}, false
	}
	return config, true
}

type fcmErrorMapping struct {
	code             string
	retryable        bool
	deactivateDevice bool
}

var fcmErrorMappings = map[string]fcmErrorMapping{
	"UNREGISTERED":       {code: "registration-token-not-registered", deactivateDevice: true},
	"INVALID_ARGUMENT":   {code: "invalid-argument"},
	"SENDER_ID_MISMATCH": {code: "sender-id-mismatch"},
	"QUOTA_EXCEEDED":     {code: "quota-exceeded", retryable: true},
	"RESOURCE_EXHAUSTED": {code: "quota-exceeded", retryable: true},
	"UNAVAILABLE":        {code: "unavailable", retryable: true},
	"UNAUTHENTICATED":    {code: "unauthenticated"},
	"PERMISSION_DENIED":  {code: "permission-denied"},
}

type fcmNotificationPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Image string `json:"image,omitempty"`
}

type fcmAndroidPayload struct {
	Priority string `json:"priority"`
}

type fcmAPNSPayload struct {
	Headers map[string]string `json:"headers"`
}

type fcmMessagePayload struct {
	Token        string                 `json:"token"`
	Notification fcmNotificationPayload `json:"notification"`
	Data         map[string]string      `json:"data,omitempty"`
	Android      *fcmAndroidPayload     `json:"android,omitempty"`
	APNS         *fcmAPNSPayload        `json:"apns,omitempty"`
}

type fcmSendRequestPayload struct {
	Message fcmMessagePayload `json:"message"`
}

type fcmSuccessResponse struct {
	Name string `json:"name"`
}

type fcmErrorInfoPayload struct {
	ErrorCode       string                     `json:"errorCode"`
	Reason          string                     `json:"reason"`
	Metadata        map[string]string          `json:"metadata"`
	FieldViolations []fcmFieldViolationPayload `json:"fieldViolations"`
}

type fcmFieldViolationPayload struct {
	Field string `json:"field"`
}

type fcmGoogleErrorPayload struct {
	Code    int                   `json:"code"`
	Status  string                `json:"status"`
	Message string                `json:"message"`
	Details []fcmErrorInfoPayload `json:"details"`
}

type fcmErrorEnvelopePayload struct {
	Error fcmGoogleErrorPayload `json:"error"`
}

func (p *FCMProvider) Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error) {
	config, ok := parseFCMConfig(cfg)
	if !ok {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	token, failure, err := p.accessToken(ctx, config, secrets["private_key"])
	if err != nil {
		return Result{}, err
	}
	if failure.Status == "failed" {
		return failure, nil
	}
	statusCode, body, networkFailure, err := p.postFCMMessage(ctx, config, token, buildFCMMessagePayload(msg), false)
	if err != nil {
		return Result{}, err
	}
	if networkFailure != nil {
		return *networkFailure, nil
	}
	if statusCode == http.StatusOK {
		var parsed fcmSuccessResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			return failedResult("invalid-json-response", "invalid-json-response", false, false), nil
		}
		return Result{Status: lifecycle.DeliverySent, ExternalID: parsed.Name}, nil
	}
	return mapFCMError(statusCode, body), nil
}

func (p *FCMProvider) TestConnection(ctx context.Context, cfg json.RawMessage, secrets map[string]string) (bool, string) {
	config, ok := parseFCMConfig(cfg)
	if !ok {
		return false, "Validation failed: invalid-provider-config"
	}
	token, failure, err := p.accessToken(ctx, config, secrets["private_key"])
	if err != nil {
		return false, "Validation failed: token-fetch-failed"
	}
	if failure.Status == "failed" {
		return false, fmt.Sprintf("Validation failed: %s", failure.ErrorCode)
	}
	statusCode, body, networkFailure, err := p.postFCMMessage(ctx, config, token, buildFCMTestMessagePayload(), true)
	if err != nil {
		return false, fmt.Sprintf("Firebase API error: %s", err.Error())
	}
	if networkFailure != nil {
		return false, fmt.Sprintf("Firebase API error: %s", networkFailure.ErrorCode)
	}
	if statusCode == http.StatusOK {
		return true, "Credentials are valid."
	}
	candidate, _ := fcmErrorCandidateAndMessage(body)
	if candidate == "UNREGISTERED" || (candidate == "INVALID_ARGUMENT" && fcmOnlyTokenViolated(body)) {
		return true, "Credentials are valid (successfully authenticated with Firebase)."
	}
	mapped := mapFCMError(statusCode, body)
	if candidate == "UNAUTHENTICATED" || candidate == "PERMISSION_DENIED" {
		return false, fmt.Sprintf("Firebase authentication failed: %s", mapped.ErrorMessage)
	}
	return false, fmt.Sprintf("Firebase API error: %s", mapped.ErrorMessage)
}

func (p *FCMProvider) accessToken(ctx context.Context, config fcmConfig, privateKey string) (string, Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tokens == nil {
		p.tokens = make(map[string]fcmCachedToken)
	}
	cacheKey := config.ClientEmail + "\x00" + config.ProjectID
	if cached, present := p.tokens[cacheKey]; present && time.Now().Before(cached.expiresAt.Add(-fcmTokenExpiryMargin)) {
		return cached.token, Result{}, nil
	}
	token, expiresIn, failure, err := p.fetchAccessToken(ctx, config, privateKey)
	if err != nil {
		return "", Result{}, err
	}
	if failure.Status == "failed" {
		return "", failure, nil
	}
	p.tokens[cacheKey] = fcmCachedToken{token: token, expiresAt: time.Now().Add(time.Duration(expiresIn) * time.Second)}
	return token, Result{}, nil
}

func (p *FCMProvider) fetchAccessToken(ctx context.Context, config fcmConfig, privateKey string) (string, int64, Result, error) {
	key, err := parseFCMPrivateKey(privateKey)
	if err != nil {
		return "", 0, failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	assertion, err := buildFCMJWTAssertion(config, key, time.Now())
	if err != nil {
		return "", 0, failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.tokenURI(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, failedResult("token-fetch-failed", "token-fetch-failed", true, false), nil
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := p.httpClient().Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", 0, Result{}, ctxErr
		}
		if errors.Is(err, context.Canceled) {
			return "", 0, Result{}, err
		}
		return "", 0, failedResult("token-fetch-failed", "token-fetch-failed", true, false), nil
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", 0, Result{}, ctxErr
		}
		return "", 0, failedResult("token-fetch-failed", "token-fetch-failed", true, false), nil
	}
	if response.StatusCode != http.StatusOK {
		return "", 0, failedResult("token-fetch-failed", "token-fetch-failed", true, false), nil
	}
	var tokenResponse struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   *int64 `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil || tokenResponse.AccessToken == "" || tokenResponse.ExpiresIn == nil || *tokenResponse.ExpiresIn <= 0 {
		return "", 0, failedResult("token-fetch-failed", "token-fetch-failed", true, false), nil
	}
	return tokenResponse.AccessToken, *tokenResponse.ExpiresIn, Result{}, nil
}

func parseFCMPrivateKey(secret string) (*rsa.PrivateKey, error) {
	normalized := secret
	if strings.Contains(normalized, "\\n") {
		normalized = strings.ReplaceAll(normalized, "\\n", "\n")
	}
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("parse FCM private key: no PEM block found")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		key, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("parse FCM private key: not an RSA key")
		}
		return key, nil
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

func buildFCMJWTAssertion(config fcmConfig, key *rsa.PrivateKey, now time.Time) (string, error) {
	header := struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}{Alg: "RS256", Typ: "JWT"}
	claims := struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}{
		Iss:   config.ClientEmail,
		Scope: fcmScope,
		Aud:   config.tokenURI(),
		Iat:   now.Unix(),
		Exp:   now.Add(time.Hour).Unix(),
	}
	headerBytes, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(claimsBytes)
	hashed := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hashed[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func buildFCMMessagePayload(msg Message) fcmMessagePayload {
	var android *fcmAndroidPayload
	var apns *fcmAPNSPayload
	if msg.Priority == "high" {
		android = &fcmAndroidPayload{Priority: "HIGH"}
		apns = &fcmAPNSPayload{Headers: map[string]string{"apns-priority": "10"}}
	}
	payload := fcmMessagePayload{
		Token:        msg.To,
		Notification: fcmNotificationPayload{Title: msg.Title, Body: msg.Body, Image: msg.ImageURL},
		Android:      android,
		APNS:         apns,
	}
	if len(msg.Data) > 0 {
		payload.Data = msg.Data
	}
	return payload
}

func buildFCMTestMessagePayload() fcmMessagePayload {
	return fcmMessagePayload{
		Token: "dummy-token-for-validation",
		Notification: fcmNotificationPayload{
			Title: "Test",
			Body:  "Test",
		},
	}
}

func (p *FCMProvider) postFCMMessage(ctx context.Context, config fcmConfig, accessToken string, message fcmMessagePayload, validateOnly bool) (int, []byte, *Result, error) {
	payloadBytes, err := json.Marshal(fcmSendRequestPayload{Message: message})
	if err != nil {
		failure := failedResult("invalid-provider-config", "invalid-provider-config", false, false)
		return 0, nil, &failure, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.fcmSendURL(config, validateOnly), bytes.NewReader(payloadBytes))
	if err != nil {
		failure := failedResult("invalid-provider-config", "invalid-provider-config", false, false)
		return 0, nil, &failure, nil
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := p.httpClient().Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, nil, nil, ctxErr
		}
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			failure := failedResult("request-timeout", "request-timeout", true, false)
			return 0, nil, &failure, nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			failure := failedResult("request-timeout", "request-timeout", true, false)
			return 0, nil, &failure, nil
		}
		if errors.Is(err, context.Canceled) {
			return 0, nil, nil, err
		}
		failure := failedResult("connection-error", "connection-error", true, false)
		return 0, nil, &failure, nil
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, nil, nil, ctxErr
		}
		failure := failedResult("connection-error", "connection-error", true, false)
		return 0, nil, &failure, nil
	}
	return response.StatusCode, body, nil, nil
}

func (p *FCMProvider) fcmSendURL(config fcmConfig, validateOnly bool) string {
	baseURL := p.BaseURL
	if baseURL == "" {
		baseURL = fcmDefaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		raw := strings.TrimRight(baseURL, "/") + "/v1/projects/" + config.ProjectID + "/messages:send"
		if validateOnly {
			raw += "?validate_only=true"
		}
		return raw
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/projects/" + config.ProjectID + "/messages:send"
	if validateOnly {
		query := parsed.Query()
		query.Set("validate_only", "true")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

func mapFCMError(statusCode int, body []byte) Result {
	candidate, upstreamMessage := fcmErrorCandidateAndMessage(body)
	if candidate != "" {
		if mapping, known := fcmErrorMappings[candidate]; known {
			message := upstreamMessage
			if message == "" {
				message = mapping.code
			}
			return failedResult(mapping.code, message, mapping.retryable, mapping.deactivateDevice)
		}
		code := strings.ToLower(candidate)
		message := upstreamMessage
		if message == "" {
			message = code
		}
		return failedResult(code, message, false, false)
	}
	if statusCode >= 500 {
		message := upstreamMessage
		if message == "" {
			message = "provider-server-error"
		}
		return failedResult("provider-server-error", message, true, false)
	}
	code := fmt.Sprintf("http-error-%d", statusCode)
	message := upstreamMessage
	if message == "" {
		message = code
	}
	return failedResult(code, message, false, false)
}

func fcmOnlyTokenViolated(body []byte) bool {
	var envelope fcmErrorEnvelopePayload
	if err := json.Unmarshal(body, &envelope); err != nil {
		return false
	}
	violations := 0
	for _, detail := range envelope.Error.Details {
		for _, violation := range detail.FieldViolations {
			if violation.Field != "message.token" {
				return false
			}
			violations++
		}
	}
	return violations > 0
}

func fcmErrorCandidateAndMessage(body []byte) (string, string) {
	var envelope fcmErrorEnvelopePayload
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", ""
	}
	candidate := ""
	for _, detail := range envelope.Error.Details {
		if detail.ErrorCode != "" {
			candidate = detail.ErrorCode
			break
		}
	}
	if candidate == "" {
		for _, detail := range envelope.Error.Details {
			if detail.Metadata["errorCode"] != "" {
				candidate = detail.Metadata["errorCode"]
				break
			}
			if detail.Metadata["error_code"] != "" {
				candidate = detail.Metadata["error_code"]
				break
			}
		}
	}
	if candidate == "" {
		for _, detail := range envelope.Error.Details {
			if detail.Reason != "" {
				candidate = detail.Reason
				break
			}
		}
	}
	if candidate == "" {
		candidate = envelope.Error.Status
	}
	return candidate, envelope.Error.Message
}
