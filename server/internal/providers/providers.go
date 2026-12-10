package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
)

type Message struct {
	Channel, To, Title, Body, ImageURL, Priority string
	Data                                         map[string]string
}

type Result struct {
	Status                              lifecycle.DeliveryStatus
	ExternalID, ErrorCode, ErrorMessage string
	Retryable, DeactivateDevice         bool
}

type Provider interface {
	Key() string
	Channel() string
	ConfigSchema() *jsonschema.Schema
	SchemaDocument() []byte
	Send(ctx context.Context, msg Message, cfg json.RawMessage, secrets map[string]string) (Result, error)
}

type Registry struct {
	providers map[string]Provider
}

func NewRegistry(providers ...Provider) *Registry {
	registry := &Registry{providers: make(map[string]Provider, len(providers))}
	for _, provider := range providers {
		registry.providers[provider.Key()] = provider
	}
	return registry
}

func (r *Registry) Get(key string) (Provider, bool) {
	provider, ok := r.providers[key]
	return provider, ok
}

func (r *Registry) ValidateConfig(key string, cfg json.RawMessage) error {
	provider, ok := r.Get(key)
	if !ok {
		return fmt.Errorf("unknown provider type %q", key)
	}
	schema := provider.ConfigSchema()
	if schema == nil {
		return nil
	}
	effective := cfg
	if len(bytes.TrimSpace(effective)) == 0 {
		effective = json.RawMessage("{}")
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(effective))
	if err != nil {
		return fmt.Errorf("parse provider config for %q: %w", key, err)
	}
	if err := schema.Validate(instance); err != nil {
		return fmt.Errorf("invalid provider config for %q: %w", key, err)
	}
	return nil
}

type Tester interface {
	TestConnection(ctx context.Context, cfg json.RawMessage, secrets map[string]string) (bool, string)
}

type TypeInfo struct {
	Key            string
	Channel        string
	SchemaDocument json.RawMessage
}

func (r *Registry) Types() []TypeInfo {
	keys := make([]string, 0, len(r.providers))
	for key := range r.providers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	infos := make([]TypeInfo, 0, len(keys))
	for _, key := range keys {
		provider := r.providers[key]
		info := TypeInfo{Key: key, Channel: provider.Channel(), SchemaDocument: json.RawMessage(provider.SchemaDocument())}
		infos = append(infos, info)
	}
	return infos
}

func Bundled() *Registry {
	return NewRegistry(NewExpoProvider(), NewFCMProvider(), NewAPNsProvider(), NewArkeselProvider(), NewHubtelProvider())
}

func ResolveSecrets(refs json.RawMessage) (map[string]string, error) {
	secrets := map[string]string{}
	trimmed := bytes.TrimSpace(refs)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return secrets, nil
	}
	var envRefs map[string]string
	if err := json.Unmarshal(refs, &envRefs); err != nil {
		return nil, fmt.Errorf("parse secret_env_refs: %w", err)
	}
	for logicalName, envName := range envRefs {
		value, present := os.LookupEnv(envName)
		if !present || value == "" {
			return nil, fmt.Errorf("secret env var %q for %q is not set or empty", envName, logicalName)
		}
		secrets[logicalName] = value
	}
	return secrets, nil
}

func compileSchema(document []byte, location string) *jsonschema.Schema {
	decoded, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		panic(err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(location, decoded); err != nil {
		panic(err)
	}
	schema, err := compiler.Compile(location)
	if err != nil {
		panic(err)
	}
	return schema
}

func cloneMessage(msg Message) Message {
	if msg.Data != nil {
		data := make(map[string]string, len(msg.Data))
		for key, value := range msg.Data {
			data[key] = value
		}
		msg.Data = data
	}
	return msg
}

func isEmptyConfig(cfg json.RawMessage) bool {
	return len(bytes.TrimSpace(cfg)) == 0
}
