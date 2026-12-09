// idle rate-limit buckets accumulate without bound
// a recently used rate-limit bucket is evicted by the idle sweep
// a spoofed non-ip forwarded hop becomes the rate-limit key
// the remote address is ignored when a forwarded hop is present
// an empty forwarded hop becomes the rate-limit key
package ratelimit

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestBucketEvictsIdleStates(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	bucket := NewBucket(60)
	bucket.now = func() time.Time { return now }
	for i := 0; i < 1100; i++ {
		bucket.Allow(fmt.Sprintf("key-%d", i))
	}
	if len(bucket.states) < 1024 {
		t.Fatalf("setup: expected many states, got %d", len(bucket.states))
	}
	active := "active-key"
	bucket.Allow(active)
	now = now.Add(59 * time.Second)
	bucket.Allow(active)
	now = now.Add(2 * time.Second)
	bucket.Allow("fresh-key")
	if _, present := bucket.states[active]; !present {
		t.Fatal("recently used bucket was evicted")
	}
	if len(bucket.states) > 3 {
		t.Fatalf("idle buckets were not evicted: %d states remain", len(bucket.states))
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name       string
		forwarded  string
		remoteAddr string
		want       string
	}{
		{"valid first hop wins", "203.0.113.7, 70.41.3.18", "192.0.2.1:1234", "203.0.113.7"},
		{"non-ip first hop falls through to the next valid hop", "garbage, 203.0.113.7", "192.0.2.1:1234", "203.0.113.7"},
		{"all hops invalid falls back to remote address", "garbage, also-bad", "192.0.2.1:1234", "192.0.2.1"},
		{"empty hops are skipped", " , 203.0.113.7", "192.0.2.1:1234", "203.0.113.7"},
		{"no forwarded header uses remote address", "", "192.0.2.1:1234", "192.0.2.1"},
		{"ipv6 first hop wins", "2001:db8::1, 203.0.113.7", "192.0.2.1:1234", "2001:db8::1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &http.Request{RemoteAddr: tc.remoteAddr, Header: http.Header{}}
			if tc.forwarded != "" {
				req.Header.Set("X-Forwarded-For", tc.forwarded)
			}
			if got := ClientIP(req); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
