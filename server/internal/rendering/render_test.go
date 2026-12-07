// subscriber fields substitute first_name last_name email external_id
// plain template variables substitute by key
// dotted paths descend through nested maps
// missing variable or missing path segment renders empty
// unknown subscriber fields and subscriber alone render empty
// surrounding whitespace inside braces is trimmed
// non-string scalars render via strconv formatting and maps or slices render empty
// data_payload rendering recurses into nested maps and slices and leaves non-strings unchanged
// strings without template syntax pass through unchanged
// unclosed template syntax passes through unchanged

package rendering_test

import (
	"testing"

	"github.com/ossydotpy/noti/server/internal/rendering"
)

func strPtr(value string) *string {
	return &value
}

func TestRenderStringSubscriberFields(t *testing.T) {
	subscriber := rendering.Subscriber{
		FirstName:  strPtr("Ada"),
		LastName:   strPtr("Lovelace"),
		Email:      strPtr("ada@example.com"),
		ExternalID: "user_1",
	}
	got := rendering.RenderString("{{subscriber.first_name}} {{subscriber.last_name}} {{subscriber.email}} {{subscriber.external_id}}", subscriber, nil)
	want := "Ada Lovelace ada@example.com user_1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringSubscriberNullAndUnknownFields(t *testing.T) {
	subscriber := rendering.Subscriber{ExternalID: "user_2"}
	got := rendering.RenderString("[{{subscriber.first_name}}][{{subscriber.phone_number}}][{{subscriber}}][{{subscriber.first_name.extra}}]", subscriber, nil)
	want := "[][][][]"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringVariablesAndDottedPaths(t *testing.T) {
	variables := map[string]any{
		"name": "Grace",
		"user": map[string]any{"name": "Lin", "address": map[string]any{"city": "Oslo"}},
	}
	got := rendering.RenderString("{{name}}/{{user.name}}/{{user.address.city}}", rendering.Subscriber{}, variables)
	want := "Grace/Lin/Oslo"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringMissingRendersEmpty(t *testing.T) {
	variables := map[string]any{"user": map[string]any{"name": "Lin"}}
	got := rendering.RenderString("[{{missing}}][{{user.missing}}][{{user.name.deeper}}][{{missing.deeper}}]", rendering.Subscriber{}, variables)
	want := "[][][][]"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringWhitespaceVariants(t *testing.T) {
	subscriber := rendering.Subscriber{FirstName: strPtr("Ada")}
	got := rendering.RenderString("{{subscriber.first_name}}|{{ subscriber.first_name }}|{{\tsubscriber.first_name\n}}", subscriber, nil)
	want := "Ada|Ada|Ada"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringNonStringScalars(t *testing.T) {
	variables := map[string]any{
		"count": float64(42),
		"ratio": float64(1.5),
		"flag":  true,
		"whole": int64(7),
		"obj":   map[string]any{"a": "b"},
		"list":  []any{"x"},
	}
	got := rendering.RenderString("{{count}} {{ratio}} {{flag}} {{whole}} [{{obj}}] [{{list}}]", rendering.Subscriber{}, variables)
	want := "42 1.5 true 7 [] []"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderValueRecursesDataPayload(t *testing.T) {
	subscriber := rendering.Subscriber{ExternalID: "user_9"}
	variables := map[string]any{"user": map[string]any{"name": "Grace"}}
	payload := map[string]any{
		"plain":  "keep",
		"greet":  "Hello {{user.name}}",
		"nested": map[string]any{"who": "{{subscriber.external_id}}", "num": float64(3)},
		"list":   []any{"{{user.name}}", float64(2), true, map[string]any{"deep": "{{missing}}"}},
		"num":    float64(10),
	}
	got := rendering.RenderValue(payload, subscriber, variables)
	rendered, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("rendered payload type %T, want map[string]any", got)
	}
	if rendered["plain"] != "keep" || rendered["greet"] != "Hello Grace" || rendered["num"] != float64(10) {
		t.Fatalf("unexpected rendered payload: %v", rendered)
	}
	nested, ok := rendered["nested"].(map[string]any)
	if !ok || nested["who"] != "user_9" || nested["num"] != float64(3) {
		t.Fatalf("unexpected nested payload: %v", rendered["nested"])
	}
	list, ok := rendered["list"].([]any)
	if !ok || len(list) != 4 || list[0] != "Grace" || list[1] != float64(2) || list[2] != true {
		t.Fatalf("unexpected list payload: %v", rendered["list"])
	}
	deep, ok := list[3].(map[string]any)
	if !ok || deep["deep"] != "" {
		t.Fatalf("unexpected deep payload: %v", list[3])
	}
	if payload["greet"] != "Hello {{user.name}}" {
		t.Fatalf("rendering mutated input payload: %v", payload)
	}
}

func TestRenderStringPassthrough(t *testing.T) {
	got := rendering.RenderString("plain { text } without templates", rendering.Subscriber{}, nil)
	want := "plain { text } without templates"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderStringUnclosedPassthrough(t *testing.T) {
	got := rendering.RenderString("open {{subscriber.first_name", rendering.Subscriber{FirstName: strPtr("Ada")}, nil)
	want := "open {{subscriber.first_name"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
