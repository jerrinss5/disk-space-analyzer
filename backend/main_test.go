package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidatePathRejectsEscapes(t *testing.T) {
	for _, p := range []string{"relative", "/etc/passwd", baseDir + "/../etc", baseDir + "x"} {
		if got, err := validatePath(p); err == nil {
			t.Errorf("validatePath(%q) = %q, want an error", p, got)
		}
	}
}

func TestHealth(t *testing.T) {
	w := httptest.NewRecorder()
	healthHandler(w, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}
