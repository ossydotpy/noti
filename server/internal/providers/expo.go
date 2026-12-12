package providers

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
)

//go:embed schemas/expo.json
var expoConfigSchemaDocument []byte

var expoConfigSchema = compileSchema(expoConfigSchemaDocument, "expo-config.json")

const expoDefaultEndpoint = "https://exp.host/--/api/v2/push/send"

var expoTokenPattern = regexp.MustCompile(`^ExponentPushToken\[[A-Za-z0-9_-]+\]$`)

var defaultExpoHTTPClient = &http.Client{Timeout: 27 * time.Second}

type ExpoProvider struct {
	HTTPClient *http.Client
}

func NewExpoProvider() *ExpoProvider {
	return &ExpoProvider{}
}

func (p *ExpoProvider) Key() string {
	return "expo"
}

func (p *ExpoProvider) Channel() string {
	return "push"
}

func (p *ExpoProvider) ConfigSchema() *jsonschema.Schema {
	return expoConfigSchema
}

func (p *ExpoProvider) SchemaDocument() []byte {
	return expoConfigSchemaDocument
}

type expoConfig struct {
	Endpoint string `json:"endpoint"`
	UseFCMV1 *bool  `json:"use_fcm_v1"`
}

func (c expoConfig) useFCMV1() bool {
	if c.UseFCMV1 == nil {
		return true
	}
	return *c.UseFCMV1
}

type expoErrorMapping struct {
	code             string
	retryable        bool
	deactivateDevice bool
}

var expoErrorMappings = map[string]expoErrorMapping{
	"DeviceNotRegistered":  {code: "registration-token-not-registered", deactivateDevice: true},
	"InvalidCredentials":   {code: "invalid-credentials"},
	"InvalidExpoPushToken": {code: "invalid-token-format", deactivateDevice: true},
	"MessageTooBig":        {code: "payload-too-large"},
	"MessageRateExceeded":  {code: "rate-limit-exceeded", retryable: true},
	"InvalidProvider":      {code: "invalid-provider"},
	"InternalServerError":  {code: "provider-server-error", retryable: true},
}

func failedResult(errorCode, errorMessage string, retryable, deactivateDevice bool) Result {
	return Result{
		Status:           lifecycle.DeliveryFailed,
		ErrorCode:        errorCode,
		ErrorMessage:     errorMessage,
		Retryable:        retryable,
		DeactivateDevice: deactivateDevice,
	}
}

func mapExpoError(upstreamCode, upstreamMessage string) Result {
	if upstreamCode == "" {
		upstreamCode = "Unknown"
	}
	mapping, known := expoErrorMappings[upstreamCode]
	if !known {
		mapping = expoErrorMapping{code: strings.ToLower(upstreamCode)}
	}
	message := upstreamMessage
	if message == "" {
		message = mapping.code
	}
	return failedResult(mapping.code, message, mapping.retryable, mapping.deactivateDevice)
}

func (p *ExpoProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return defaultExpoHTTPClient
}

func (p *ExpoProvider) Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error) {
	if !expoTokenPattern.MatchString(msg.To) {
		return failedResult("invalid-token-format", "invalid-token-format", false, true), nil
	}
	var config expoConfig
	if !isEmptyConfig(cfg) {
		if err := json.Unmarshal(cfg, &config); err != nil {
			return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
		}
	}
	endpoint := config.Endpoint
	if endpoint == "" {
		endpoint = expoDefaultEndpoint
	}
	requestURL, err := url.Parse(endpoint)
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	if config.useFCMV1() {
		query := requestURL.Query()
		query.Set("useFcmV1", "true")
		requestURL.RawQuery = query.Encode()
	}
	expoPriority := "normal"
	if msg.Priority == "high" {
		expoPriority = "high"
	}
	payload := map[string]any{
		"to":       msg.To,
		"title":    msg.Title,
		"body":     msg.Body,
		"priority": expoPriority,
		"sound":    "default",
	}
	if len(msg.Data) > 0 {
		payload["data"] = msg.Data
	}
	if msg.ImageURL != "" {
		payload["image"] = msg.ImageURL
	}
	if badgeValue, present := msg.Data["badge"]; present {
		if badge, parseErr := strconv.Atoi(badgeValue); parseErr == nil {
			payload["badge"] = badge
		}
	}
	if channelID, present := msg.Data["channelId"]; present {
		payload["channelId"] = channelID
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL.String(), bytes.NewReader(payloadBytes))
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	request.Header.Set("Content-Type", "application/json")
	if accessToken := secrets["access_token"]; accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	response, err := p.httpClient().Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			return failedResult("request-timeout", "request-timeout", true, false), nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return failedResult("request-timeout", "request-timeout", true, false), nil
		}
		if errors.Is(err, context.Canceled) {
			return Result{}, err
		}
		return failedResult("connection-error", "connection-error", true, false), nil
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		return failedResult("rate-limit-exceeded", "rate-limit-exceeded", true, false), nil
	}
	if response.StatusCode >= 500 {
		return failedResult("provider-server-error", "provider-server-error", true, false), nil
	}
	if response.StatusCode != http.StatusOK {
		code := fmt.Sprintf("http-error-%d", response.StatusCode)
		return failedResult(code, code, false, false), nil
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return failedResult("connection-error", "connection-error", true, false), nil
	}
	return parseExpoResponse(body), nil
}

type expoTicket struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	ID      string `json:"id"`
	Details struct {
		Error string `json:"error"`
	} `json:"details"`
}

type expoResponseBody struct {
	Errors []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Data json.RawMessage `json:"data"`
}

func parseExpoResponse(body []byte) Result {
	var parsed expoResponseBody
	if err := json.Unmarshal(body, &parsed); err != nil {
		return failedResult("invalid-json-response", "invalid-json-response", false, false)
	}
	if len(parsed.Errors) > 0 {
		first := parsed.Errors[0]
		return mapExpoError(first.Code, first.Message)
	}
	if len(parsed.Data) > 0 && string(parsed.Data) != "null" {
		var ticket expoTicket
		if err := json.Unmarshal(parsed.Data, &ticket); err == nil {
			if ticket.Status == "error" {
				return mapExpoError(ticket.Details.Error, ticket.Message)
			}
			return Result{Status: lifecycle.DeliverySent, ExternalID: ticket.ID}
		}
		var tickets []expoTicket
		if err := json.Unmarshal(parsed.Data, &tickets); err == nil && len(tickets) > 0 {
			if tickets[0].Status == "error" {
				return mapExpoError(tickets[0].Details.Error, tickets[0].Message)
			}
			return Result{Status: lifecycle.DeliverySent, ExternalID: tickets[0].ID}
		}
	}
	return Result{Status: lifecycle.DeliverySent}
}
