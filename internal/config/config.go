package config

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"github.com/buffrr/letsdane"
	"io/ioutil"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

const AppName = "Fingertip"
const AppId = "io.github.acosmrkas.fingertip"

// OriginalAppId is the ID of the app released by Impervious.
const OriginalAppId = "com.impervious.fingertip"
const CertFileName = "fingertip.crt"
const CertKeyFileName = "private.key"
const CertName = "DNSSEC"

type App struct {
	Path        string
	CertPath    string
	keyPath     string
	DNSProcPath string
	Proxy       letsdane.Config
	ProxyAddr   string
	Version     string

	Store *Store
	Debug Debugger
}

func getOrCreateDir() (string, error) {
	home, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	p := path.Join(home, AppName)
	if _, err := os.Stat(p); err != nil {
		if err := os.Mkdir(p, 0700); err != nil {
			return "", err
		}
	}

	return p, nil
}

func loadX509KeyPair(certFile, keyFile string) (tls.Certificate, error) {
	certPEMBlock, err := ioutil.ReadFile(certFile)
	if err != nil {
		return tls.Certificate{}, err
	}

	keyPEMBlock, err := ioutil.ReadFile(keyFile)
	if err != nil {
		return tls.Certificate{}, err
	}

	return tls.X509KeyPair(certPEMBlock, keyPEMBlock)
}

func (c *App) loadCA() (*x509.Certificate, interface{}, error) {
	var x509c *x509.Certificate
	var priv interface{}
	var err error

	c.CertPath, c.keyPath, err = c.getOrCreateCA()
	if err != nil {
		return nil, nil, err
	}

	var cert tls.Certificate
	if cert, err = loadX509KeyPair(c.CertPath, c.keyPath); err != nil {
		return nil, nil, err
	}

	priv = cert.PrivateKey
	if x509c, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
		return nil, nil, err
	}

	return x509c, priv, nil
}

func getPACScript(proxyAddr string, names []string) string {
	skippedNames := fmt.Sprintf(`'%s'`, strings.Join(names, `', '`))

	pac := fmt.Sprintf(`
function FindProxyForURL(url, host) {
    var skipped = [ %s ];

    // skip any TLD in the list 
    var tld = host;
    var lastDot = tld.lastIndexOf('.');
    if (lastDot != -1) {
      tld = tld.substr(lastDot+1);
    }
    tld = tld.toLowerCase();

    if (skipped.includes(tld)) {
      return 'DIRECT';
    }

    // skip IP addresses
    var isIpV4Addr = /^(\d+.){3}\d+$/;
    if (isIpV4Addr.test(host)) {
       return "DIRECT";
    }

    // loosely check if IPv6
    if (lastDot == -1 && host.split(':').length > 2) {
      return "DIRECT";
    }

    return "PROXY %s";
}
`, skippedNames, proxyAddr)

	return pac
}

func NewConfig() (*App, error) {
	var err error
	c := &App{}
	if c.Path, err = getOrCreateDir(); err != nil {
		return nil, fmt.Errorf("failed creating config: %v", err)
	}

	c.Proxy.Constraints = nameConstraints
	c.Proxy.SkipNameChecks = false
	c.Proxy.Verbose = false
	c.Proxy.Validity = time.Hour
	c.Proxy.ContentHandler = &contentHandler{c}
	if c.Proxy.Certificate, c.Proxy.PrivateKey, err = c.loadCA(); err != nil {
		return nil, fmt.Errorf("failed creating config: %v", err)
	}

	c.Debug.NewProbe()
	c.Store, _ = readStore(path.Join(c.Path, "init"), c.Version, nil)

	return c, nil
}

type contentHandler struct {
	config *App
}

func (c *contentHandler) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "" || req.URL.Path == "/" {
		url := GetProxyURL(c.config.ProxyAddr)
		statusTmpl.Execute(rw, onBoardingTmplData{
			CertPath:      c.config.CertPath,
			CertLink:      url + "/" + CertFileName,
			PACLink:       url + "/proxy.pac",
			Version:       c.config.Version,
			NavSetupLink:  url + "/setup",
			NavStatusLink: url,
		})
		return
	}

	if req.URL.Path == "/setup" {
		url := GetProxyURL(c.config.ProxyAddr)
		setupTmpl.Execute(rw, onBoardingTmplData{
			CertPath:      c.config.CertPath,
			CertLink:      url + "/" + CertFileName,
			PACLink:       url + "/proxy.pac",
			Version:       c.config.Version,
			NavSetupLink:  url + "/setup",
			NavStatusLink: url,
		})
		return
	}

	if req.URL.Path == "/"+CertFileName {
		rw.Header().Set("Content-Type", "application/x-x509-ca-cert")
		rw.Write(pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: c.config.Proxy.Certificate.Raw,
		}))

		return
	}

	if req.URL.Path == "/info.json" {
		if req.URL.Query().Get("init") == "1" {
			c.config.Debug.NewProbe()
		}

		rw.Header().Set("Content-Type", "application/json")
		data, _ := json.Marshal(c.config.Debug.GetInfo())
		rw.Write(data)
		c.config.Debug.Ping()
		return
	}

	if req.URL.Path == "/proxy.pac" {
		rw.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		var names []string
		for n := range nameConstraints {
			names = append(names, n)
		}
		fmt.Fprint(rw, getPACScript(c.config.ProxyAddr, names))
		return
	}
}

func GetProxyURL(addr string) string {
	parts := strings.SplitN(addr, ":", 2)
	if len(parts) < 2 {
		return addr
	}

	if parts[0] == "" {
		parts[0] = "127.0.0.1"
	}

	return "http://" + strings.Join(parts, ":")
}

func init() {
	// Skip reserved names in RFC2606 and special use TLDs such as .local
	// https://datatracker.ietf.org/doc/html/rfc2606
	var testNames = []string{"localhost", "test", "invalid", "example", "local"}
	for _, name := range testNames {
		nameConstraints[name] = struct{}{}
	}
}
