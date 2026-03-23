package metrics

import (
	"net/http/httptest"
	"testing"
)

func TestNewAndHandler(t *testing.T) {
	m := New()
	if m == nil || m.RPCDuration == nil {
		t.Fatalf("expected metrics instance")
	}

	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("expected 200 from metrics handler, got %d", w.Code)
	}
}
