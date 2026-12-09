// arbitrary template bytes make RenderString return a different string than the input when the template is unclosed
// arbitrary template bytes make RenderString panic
// arbitrary JSON values make RenderValue panic
// RenderValue mutates the payload it receives
// RenderValue changes the top-level kind of the value it renders

package rendering_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ossydotpy/noti/server/internal/rendering"
)

func fuzzSubscriber() rendering.Subscriber {
	firstName := "Ada"
	lastName := "Lovelace"
	email := "ada@example.com"
	return rendering.Subscriber{FirstName: &firstName, LastName: &lastName, Email: &email, ExternalID: "user_1"}
}

func fuzzVariables() map[string]any {
	return map[string]any{
		"name":  "Grace",
		"user":  map[string]any{"name": "Lin", "address": map[string]any{"city": "Oslo"}},
		"count": float64(42),
		"ratio": float64(1.5),
		"flag":  true,
		"whole": int64(7),
		"obj":   map[string]any{"a": "b"},
		"list":  []any{"x"},
	}
}

func FuzzRenderStringLeavesUnclosedSyntaxUnchanged(f *testing.F) {
	seeds := []string{
		"{{subscriber.first_name}} {{subscriber.last_name}} {{subscriber.email}} {{subscriber.external_id}}",
		"[{{subscriber.first_name}}][{{subscriber.phone_number}}][{{subscriber}}][{{subscriber.first_name.extra}}]",
		"{{name}}/{{user.name}}/{{user.address.city}}",
		"[{{missing}}][{{user.missing}}][{{user.name.deeper}}]",
		"{{subscriber.first_name}}|{{ subscriber.first_name }}",
		"{{count}} {{ratio}} {{flag}} {{whole}} [{{obj}}] [{{list}}]",
		"open {{subscriber.first_name",
		"prefix {{}} suffix",
		"{{",
		"}}",
		"{{}}{ {",
		"",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	subscriber := fuzzSubscriber()
	variables := fuzzVariables()
	f.Fuzz(func(t *testing.T, input string) {
		got := rendering.RenderString(input, subscriber, variables)
		open := strings.LastIndex(input, "{{")
		if open >= 0 && !strings.Contains(input[open+2:], "}}") && !strings.HasSuffix(got, input[open:]) {
			t.Fatalf("template %q rendered to %q, want the unclosed suffix %q unchanged", input, got, input[open:])
		}
	})
}

func FuzzRenderValueKeepsPayloadAndKind(f *testing.F) {
	seeds := []string{
		`{"plain":"keep","greet":"Hello {{user.name}}","nested":{"who":"{{subscriber.external_id}}","num":3},"list":["{{user.name}}",2,true,{"deep":"{{missing}}"}],"num":10}`,
		`"Hello {{name}}"`,
		`[1,"{{user.address.city}}",false,null,{"k":"{{subscriber.email}}"}]`,
		`{"empty":{}}`,
		`[]`,
		`null`,
		`true`,
		`3.5`,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	subscriber := fuzzSubscriber()
	variables := fuzzVariables()
	f.Fuzz(func(t *testing.T, document string) {
		var value any
		if err := json.Unmarshal([]byte(document), &value); err != nil {
			return
		}
		before, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal input %q: %v", document, err)
		}
		rendered := rendering.RenderValue(value, subscriber, variables)
		after, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal input after render %q: %v", document, err)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("RenderValue mutated payload %q from %s to %s", document, before, after)
		}
		switch typed := value.(type) {
		case map[string]any:
			if _, ok := rendered.(map[string]any); !ok {
				t.Fatalf("rendered map payload %q as %T", document, rendered)
			}
		case []any:
			if _, ok := rendered.([]any); !ok {
				t.Fatalf("rendered slice payload %q as %T", document, rendered)
			}
		case string:
			want := rendering.RenderString(typed, subscriber, variables)
			if rendered != want {
				t.Fatalf("rendered string payload %q as %q, want %q", typed, rendered, want)
			}
		default:
			if !reflect.DeepEqual(rendered, typed) {
				t.Fatalf("rendered scalar payload %q as %v, want %v", document, rendered, typed)
			}
		}
	})
}
