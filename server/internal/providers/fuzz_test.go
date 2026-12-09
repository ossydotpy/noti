// arbitrary phone strings make Arkesel normalization keep separators, keep a leading zero, or change an already-normalized number
// arbitrary phone strings make Hubtel formatting return a number without a leading plus or lose the plus, zero and 233-prefix mapping
// arbitrary bodies make Expo response parsing panic, map a non-object body to something other than a terminal invalid-json-response, or produce a failure with an empty error code or message

package providers

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
)

func FuzzNormalizeArkeselPhoneStripsSeparators(f *testing.F) {
	seeds := []string{
		"+233 24-123 4567",
		"0241234567",
		"233241234567",
		"241234567",
		"0",
		"00",
		"233",
		"",
		" +233-024-123-4567 ",
		"abc",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		got := normalizeArkeselPhone(input)
		for _, r := range got {
			if unicode.IsSpace(r) || r == '-' || r == '+' {
				t.Fatalf("normalized %q to %q, which keeps a separator", input, got)
			}
		}
		if strings.HasPrefix(got, "0") {
			t.Fatalf("normalized %q to %q, which keeps a leading zero", input, got)
		}
		if renormalized := normalizeArkeselPhone(got); renormalized != got {
			t.Fatalf("normalizing %q from %q produced %q", got, input, renormalized)
		}
	})
}

func FuzzFormatHubtelPhoneCarriesCountryPrefix(f *testing.F) {
	seeds := []string{
		"+233241234567",
		"0241234567",
		"233555000111",
		"555000111",
		"0",
		"233",
		"",
		"+",
		"abc",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		got := formatHubtelPhone(input)
		if !strings.HasPrefix(got, "+") {
			t.Fatalf("formatted %q to %q, which has no leading plus", input, got)
		}
		if strings.HasPrefix(input, "+") && got != input {
			t.Fatalf("formatted %q to %q, which drops the leading plus passthrough", input, got)
		}
		if strings.HasPrefix(input, "0") && got != "+233"+input[1:] {
			t.Fatalf("formatted %q to %q, want +233 followed by the number without the zero", input, got)
		}
		if strings.HasPrefix(input, "233") && got != "+"+input {
			t.Fatalf("formatted %q to %q, want + followed by the number", input, got)
		}
	})
}

func FuzzParseExpoResponseMapsMalformedJSON(f *testing.F) {
	seeds := []string{
		`{"data":{"id":"ticket-object","status":"ok"}}`,
		`{"data":[{"id":"ticket-array","status":"ok"}]}`,
		`{"data":{"status":"ok"}}`,
		`{"errors":[{"code":"DeviceNotRegistered","message":"upstream says no"}]}`,
		`{"errors":[{"code":"MessageRateExceeded"}]}`,
		`{"errors":[{"code":"SomeNewError","message":"upstream says no"}]}`,
		`{"data":{"status":"error","message":"bad ticket","details":{"error":"InvalidCredentials"}}}`,
		`{"data":[{"status":"error","message":"bad ticket","details":{"error":"MessageTooBig"}}]}`,
		`not-json{`,
		`{"errors":`,
		`[1,2]`,
		`"x"`,
		`123`,
		``,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		result := parseExpoResponse([]byte(body))
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &decoded); err != nil {
			if result.Status != lifecycle.DeliveryFailed || result.ErrorCode != "invalid-json-response" {
				t.Fatalf("malformed body %q mapped to status %q code %q", body, result.Status, result.ErrorCode)
			}
			if result.Retryable || result.DeactivateDevice {
				t.Fatalf("malformed body %q mapped to retryable %v deactivate %v", body, result.Retryable, result.DeactivateDevice)
			}
			return
		}
		if result.Status == lifecycle.DeliveryFailed && (result.ErrorCode == "" || result.ErrorMessage == "") {
			t.Fatalf("error body %q mapped to empty code %q or message %q", body, result.ErrorCode, result.ErrorMessage)
		}
	})
}
