package config

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The handler has nowhere to report a template error, so a page that fails to
// render is cut short.
func TestPagesRenderCompletely(t *testing.T) {
	for _, page := range []string{"/", "/setup"} {
		rec := httptest.NewRecorder()
		handler := &contentHandler{&App{ProxyAddr: DefaultProxyAddr, Version: "1.2.3"}}
		handler.ServeHTTP(rec, httptest.NewRequest("GET", page, nil))
		if body := rec.Body.String(); !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
			t.Errorf("%s is cut short after %d bytes", page, len(body))
		}
	}
}
