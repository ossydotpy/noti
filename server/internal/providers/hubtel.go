package providers

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
)

//go:embed schemas/hubtel.json
var hubtelConfigSchemaDocument []byte

var hubtelConfigSchema = compileSchema(hubtelConfigSchemaDocument, "hubtel-config.json")

const hubtelDefaultBaseURL = "https://sms.hubtel.com/v1/messages/send"

const hubtelDefaultMessagesURL = "https://sms.hubtel.com/v1/messages"

var defaultHubtelHTTPClient = &http.Client{Timeout: 10 * time.Second}

type HubtelProvider struct {
	HTTPClient  *http.Client
	BaseURL     string
	MessagesURL string
}

func NewHubtelProvider() *HubtelProvider {
	return &HubtelProvider{BaseURL: hubtelDefaultBaseURL, MessagesURL: hubtelDefaultMessagesURL}
}

func (p *HubtelProvider) Key() string {
	return "hubtel"
}

func (p *HubtelProvider) Channel() string {
	return "sms"
}

func (p *HubtelProvider) ConfigSchema() *jsonschema.Schema {
	return hubtelConfigSchema
}

func (p *HubtelProvider) SchemaDocument() []byte {
	return hubtelConfigSchemaDocument
}

func (p *HubtelProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return defaultHubtelHTTPClient
}

func (p *HubtelProvider) baseURL() string {
	if p.BaseURL != "" {
		return p.BaseURL
	}
	return hubtelDefaultBaseURL
}

func (p *HubtelProvider) messagesURL() string {
	if p.MessagesURL != "" {
		return p.MessagesURL
	}
	return hubtelDefaultMessagesURL
}

type hubtelConfig struct {
	SenderID string `json:"sender_id"`
}

func formatHubtelPhone(number string) string {
	if strings.HasPrefix(number, "+") {
		return number
	}
	if strings.HasPrefix(number, "0") {
		return "+233" + number[1:]
	}
	if strings.HasPrefix(number, "233") {
		return "+" + number
	}
	return "+233" + number
}

func truncateHubtelBody(text string) string {
	runes := []rune(text)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return text
}

func (p *HubtelProvider) Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error) {
	var config hubtelConfig
	if !isEmptyConfig(cfg) {
		if err := json.Unmarshal(cfg, &config); err != nil {
			return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
		}
	}
	clientID := strings.TrimSpace(secrets["client_id"])
	clientSecret := strings.TrimSpace(secrets["client_secret"])
	requestURL, err := url.Parse(p.baseURL())
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
	query := requestURL.Query()
	query.Set("clientid", clientID)
	query.Set("clientsecret", clientSecret)
	query.Set("from", strings.TrimSpace(config.SenderID))
	query.Set("to", formatHubtelPhone(msg.To))
	query.Set("content", msg.Body)
	requestURL.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return failedResult("invalid-provider-config", "invalid-provider-config", false, false), nil
	}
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
	if response.StatusCode == http.StatusCreated {
		return Result{Status: lifecycle.DeliverySent}, nil
	}
	redactedBody := redactSecrets(string(body), clientID, clientSecret, secrets["client_id"], secrets["client_secret"])
	message := fmt.Sprintf("Hubtel error: %d %s", response.StatusCode, truncateHubtelBody(redactedBody))
	if response.StatusCode >= 500 {
		return failedResult("provider-server-error", message, true, false), nil
	}
	return failedResult("provider-error", message, false, false), nil
}

func (p *HubtelProvider) TestConnection(ctx context.Context, _ json.RawMessage, secrets map[string]string) (bool, string) {
	clientID := strings.TrimSpace(secrets["client_id"])
	clientSecret := strings.TrimSpace(secrets["client_secret"])
	if clientID == "" || clientSecret == "" {
		return false, "Client ID and Client Secret are required"
	}
	requestURL, err := url.Parse(p.messagesURL())
	if err != nil {
		return false, "Connection error"
	}
	query := requestURL.Query()
	query.Set("limit", "1")
	requestURL.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return false, "Connection error"
	}
	credentials := base64.StdEncoding.EncodeToString([]byte(clientID + ":" + clientSecret))
	request.Header.Set("Authorization", "Basic "+credentials)
	response, err := p.httpClient().Do(request)
	if err != nil {
		if isRequestTimeout(err) {
			return false, "Connection timeout"
		}
		return false, "Connection error"
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return true, "Connection successful. Credentials are valid."
	}
	if response.StatusCode == http.StatusUnauthorized {
		return false, "Invalid credentials"
	}
	return false, fmt.Sprintf("API error: HTTP %d", response.StatusCode)
}
