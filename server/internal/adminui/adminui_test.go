// embedded-clean-checkout-serves-503
// bare-checkout-missing-index-returns-problem-json

package adminui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedHandlerWithoutAssets(t *testing.T) {
	if hasIndex(Embedded()) {
		t.Skip("control-plane UI assets are embedded in this build")
	}
	recorder := httptest.NewRecorder()
	Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /admin status %d, want 503", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); !strings.Contains(contentType, "application/problem+json") {
		t.Fatalf("GET /admin Content-Type %q, want application/problem+json", contentType)
	}
}
