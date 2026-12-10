// a panicking handler drops the connection instead of answering 500 problem+json
// a recovered panic is logged without its value or stack trace
// a panic after a partial write produces a second response or loses the error log line
package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/ossydotpy/noti/server/internal/problem"
)

var mintedRequestIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func capturedLogger() (*slog.Logger, *bytes.Buffer) {
	buffer := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buffer, nil)), buffer
}

func decodeLogLines(t *testing.T, buffer *bytes.Buffer) []map[string]any {
	t.Helper()
	lines := []map[string]any{}
	for _, raw := range strings.Split(strings.TrimSpace(buffer.String()), "\n") {
		if raw == "" {
			continue
		}
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("decode log line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

func serveTestRequest(handler http.Handler, method string, target string, header http.Header) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, nil)
	for name, values := range header {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func panicRouter(t *testing.T, logger *slog.Logger) http.Handler {
	t.Helper()
	router := chi.NewRouter()
	installObservability(router, logger)
	router.Get("/panic", func(http.ResponseWriter, *http.Request) {
		panic("secret panic detail")
	})
	router.Get("/panic-after-write", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("secret panic detail")
	})
	return router
}

func TestPanicRecoveredAsInternalErrorProblem(t *testing.T) {
	logger, _ := capturedLogger()
	recorder := serveTestRequest(panicRouter(t, logger), http.MethodGet, "/panic", nil)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic response status = %d, want 500", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Fatalf("panic response Content-Type = %q, want application/problem+json", got)
	}
	if !mintedRequestIDPattern.MatchString(recorder.Header().Get(requestIDHeader)) {
		t.Fatalf("panic response X-Request-Id = %q, want 32 lowercase hex characters", recorder.Header().Get(requestIDHeader))
	}
	var body problem.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode panic problem body %q: %v", recorder.Body.String(), err)
	}
	if body.Code != "internal_error" {
		t.Fatalf("panic problem code = %q, want internal_error", body.Code)
	}
	if strings.Contains(recorder.Body.String(), "secret panic detail") {
		t.Fatalf("panic problem body leaked panic text: %s", recorder.Body.String())
	}
}

func TestPanicLoggedWithValueAndStack(t *testing.T) {
	logger, buffer := capturedLogger()
	recorder := serveTestRequest(panicRouter(t, logger), http.MethodGet, "/panic", nil)
	lines := decodeLogLines(t, buffer)
	if len(lines) != 1 {
		t.Fatalf("panic produced %d log lines, want 1", len(lines))
	}
	line := lines[0]
	if line["panic"] != "secret panic detail" {
		t.Fatalf("panic log field panic = %v, want secret panic detail", line["panic"])
	}
	stack, _ := line["stack"].(string)
	if !strings.Contains(stack, "httpapi.") {
		t.Fatalf("panic log stack = %q, want a Go stack trace", stack)
	}
	if line["request_id"] != recorder.Header().Get(requestIDHeader) {
		t.Fatalf("panic log request_id = %v, want %q", line["request_id"], recorder.Header().Get(requestIDHeader))
	}
}

func TestPanicAfterPartialWriteLogsErrorWithoutSecondResponse(t *testing.T) {
	logger, buffer := capturedLogger()
	recorder := serveTestRequest(panicRouter(t, logger), http.MethodGet, "/panic-after-write", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("partial-write panic status = %d, want the already-committed 200", recorder.Code)
	}
	if recorder.Body.String() != "partial" {
		t.Fatalf("partial-write panic body = %q, want the already-written partial body", recorder.Body.String())
	}
	lines := decodeLogLines(t, buffer)
	if len(lines) != 1 {
		t.Fatalf("partial-write panic produced %d log lines, want 1", len(lines))
	}
	line := lines[0]
	if line["level"] != "ERROR" {
		t.Fatalf("partial-write panic log level = %v, want ERROR", line["level"])
	}
	if line["panic"] != "secret panic detail" {
		t.Fatalf("partial-write panic log field panic = %v, want secret panic detail", line["panic"])
	}
}
