package config

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"time"

	"github.com/buffrr/letsdane"
)

const (
	certValidity = 365 * 24 * time.Hour
	// replace the CA this long before it expires, since that only
	// happens at startup
	certRenewBefore = 30 * 24 * time.Hour
	// the CA the OS may still trust, kept until it trusts the new one
	replacedCertFileName = "fingertip-replaced.crt"
)

// getOrCreateCA returns the paths of the CA certificate and its key. It creates
// them if they are missing, unusable or about to expire.
func (c *App) getOrCreateCA() (string, string, error) {
	certPath := path.Join(c.Path, CertFileName)
	keyPath := path.Join(c.Path, CertKeyFileName)
	if usableCA(certPath, keyPath) {
		return certPath, keyPath, nil
	}

	if err := c.keepReplacedCert(certPath); err != nil {
		return "", "", fmt.Errorf("couldn't replace CA: %v", err)
	}

	ca, priv, err := letsdane.NewAuthority(CertName, CertName, certValidity, nameConstraints)
	if err != nil {
		return "", "", fmt.Errorf("couldn't generate CA: %v", err)
	}
	if err := writePEM(keyPath, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(priv), 0600); err != nil {
		return "", "", fmt.Errorf("couldn't create CA private key file: %v", err)
	}
	if err := writePEM(certPath, "CERTIFICATE", ca.Raw, 0644); err != nil {
		return "", "", fmt.Errorf("couldn't create CA file: %v", err)
	}

	return certPath, keyPath, nil
}

func usableCA(certPath, keyPath string) bool {
	pair, err := loadX509KeyPair(certPath, keyPath)
	if err != nil {
		return false
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return false
	}

	return time.Until(cert.NotAfter) > certRenewBefore
}

// writePEM replaces the file in one step so that a crash can't leave half of it.
func writePEM(name, blockType string, data []byte, mode os.FileMode) error {
	tmp := name + ".tmp"
	// an existing file would keep its own mode
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: data}), mode); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

func (c *App) replacedCertPath() string {
	return path.Join(c.Path, replacedCertFileName)
}

// keepReplacedCert sets the current certificate aside for TrustReplacedCert.
func (c *App) keepReplacedCert(certPath string) error {
	// if one is still waiting, that's the one the OS trusts
	if c.CertReplaced() {
		return nil
	}
	if err := os.Rename(certPath, c.replacedCertPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// CertReplaced reports whether a new CA took the place of one that the OS may
// trust, and TrustReplacedCert hasn't succeeded yet.
func (c *App) CertReplaced() bool {
	_, err := os.Stat(c.replacedCertPath())
	return err == nil
}

// TrustReplacedCert installs the new CA and then uninstalls the one it replaced.
// If installing fails, CertReplaced stays true so that it can be tried again.
func (c *App) TrustReplacedCert(install, uninstall func(certPath string) error) error {
	if !c.CertReplaced() {
		return nil
	}
	if err := install(c.CertPath); err != nil {
		return err
	}

	// the old CA is of no use without its key, so this isn't worth failing for
	if err := uninstall(c.replacedCertPath()); err != nil {
		log.Printf("[WARN] config: couldn't uninstall the replaced certificate: %v", err)
	}
	return os.Remove(c.replacedCertPath())
}
