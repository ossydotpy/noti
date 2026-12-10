package controlplane

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/ossydotpy/noti/server/internal/providers"
)

var ProjectSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var TopicSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
var EnvRefPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var RequiredSecretsByType = map[string][]string{
	"expo":    {"access_token"},
	"fcm":     {"private_key"},
	"apns":    {"auth_key"},
	"arkesel": {"api_key"},
	"hubtel":  {"client_id", "client_secret"},
}

const (
	AdminScopeRead = "read"
	AdminScopeFull = "full"
)

type FieldErrors map[string]string

func (fields FieldErrors) Add(field string, message string) {
	if existing, present := fields[field]; present && existing != "" {
		fields[field] = existing + "; " + message
		return
	}
	fields[field] = message
}

func (fields FieldErrors) Empty() bool {
	return len(fields) == 0
}

func (fields FieldErrors) Messages() []string {
	keys := SortedKeys(fields)
	messages := make([]string, 0, len(keys))
	for _, key := range keys {
		messages = append(messages, fields[key])
	}
	return messages
}

func SortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func SortedProviderTypes() []string {
	return SortedKeys(RequiredSecretsByType)
}

func Slugify(name string) string {
	var builder strings.Builder
	inSeparatorRun := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			inSeparatorRun = false
		} else if !inSeparatorRun {
			builder.WriteByte('-')
			inSeparatorRun = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func ParseSecretRef(raw string) (string, bool) {
	if strings.HasPrefix(raw, "${") {
		if !strings.HasSuffix(raw, "}") {
			return "", false
		}
		inner := raw[2 : len(raw)-1]
		if !EnvRefPattern.MatchString(inner) {
			return "", false
		}
		return inner, true
	}
	if !EnvRefPattern.MatchString(raw) {
		return "", false
	}
	return raw, true
}

func CanonicalJSONBytes(raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return []byte("{}"), nil
	}
	var decoded any
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func CanonicalJSONValue(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return CanonicalJSONBytes(raw)
}

func ValidateProject(slug string, name string) FieldErrors {
	fields := FieldErrors{}
	if slug == "" {
		fields.Add("slug", "slug is required")
	} else if !ProjectSlugPattern.MatchString(slug) {
		fields.Add("slug", fmt.Sprintf("invalid slug %q: must match ^[a-z0-9][a-z0-9-]*$", slug))
	}
	if name == "" {
		fields.Add("name", "name is required")
	}
	return fields
}

func ResolveTopicSlug(name string, slug string) (string, FieldErrors) {
	fields := FieldErrors{}
	if name == "" {
		fields.Add("name", "name is required")
	}
	if slug != "" {
		if !TopicSlugPattern.MatchString(slug) {
			fields.Add("slug", fmt.Sprintf("invalid topic slug %q", slug))
		}
		return slug, fields
	}
	if name == "" {
		return "", fields
	}
	derived := Slugify(name)
	if derived == "" {
		fields.Add("slug", fmt.Sprintf("cannot derive slug from name %q", name))
	}
	return derived, fields
}

func ValidateTemplate(name string, channel string, content map[string]any) FieldErrors {
	fields := FieldErrors{}
	if name == "" {
		fields.Add("name", "name is required")
	}
	if channel != "push" && channel != "sms" && channel != "*" {
		fields.Add("channel", fmt.Sprintf("invalid channel %q: must be one of push, sms, *", channel))
	}
	if content == nil {
		fields.Add("content", "content is required")
		return fields
	}
	allowedKeys := map[string]bool{"title": true, "body": true, "data_payload": true, "image_url": true}
	unsupported := []string{}
	for key := range content {
		if !allowedKeys[key] {
			unsupported = append(unsupported, key)
		}
	}
	sort.Strings(unsupported)
	if len(unsupported) > 0 {
		fields.Add("content", fmt.Sprintf("unsupported content key(s): %s", strings.Join(unsupported, ", ")))
	}
	bodyValue, bodyPresent := content["body"]
	if !bodyPresent {
		fields.Add("content", "content.body is required")
	} else if _, isString := bodyValue.(string); !isString {
		fields.Add("content", "content.body must be a string")
	}
	for _, key := range []string{"title", "image_url"} {
		if value, present := content[key]; present {
			if _, isString := value.(string); !isString {
				fields.Add("content", fmt.Sprintf("content.%s must be a string", key))
			}
		}
	}
	if value, present := content["data_payload"]; present {
		if _, isMap := value.(map[string]any); !isMap {
			fields.Add("content", "content.data_payload must be a map")
		}
	}
	return fields
}

type ProviderValidation struct {
	Channel        string
	ConfigJSON     []byte
	SecretRefsJSON []byte
	Fields         FieldErrors
}

func ValidateProviderWrite(registry *providers.Registry, providerType string, configRaw json.RawMessage, secretRefs map[string]string) ProviderValidation {
	fields := FieldErrors{}
	implementation, registryKnown := registry.Get(providerType)
	_, secretsKnown := RequiredSecretsByType[providerType]
	channel := ""
	if registryKnown {
		channel = implementation.Channel()
	}
	if !registryKnown || !secretsKnown {
		fields.Add("type", fmt.Sprintf("unknown provider type %q (valid types: %s)", providerType, strings.Join(SortedProviderTypes(), ", ")))
	}
	configJSON := []byte("{}")
	trimmedConfig := bytes.TrimSpace(configRaw)
	if len(trimmedConfig) > 0 {
		var configObject map[string]any
		if err := json.Unmarshal(trimmedConfig, &configObject); err != nil || configObject == nil {
			fields.Add("config", fmt.Sprintf("invalid config for provider type %q: must be a JSON object", providerType))
		} else {
			canonical, err := CanonicalJSONBytes(trimmedConfig)
			if err != nil {
				fields.Add("config", fmt.Sprintf("invalid config for provider type %q: must be a JSON object", providerType))
			} else {
				configJSON = canonical
				if registryKnown {
					if err := registry.ValidateConfig(providerType, configJSON); err != nil {
						fields.Add("config", err.Error())
					}
				}
			}
		}
	} else if registryKnown {
		if err := registry.ValidateConfig(providerType, configJSON); err != nil {
			fields.Add("config", err.Error())
		}
	}
	if secretRefs == nil {
		secretRefs = map[string]string{}
	}
	if secretsKnown {
		accepted := append([]string{}, RequiredSecretsByType[providerType]...)
		sort.Strings(accepted)
		acceptedSet := map[string]bool{}
		for _, key := range accepted {
			acceptedSet[key] = true
		}
		normalizedRefs := map[string]string{}
		for _, logicalName := range SortedKeys(secretRefs) {
			rawEnvVarName := secretRefs[logicalName]
			envVarName, validRef := ParseSecretRef(rawEnvVarName)
			if !acceptedSet[logicalName] {
				fields.Add("secret_env_refs", fmt.Sprintf("secret key %q is not accepted for provider type %q (accepted: %s)", logicalName, providerType, strings.Join(accepted, ", ")))
				continue
			}
			if !validRef {
				fields.Add("secret_env_refs", fmt.Sprintf("invalid secret env var name %q for %q", rawEnvVarName, logicalName))
				continue
			}
			normalizedRefs[logicalName] = envVarName
			if os.Getenv(envVarName) == "" {
				fields.Add("secret_env_refs", fmt.Sprintf("secret env var %q for %q is not set or empty", envVarName, logicalName))
			}
		}
		secretRefs = normalizedRefs
		missing := []string{}
		for _, requiredName := range accepted {
			if _, present := secretRefs[requiredName]; !present {
				missing = append(missing, requiredName)
			}
		}
		if len(missing) > 0 {
			fields.Add("secret_env_refs", fmt.Sprintf("missing required secret(s) for provider type %q: %s", providerType, strings.Join(missing, ", ")))
		}
	}
	secretRefsJSON, err := json.Marshal(secretRefs)
	if err != nil {
		secretRefsJSON = []byte("{}")
	}
	return ProviderValidation{
		Channel:        channel,
		ConfigJSON:     configJSON,
		SecretRefsJSON: secretRefsJSON,
		Fields:         fields,
	}
}

func ParseSecretRefs(raw []byte) (map[string]string, error) {
	refs := map[string]string{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return refs, nil
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		return nil, err
	}
	if refs == nil {
		refs = map[string]string{}
	}
	return refs, nil
}

func SecretStatuses(refs map[string]string) map[string]string {
	statuses := map[string]string{}
	for logicalName, envVarName := range refs {
		if os.Getenv(envVarName) != "" {
			statuses[logicalName] = "set"
		} else {
			statuses[logicalName] = "missing"
		}
	}
	return statuses
}

type ProviderTypeCatalogEntry struct {
	Type            string          `json:"type"`
	Channel         string          `json:"channel"`
	RequiredSecrets []string        `json:"required_secrets"`
	ConfigSchema    json.RawMessage `json:"config_schema,omitempty"`
}

func ProviderTypeCatalog(registry *providers.Registry) []ProviderTypeCatalogEntry {
	entries := []ProviderTypeCatalogEntry{}
	for _, info := range registry.Types() {
		required := RequiredSecretsByType[info.Key]
		if required == nil {
			required = []string{}
		}
		entries = append(entries, ProviderTypeCatalogEntry{
			Type:            info.Key,
			Channel:         info.Channel,
			RequiredSecrets: append([]string{}, required...),
			ConfigSchema:    info.SchemaDocument,
		})
	}
	return entries
}
