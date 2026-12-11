package providers

import (
	"context"
	_ "embed"
	"encoding/json"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/any_object.json
var anyObjectSchemaDocument []byte

var anyObjectSchema = compileSchema(anyObjectSchemaDocument, "any-object.json")

type FakeProvider struct {
	ProviderKey     string
	ProviderChannel string
	SendResult      Result
	SendError       error
	SendFunc        func(Message) Result

	mu       sync.Mutex
	messages []Message
}

func NewFakeProvider(key, channel string) *FakeProvider {
	return &FakeProvider{ProviderKey: key, ProviderChannel: channel}
}

func (f *FakeProvider) Key() string {
	return f.ProviderKey
}

func (f *FakeProvider) Channel() string {
	return f.ProviderChannel
}

func (f *FakeProvider) ConfigSchema() *jsonschema.Schema {
	return anyObjectSchema
}

func (f *FakeProvider) SchemaDocument() []byte {
	return anyObjectSchemaDocument
}

func (f *FakeProvider) Send(_ context.Context, msg Message, _ json.RawMessage, _ map[string]string) (Result, error) {
	f.mu.Lock()
	f.messages = append(f.messages, cloneMessage(msg))
	sendFunc := f.SendFunc
	sendResult := f.SendResult
	sendError := f.SendError
	f.mu.Unlock()
	if sendFunc != nil {
		return sendFunc(msg), nil
	}
	return sendResult, sendError
}

func (f *FakeProvider) Messages() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	messages := make([]Message, len(f.messages))
	for i, msg := range f.messages {
		messages[i] = cloneMessage(msg)
	}
	return messages
}
