package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"workoverlord/internal/application"
	"workoverlord/internal/storage/memory"
)

func TestMCPRouteIsMountedSeparately(t *testing.T) {
	svc := application.New(memory.New(), memory.NewBlobStore())
	called := false
	h := NewHandler(svc, WithMCP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("MCP route not mounted: called=%v status=%d", called, rec.Code)
	}
}
