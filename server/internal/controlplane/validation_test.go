// an in-app template channel is accepted
// an unknown template channel is rejected

package controlplane

import "testing"

func TestValidateTemplateAcceptsInAppChannel(t *testing.T) {
	content := map[string]any{"body": "Your order is on its way."}
	if fields := ValidateTemplate("order_shipped", "in_app", content); !fields.Empty() {
		t.Fatalf("in_app template should validate, got %v", fields)
	}
}

func TestValidateTemplateRejectsUnknownChannel(t *testing.T) {
	content := map[string]any{"body": "Your order is on its way."}
	if fields := ValidateTemplate("order_shipped", "email", content); fields["channel"] == "" {
		t.Fatalf("unknown channel should be rejected, got %v", fields)
	}
}
