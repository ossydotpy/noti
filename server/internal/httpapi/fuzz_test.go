// feed cursor round-trip accepts a non-UUID id or re-encodes to a different id or created_at
// broadcast or subscriber cursor decoding accepts a non-UUID id
// limit parsing accepts a value outside the 1 to 100 range or reports the wrong limit field message

package httpapi

import (
	"encoding/base64"
	"strconv"
	"testing"
	"time"
)

const fuzzCursorID = "11111111-1111-1111-1111-111111111111"

var fuzzCursorCreatedAt = time.Date(2026, time.December, 9, 10, 11, 12, 0, time.UTC)

func FuzzDecodeFeedCursorRoundTripsUUID(f *testing.F) {
	seeds := []string{
		encodeFeedCursor(fuzzCursorCreatedAt, fuzzCursorID),
		encodeFeedCursor(fuzzCursorCreatedAt, "not-a-uuid"),
		base64.RawURLEncoding.EncodeToString([]byte(`{"id":"` + fuzzCursorID + `"}`)),
		base64.RawURLEncoding.EncodeToString([]byte(`{"created_at":"2026-12-09T10:11:12Z","id":"` + fuzzCursorID + `"}`)),
		base64.RawURLEncoding.EncodeToString([]byte(`{"created_at":`)),
		base64.RawURLEncoding.EncodeToString([]byte(`{}`)),
		"not-a-cursor",
		"====",
		"",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		cursor, ok := decodeFeedCursor(raw)
		if !ok {
			return
		}
		if _, valid := parseUUID(cursor.ID); !valid {
			t.Fatalf("decoded cursor %q with non-UUID id %q", raw, cursor.ID)
		}
		reencoded := encodeFeedCursor(cursor.CreatedAt, cursor.ID)
		roundTripped, ok := decodeFeedCursor(reencoded)
		if !ok {
			t.Fatalf("re-encoded cursor %q from %q no longer decodes", reencoded, raw)
		}
		if roundTripped.ID != cursor.ID || !roundTripped.CreatedAt.Equal(cursor.CreatedAt) {
			t.Fatalf("round trip of %q produced id %q created_at %v, want id %q created_at %v", raw, roundTripped.ID, roundTripped.CreatedAt, cursor.ID, cursor.CreatedAt)
		}
	})
}

func FuzzDecodeBroadcastAndSubscriberCursorRejectsNonUUID(f *testing.F) {
	seeds := []string{
		encodeFeedCursor(fuzzCursorCreatedAt, fuzzCursorID),
		base64.RawURLEncoding.EncodeToString([]byte(`{"id":"` + fuzzCursorID + `"}`)),
		base64.RawURLEncoding.EncodeToString([]byte(`{"id":"nope"}`)),
		"not-a-cursor",
		"",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if cursor, ok := decodeBroadcastCursor(raw); ok {
			if _, valid := parseUUID(cursor.ID); !valid {
				t.Fatalf("broadcast cursor %q decoded with non-UUID id %q", raw, cursor.ID)
			}
		}
		if cursor, ok := decodeSubscriberCursor(raw); ok {
			if _, valid := parseUUID(cursor.ID); !valid {
				t.Fatalf("subscriber cursor %q decoded with non-UUID id %q", raw, cursor.ID)
			}
		}
	})
}

func FuzzParseListLimitBoundsDefault(f *testing.F) {
	for _, seed := range []string{"1", "2", "50", "100", "0", "101", "-1", "abc", "", " 5", "5 "} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		fields := map[string]string{}
		limit := parseListLimit(raw, fields)
		message, reported := fields["limit"]
		if raw == "" {
			if limit != 50 || reported {
				t.Fatalf("empty limit parsed to %d with message %q reported=%v", limit, message, reported)
			}
			return
		}
		parsed, err := strconv.Atoi(raw)
		if err == nil && parsed >= 1 && parsed <= 100 {
			if limit != parsed || reported {
				t.Fatalf("limit %q parsed to %d with message %q reported=%v", raw, limit, message, reported)
			}
			return
		}
		if limit != 50 || message != "limit must be an integer between 1 and 100" {
			t.Fatalf("invalid limit %q parsed to %d with message %q", raw, limit, message)
		}
	})
}
