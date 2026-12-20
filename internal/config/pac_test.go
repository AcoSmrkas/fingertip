package config

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func servedPAC(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handler := &contentHandler{&App{ProxyAddr: DefaultProxyAddr}}
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/proxy.pac", nil))
	return rec.Body.String()
}

func TestPACSkipsCurrentICANNTLDs(t *testing.T) {
	pac := servedPAC(t)
	for _, tld := range []string{"com", "org", "kids", "merck", "music", "spa", "web", "xn--4dbrk0ce", "localhost"} {
		if !strings.Contains(pac, "'"+tld+"'") {
			t.Errorf(".%s goes through the proxy", tld)
		}
	}
}

func TestPACProxiesHandshakeTLDs(t *testing.T) {
	pac := servedPAC(t)
	// Mew Names, and two TLDs that ICANN has retired
	for _, tld := range []string{"erg", "ergo", "duck", "fiat"} {
		if strings.Contains(pac, "'"+tld+"'") {
			t.Errorf(".%s doesn't go through the proxy", tld)
		}
	}
}
