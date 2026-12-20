package config

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/buffrr/letsdane"
	"github.com/miekg/dns"
)

// fixedResolver answers every name with the same addresses and key.
type fixedResolver struct {
	ips  []net.IP
	tlsa *dns.TLSA
}

func (r fixedResolver) LookupIP(context.Context, string, string) ([]net.IP, bool, error) {
	return r.ips, true, nil
}

func (r fixedResolver) LookupTLSA(context.Context, string, string, string) ([]*dns.TLSA, bool, error) {
	return []*dns.TLSA{r.tlsa}, true, nil
}

func selfSigned(t *testing.T, name string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: name},
		DNSNames:     []string{name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
}

func serveTLS(t *testing.T, l net.Listener, cert tls.Certificate, body string) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, body)
	}))
	srv.Listener.Close()
	srv.Listener = l
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // rejected handshakes are expected
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
}

// A site can have several addresses, and one of them may belong to a server
// that isn't set up for it. The order they are looked up in is random.
func TestProxyTriesOtherAddressesWhenOneHasTheWrongKey(t *testing.T) {
	v4 := net.ParseIP("127.0.0.1")
	v6 := net.ParseIP("::1")

	l4, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l4.Addr().String())
	l6, err := net.Listen("tcp", net.JoinHostPort("::1", port))
	if err != nil {
		l4.Close()
		t.Skipf("needs the same port on ::1: %v", err)
	}

	right, wrong := selfSigned(t, "listed"), selfSigned(t, "dprofile")
	serveTLS(t, l4, right, "right server")
	serveTLS(t, l6, wrong, "wrong server")

	published := &dns.TLSA{Hdr: dns.RR_Header{Name: "_443._tcp.listed.", Rrtype: dns.TypeTLSA, Class: dns.ClassINET}}
	if err := published.Sign(3, 1, 1, right.Leaf); err != nil {
		t.Fatal(err)
	}

	ca, key, err := letsdane.NewAuthority("test", "test", time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)

	for _, tc := range []struct {
		name string
		ips  []net.IP
		want string // empty if the site must not load
	}{
		{"right address first", []net.IP{v4, v6}, "right server"},
		{"wrong address first", []net.IP{v6, v4}, "right server"},
		{"only the wrong address", []net.IP{v6}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := letsdane.Config{Certificate: ca, PrivateKey: key, Validity: time.Hour, Resolver: fixedResolver{tc.ips, published}}
			h, err := c.NewHandler()
			if err != nil {
				t.Fatal(err)
			}
			proxy := httptest.NewServer(h)
			defer proxy.Close()
			proxyURL, _ := url.Parse(proxy.URL)

			client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
				Proxy:             http.ProxyURL(proxyURL),
				TLSClientConfig:   &tls.Config{RootCAs: roots},
				DisableKeepAlives: true,
			}}
			resp, err := client.Get("https://listed:" + port + "/")
			if tc.want == "" {
				if err == nil {
					resp.Body.Close()
					t.Fatal("loaded a site whose key doesn't match the published one")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if body, _ := io.ReadAll(resp.Body); string(body) != tc.want {
				t.Errorf("got %q, want %q", body, tc.want)
			}
		})
	}
}
