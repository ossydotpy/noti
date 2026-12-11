// a missing override keeps the stored default
// a nested override keeps untouched sibling defaults
// a scalar array or null override replaces the stored value
// an empty override map leaves the defaults unchanged
// the merged result does not share maps or slices with its inputs

package controlplane

import (
	"reflect"
	"testing"
)

func TestMergeTemplateVariables(t *testing.T) {
	defaults := map[string]any{
		"note": "saved",
		"user": map[string]any{"name": "Ada", "tier": "gold"},
		"tags": []any{"a", "b"},
	}
	merged := MergeTemplateVariables(defaults, map[string]any{
		"user": map[string]any{"name": "Grace"},
		"tags": []any{"c"},
		"note": nil,
	})
	want := map[string]any{
		"note": nil,
		"user": map[string]any{"name": "Grace", "tier": "gold"},
		"tags": []any{"c"},
	}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("merged variables: got %#v, want %#v", merged, want)
	}

	merged["user"].(map[string]any)["name"] = "Mutated"
	merged["tags"].([]any)[0] = "mutated"
	if defaults["user"].(map[string]any)["name"] != "Ada" || defaults["tags"].([]any)[0] != "a" {
		t.Fatalf("merged result shares state with inputs: %#v", defaults)
	}

	if got := MergeTemplateVariables(defaults, map[string]any{}); !reflect.DeepEqual(got, defaults) {
		t.Fatalf("empty overrides changed defaults: got %#v, want %#v", got, defaults)
	}

	if got := MergeTemplateVariables(nil, nil); len(got) != 0 {
		t.Fatalf("nil inputs: got %#v, want an empty map", got)
	}
}
