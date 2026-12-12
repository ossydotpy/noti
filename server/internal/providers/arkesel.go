package providers

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
)

//go:embed schemas/arkesel.json
var arkeselConfigSchemaDocument []byte

var arkeselConfigSchema = compileSchema(arkeselConfigSchemaDocument, "arkesel-config.json")

const arkeselDefaultBaseURL = "https://sms.arkesel.com/api/v2/sms/send"

const arkeselDefaultBalanceURL = "https://sms.arkesel.com/api/v2/clients/balance-details"

var defaultArkeselHTTPClient = &http.Client{Timeout: 10 * time.Second}

type ArkeselProvider struct {
	HTTPClient *http.Client
	BaseURL    string
	BalanceURL string
}

func NewArkeselProvider() *ArkeselProvider {
	return &ArkeselProvider{BaseURL: arkeselDefaultBaseURL, BalanceURL: arkeselDefaultBalanceURL}
}

func (p *ArkeselProvider) Key() string {
	return "arkesel"
}

func (p *ArkeselProvider) Channel() string {
	return "sms"
}

func (p *ArkeselProvider) ConfigSchema() *jsonschema.Schema {
	return arkeselConfigSchema
}

func (p *ArkeselProvider) SchemaDocument() []byte {
	return arkeselConfigSchemaDocument
}

func (p *ArkeselProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return defaultArkeselHTTPClient
}

func (p *ArkeselProvider) baseURL() string {
	if p.BaseURL != "" {
		return p.BaseURL
	}
	return arkeselDefaultBaseURL
}

func (p *ArkeselProvider) balanceURL() string {
	if p.BalanceURL != "" {
		return p.BalanceURL
	}
	return arkeselDefaultBalanceURL
}

type arkeselConfig struct {
	SenderID string `json:"sender_id"`
	Sandbox  bool   `json:"sandbox"`
}

type arkeselSendPayload struct {
	Sender     string   `json:"sender"`
	Message    string   `json:"message"`
	Recipients []string `json:"recipients"`
	Sandbox    bool     `json:"sandbox"`
}

func normalizeArkeselPhone(phone string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' || r == '+' {
			return -1
		}
		return r
	}, phone)
	if strings.HasPrefix(cleaned, "233") {
		return cleaned
	}
	if strings.HasPrefix(cleaned, "0") {
		rest := cleaned[1:]
		if strings.HasPrefix(rest, "233") {
			return rest
		}
		return "233" + rest
	}
	return cleaned
}

func (p *ArkeselProvider) Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error) {
	var config arkeselConfig
	if !isEmptyConfig(cfg) {
		if err := json.Unmarshal(cfg, &config); err != nil {
			return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
		}
	}
	apiKey := strings.TrimSpace(secrets["api_key"])
	payloadBytes, err := json.Marshal(arkeselSendPayload{
		Sender:     strings.TrimSpace(config.SenderID),
		Message:    msg.Body,
		Recipients: []string{normalizeArkeselPhone(msg.To)},
		Sandbox:    config.Sandbox,
	})
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL(), bytes.NewReader(payloadBytes))
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	request.Header.Set("api-key", apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	response, err := p.httpClient().Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		if isRequestTimeout(err) {
			return failedResult("request-timeout", "request-timeout", true, false), nil
		}
		if errors.Is(err, context.Canceled) {
			return Result{}, err
		}
		return failedResult("connection-error", "connection-error", true, false), nil
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return failedResult("connection-error", "connection-error", true, false), nil
	}
	if response.StatusCode == http.StatusOK {
		return parseArkeselSendResponse(body), nil
	}
	message := parseArkeselErrorMessage(body)
	if message == "" {
		message = "Unknown Arkesel error"
	}
	message = redactSecrets(message, apiKey, secrets["api_key"])
	if response.StatusCode >= 500 {
		return failedResult("provider-server-error", message, true, false), nil
	}
	return failedResult("provider-error", message, false, false), nil
}

type arkeselSendResponse struct {
	Data []struct {
		ID json.RawMessage `json:"id"`
	} `json:"data"`
}

func parseArkeselSendResponse(body []byte) Result {
	var parsed arkeselSendResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return failedResult("invalid-json-response", "invalid-json-response", false, false)
	}
	externalID := ""
	if len(parsed.Data) > 0 && len(parsed.Data[0].ID) > 0 && string(parsed.Data[0].ID) != "null" {
		var id string
		if err := json.Unmarshal(parsed.Data[0].ID, &id); err == nil {
			externalID = id
		} else {
			externalID = string(parsed.Data[0].ID)
		}
	}
	return Result{Status: lifecycle.DeliverySent, ExternalID: externalID}
}

func parseArkeselErrorMessage(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}
	return parsed.Message
}

func (p *ArkeselProvider) TestConnection(ctx context.Context, _ json.RawMessage, secrets map[string]string) (bool, string) {
	apiKey := strings.TrimSpace(secrets["api_key"])
	if apiKey == "" {
		return false, "API key is required"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.balanceURL(), nil)
	if err != nil {
		return false, "Connection error"
	}
	request.Header.Set("api-key", apiKey)
	request.Header.Set("Accept", "application/json")
	response, err := p.httpClient().Do(request)
	if err != nil {
		if isRequestTimeout(err) {
			return false, "Connection timeout"
		}
		return false, "Connection error"
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return false, "Invalid API key"
	}
	if response.StatusCode != http.StatusOK {
		return false, "An error occurred"
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		if isRequestTimeout(err) {
			return false, "Connection timeout"
		}
		return false, "Connection error"
	}
	var parsed struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Data    struct {
			SMSBalance json.RawMessage `json:"sms_balance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return false, "Invalid API response"
	}
	if parsed.Status != "success" {
		message := parsed.Message
		if message == "" {
			message = "Invalid API response"
		}
		return false, redactSecrets(message, apiKey, secrets["api_key"])
	}
	balance := "unknown"
	if len(parsed.Data.SMSBalance) > 0 && string(parsed.Data.SMSBalance) != "null" {
		var text string
		if err := json.Unmarshal(parsed.Data.SMSBalance, &text); err == nil {
			if text != "" {
				balance = text
			}
		} else {
			balance = string(parsed.Data.SMSBalance)
		}
	}
	return true, redactSecrets("Connection successful. Account balance: "+balance, apiKey, secrets["api_key"])
}
