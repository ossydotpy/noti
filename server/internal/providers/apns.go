package providers

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"io"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/apns.json
var apnsConfigSchemaDocument []byte

var apnsConfigSchema = compileSchema(apnsConfigSchemaDocument, "apns-config.json")

const (
	apnsProductionURL     = "https://api.push.apple.com"
	apnsSandboxURL        = "https://api.sandbox.push.apple.com"
	apnsTokenLifetime     = 3000 * time.Second
	apnsRequestTimeout    = 27 * time.Second
	apnsProviderConfigErr = "invalid-provider-config"
)

var apnsDeviceTokenPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

var defaultAPNsHTTPClient = &http.Client{Timeout: apnsRequestTimeout}

var defaultAPNsHTTPSClient = newAPNsHTTPSClient()

func newAPNsHTTPSClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = true
	return &http.Client{Transport: transport, Timeout: apnsRequestTimeout}
}

type APNsProvider struct {
	HTTPClient *http.Client
	BaseURL    string

	mu     sync.Mutex
	tokens map[string]apnsCachedToken
}

type apnsCachedToken struct {
	value     string
	expiresAt time.Time
}

func NewAPNsProvider() *APNsProvider {
	return &APNsProvider{tokens: map[string]apnsCachedToken{}}
}

func (p *APNsProvider) Key() string {
	return "apns"
}

func (p *APNsProvider) Channel() string {
	return "push"
}

func (p *APNsProvider) ConfigSchema() *jsonschema.Schema {
	return apnsConfigSchema
}

func (p *APNsProvider) SchemaDocument() []byte {
	return apnsConfigSchemaDocument
}

type apnsConfig struct {
	TeamID     string `json:"team_id"`
	KeyID      string `json:"key_id"`
	BundleID   string `json:"bundle_id"`
	UseSandbox bool   `json:"use_sandbox"`
}

func (c apnsConfig) endpoint(fallback string) string {
	if fallback != "" {
		return strings.TrimRight(fallback, "/")
	}
	if c.UseSandbox {
		return apnsSandboxURL
	}
	return apnsProductionURL
}

type apnsErrorMapping struct {
	code             string
	retryable        bool
	deactivateDevice bool
}

var apnsErrorMappings = map[string]apnsErrorMapping{
	"BadDeviceToken":       {code: "registration-token-not-registered", deactivateDevice: true},
	"Unregistered":         {code: "registration-token-not-registered", deactivateDevice: true},
	"ExpiredProviderToken": {code: "invalid-credentials"},
	"InvalidProviderToken": {code: "invalid-credentials"},
	"Forbidden":            {code: "invalid-credentials"},
	"PayloadTooLarge":      {code: "payload-too-large"},
	"TooManyRequests":      {code: "rate-limit-exceeded", retryable: true},
	"InternalServerError":  {code: "provider-server-error", retryable: true},
	"ServiceUnavailable":   {code: "provider-server-error", retryable: true},
	"Shutdown":             {code: "provider-server-error", retryable: true},
}

func apnsInvalidConfigResult() Result {
	return failedResult(apnsProviderConfigErr, apnsProviderConfigErr, false, false)
}

func (p *APNsProvider) clientFor(baseURL string) *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	if strings.HasPrefix(strings.ToLower(baseURL), "http://") {
		return defaultAPNsHTTPClient
	}
	return defaultAPNsHTTPSClient
}

func (p *APNsProvider) Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error) {
	if !apnsDeviceTokenPattern.MatchString(msg.To) {
		return failedResult("invalid-token-format", "invalid-token-format", false, true), nil
	}
	config, ok := parseAPNsConfig(cfg)
	if !ok {
		return apnsInvalidConfigResult(), nil
	}
	response, failure, err := p.post(ctx, config, msg, secrets["auth_key"])
	if err != nil {
		return Result{}, err
	}
	if failure != nil {
		return *failure, nil
	}
	if response.statusCode == http.StatusOK {
		return Result{Status: lifecycle.DeliverySent, ExternalID: response.apnsID}, nil
	}
	return mapAPNsError(apnsFailureReason(response.body, response.statusCode), response.statusCode), nil
}

func (p *APNsProvider) TestConnection(ctx context.Context, cfg json.RawMessage, secrets map[string]string) (bool, string) {
	config, ok := parseAPNsConfig(cfg)
	if !ok {
		return false, "Validation failed: " + apnsProviderConfigErr
	}
	probe := Message{Channel: "push", To: apnsProbeDeviceToken, Title: "Test", Body: "Test"}
	response, failure, err := p.post(ctx, config, probe, secrets["auth_key"])
	if err != nil {
		return false, "APNs API error: " + err.Error()
	}
	if failure != nil && failure.ErrorCode == apnsProviderConfigErr {
		return false, "Validation failed: " + apnsProviderConfigErr
	}
	if failure != nil {
		return false, "APNs API error: " + failure.ErrorCode
	}
	if response.statusCode == http.StatusOK {
		return true, "Credentials are valid."
	}
	reason := apnsFailureReason(response.body, response.statusCode)
	if apnsProbeAuthenticatedReasons[reason] {
		return true, "Credentials are valid (APNs accepted the provider token)."
	}
	if apnsErrorMappings[reason].code == "invalid-credentials" {
		return false, "APNs authentication failed: " + reason
	}
	return false, "APNs API error: " + reason
}

const apnsProbeDeviceToken = "0000000000000000000000000000000000000000000000000000000000000000"

var apnsProbeAuthenticatedReasons = map[string]bool{
	"BadDeviceToken":         true,
	"DeviceTokenNotForTopic": true,
}

func parseAPNsConfig(cfg json.RawMessage) (apnsConfig, bool) {
	var config apnsConfig
	if !isEmptyConfig(cfg) {
		if err := json.Unmarshal(cfg, &config); err != nil {
			return apnsConfig{}, false
		}
	}
	config.TeamID = strings.ToUpper(config.TeamID)
	config.KeyID = strings.ToUpper(config.KeyID)
	if config.TeamID == "" || config.KeyID == "" || config.BundleID == "" {
		return apnsConfig{}, false
	}
	return config, true
}

type apnsResponse struct {
	statusCode int
	apnsID     string
	body       []byte
}

func (p *APNsProvider) post(ctx context.Context, config apnsConfig, msg Message, authKey string) (apnsResponse, *Result, error) {
	invalidConfig := apnsInvalidConfigResult()
	token, err := p.providerToken(config, authKey)
	if err != nil {
		return apnsResponse{}, &invalidConfig, nil
	}
	baseURL := config.endpoint(p.BaseURL)
	aps, payload := buildAPNsPayload(msg)
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return apnsResponse{}, &invalidConfig, nil
	}
	pushType := "alert"
	priority := "10"
	if isAPNsBackground(aps) {
		if _, present := msg.Data["apns-push-type"]; !present {
			pushType = "background"
			priority = "5"
		}
	}
	if value, present := msg.Data["apns-push-type"]; present {
		pushType = value
	}
	if value, present := msg.Data["apns-priority"]; present {
		priority = value
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/3/device/"+msg.To, bytes.NewReader(payloadBytes))
	if err != nil {
		return apnsResponse{}, &invalidConfig, nil
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "bearer "+token)
	request.Header.Set("apns-topic", config.BundleID)
	request.Header.Set("apns-push-type", pushType)
	request.Header.Set("apns-priority", priority)
	if value, present := msg.Data["apns-collapse-id"]; present {
		request.Header.Set("apns-collapse-id", value)
	}
	response, err := p.clientFor(baseURL).Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return apnsResponse{}, nil, ctxErr
		}
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			timeout := failedResult("request-timeout", "request-timeout", true, false)
			return apnsResponse{}, &timeout, nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			timeout := failedResult("request-timeout", "request-timeout", true, false)
			return apnsResponse{}, &timeout, nil
		}
		if errors.Is(err, context.Canceled) {
			return apnsResponse{}, nil, err
		}
		connection := failedResult("connection-error", "connection-error", true, false)
		return apnsResponse{}, &connection, nil
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return apnsResponse{}, nil, ctxErr
		}
		connection := failedResult("connection-error", "connection-error", true, false)
		return apnsResponse{}, &connection, nil
	}
	return apnsResponse{statusCode: response.StatusCode, apnsID: response.Header.Get("apns-id"), body: body}, nil, nil
}

func (p *APNsProvider) providerToken(config apnsConfig, authKey string) (string, error) {
	secretHash := sha256.Sum256([]byte(authKey))
	cacheKey := config.TeamID + "\x00" + config.KeyID + "\x00" + hex.EncodeToString(secretHash[:])
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tokens == nil {
		p.tokens = map[string]apnsCachedToken{}
	}
	if cached, ok := p.tokens[cacheKey]; ok && now.Before(cached.expiresAt) {
		return cached.value, nil
	}
	token, err := signAPNsProviderToken(config, authKey, now)
	if err != nil {
		return "", err
	}
	p.tokens[cacheKey] = apnsCachedToken{value: token, expiresAt: now.Add(apnsTokenLifetime)}
	return token, nil
}

func parseAPNsAuthKey(authKey string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(authKey))
	if block == nil {
		return nil, errors.New("auth key is not PEM")
	}
	if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return apnsP256Key(key)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("auth key is not an ECDSA key")
	}
	return apnsP256Key(key)
}

func apnsP256Key(key *ecdsa.PrivateKey) (*ecdsa.PrivateKey, error) {
	if key.Curve.Params().Name != "P-256" {
		return nil, errors.New("auth key is not a P-256 key")
	}
	return key, nil
}

func signAPNsProviderToken(config apnsConfig, authKey string, now time.Time) (string, error) {
	key, err := parseAPNsAuthKey(authKey)
	if err != nil {
		return "", err
	}
	headerBytes, err := json.Marshal(map[string]any{"alg": "ES256", "kid": config.KeyID})
	if err != nil {
		return "", err
	}
	claimsBytes, err := json.Marshal(map[string]any{"iat": now.Unix(), "iss": config.TeamID})
	if err != nil {
		return "", err
	}
	encoding := base64.RawURLEncoding
	signingInput := encoding.EncodeToString(headerBytes) + "." + encoding.EncodeToString(claimsBytes)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	size := (key.Curve.Params().BitSize + 7) / 8
	signature := make([]byte, 2*size)
	r.FillBytes(signature[:size])
	s.FillBytes(signature[size:])
	return signingInput + "." + encoding.EncodeToString(signature), nil
}

func buildAPNsPayload(msg Message) (map[string]any, map[string]any) {
	aps := map[string]any{
		"alert": map[string]any{
			"title": msg.Title,
			"body":  msg.Body,
		},
		"sound": "default",
	}
	payload := map[string]any{"aps": aps}
	for key, value := range msg.Data {
		switch {
		case key == "badge" || key == "content-available" || key == "mutable-content":
			aps[key] = apnsIntOrString(value)
		case key == "relevance-score":
			aps[key] = apnsFloatOrString(value)
		case key == "category" || key == "thread-id" || key == "target-content-id" || key == "interruption-level":
			aps[key] = value
		case !strings.HasPrefix(key, "apns-"):
			payload[key] = value
		}
	}
	if isAPNsBackground(aps) && msg.Title == "" && msg.Body == "" {
		delete(aps, "alert")
		delete(aps, "sound")
	}
	return aps, payload
}

func isAPNsBackground(aps map[string]any) bool {
	value, ok := aps["content-available"].(int)
	return ok && value == 1
}

func apnsIntOrString(value string) any {
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	return value
}

func apnsFloatOrString(value string) any {
	if parsed, err := strconv.ParseFloat(value, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
		return parsed
	}
	return value
}

type apnsFailureBody struct {
	Reason string `json:"reason"`
}

func apnsFailureReason(body []byte, statusCode int) string {
	var parsed apnsFailureBody
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Reason != "" {
		return parsed.Reason
	}
	return fmt.Sprintf("HTTP_%d", statusCode)
}

func mapAPNsError(reason string, statusCode int) Result {
	if mapping, known := apnsErrorMappings[reason]; known {
		return failedResult(mapping.code, mapping.code, mapping.retryable, mapping.deactivateDevice)
	}
	if statusCode >= 500 {
		return failedResult("provider-server-error", "provider-server-error", true, false)
	}
	code := strings.ToLower(reason)
	return failedResult(code, code, false, false)
}
