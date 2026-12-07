package rendering

import (
	"encoding/json"
	"strconv"
	"strings"
)

type Subscriber struct {
	FirstName  *string
	LastName   *string
	Email      *string
	ExternalID string
}

func RenderString(input string, subscriber Subscriber, variables map[string]any) string {
	var builder strings.Builder
	rest := input
	for {
		open := strings.Index(rest, "{{")
		if open < 0 {
			builder.WriteString(rest)
			break
		}
		builder.WriteString(rest[:open])
		after := rest[open+2:]
		closeIndex := strings.Index(after, "}}")
		if closeIndex < 0 {
			builder.WriteString(rest[open:])
			break
		}
		expression := strings.TrimSpace(after[:closeIndex])
		builder.WriteString(resolvePath(expression, subscriber, variables))
		rest = after[closeIndex+2:]
	}
	return builder.String()
}

func RenderValue(value any, subscriber Subscriber, variables map[string]any) any {
	switch typed := value.(type) {
	case string:
		return RenderString(typed, subscriber, variables)
	case map[string]any:
		rendered := make(map[string]any, len(typed))
		for key, item := range typed {
			rendered[key] = RenderValue(item, subscriber, variables)
		}
		return rendered
	case []any:
		rendered := make([]any, len(typed))
		for index, item := range typed {
			rendered[index] = RenderValue(item, subscriber, variables)
		}
		return rendered
	default:
		return value
	}
}

func RenderPayload(payload map[string]any, subscriber Subscriber, variables map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}
	rendered, ok := RenderValue(payload, subscriber, variables).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return rendered
}

func resolvePath(expression string, subscriber Subscriber, variables map[string]any) string {
	if expression == "" {
		return ""
	}
	segments := strings.Split(expression, ".")
	for index := range segments {
		segments[index] = strings.TrimSpace(segments[index])
	}
	if segments[0] == "subscriber" {
		return resolveSubscriberPath(segments, subscriber)
	}
	if variables == nil {
		return ""
	}
	current, present := variables[segments[0]]
	if !present {
		return ""
	}
	for _, segment := range segments[1:] {
		nested, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, present = nested[segment]
		if !present {
			return ""
		}
	}
	return renderLeaf(current)
}

func resolveSubscriberPath(segments []string, subscriber Subscriber) string {
	if len(segments) != 2 {
		return ""
	}
	switch segments[1] {
	case "first_name":
		return dereference(subscriber.FirstName)
	case "last_name":
		return dereference(subscriber.LastName)
	case "email":
		return dereference(subscriber.Email)
	case "external_id":
		return subscriber.ExternalID
	default:
		return ""
	}
}

func dereference(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func renderLeaf(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.FormatInt(int64(typed), 10)
	case int8:
		return strconv.FormatInt(int64(typed), 10)
	case int16:
		return strconv.FormatInt(int64(typed), 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint:
		return strconv.FormatUint(uint64(typed), 10)
	case uint8:
		return strconv.FormatUint(uint64(typed), 10)
	case uint16:
		return strconv.FormatUint(uint64(typed), 10)
	case uint32:
		return strconv.FormatUint(uint64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}
