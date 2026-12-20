package config

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/buffrr/letsdane"
)

// writeCA puts a CA that expires after validity in dir and returns its PEM.
func writeCA(t *testing.T, dir string, validity time.Duration) []byte {
	t.Helper()
	ca, key, err := letsdane.NewAuthority(CertName, CertName, validity, nameConstraints)
	if err != nil {
		t.Fatal(err)
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw})
	private := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(filepath.Join(dir, CertFileName), cert, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, CertKeyFileName), private, 0600); err != nil {
		t.Fatal(err)
	}
	return cert
}

func loadTestCA(t *testing.T, dir string) (*App, *x509.Certificate) {
	t.Helper()
	app := &App{Path: dir}
	cert, _, err := app.loadCA()
	if err != nil {
		t.Fatal(err)
	}
	return app, cert
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustNotInstall(t *testing.T) func(string) error {
	return func(path string) error {
		t.Errorf("unexpected certificate change for %s", path)
		return nil
	}
}

func TestFirstRunCreatesCAWithNothingToReplace(t *testing.T) {
	app, cert := loadTestCA(t, t.TempDir())

	if left := time.Until(cert.NotAfter); left < 364*24*time.Hour {
		t.Errorf("new CA expires in %v", left)
	}
	if app.CertReplaced() {
		t.Error("first CA reported as a replacement")
	}
}

func TestValidCAIsKept(t *testing.T) {
	dir := t.TempDir()
	want := writeCA(t, dir, 60*24*time.Hour)
	app, _ := loadTestCA(t, dir)

	if !bytes.Equal(readFile(t, app.CertPath), want) {
		t.Error("a CA with 60 days left was replaced")
	}
	if app.CertReplaced() {
		t.Error("kept CA reported as a replacement")
	}
}

func TestExpiringCAIsReplaced(t *testing.T) {
	for name, validity := range map[string]time.Duration{
		"expired":       -time.Hour,
		"one week left": 7 * 24 * time.Hour,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeCA(t, dir, validity)
			app, cert := loadTestCA(t, dir)

			if left := time.Until(cert.NotAfter); left < 364*24*time.Hour {
				t.Errorf("CA expires in %v after loading", left)
			}
			if !app.CertReplaced() {
				t.Error("replacement not reported")
			}

			// the new CA is the one on disk, and it stays
			_, again := loadTestCA(t, dir)
			if !again.Equal(cert) {
				t.Error("CA changed again on the next start")
			}
		})
	}
}

func TestCAWithoutItsKeyIsReplaced(t *testing.T) {
	dir := t.TempDir()
	writeCA(t, dir, 60*24*time.Hour)
	if err := os.Remove(filepath.Join(dir, CertKeyFileName)); err != nil {
		t.Fatal(err)
	}

	if app, _ := loadTestCA(t, dir); !app.CertReplaced() {
		t.Error("replacement not reported")
	}
}

func TestPrivateKeyIsOnlyReadableByOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes on Windows")
	}
	dir := t.TempDir()
	loadTestCA(t, dir)
	info, err := os.Stat(filepath.Join(dir, CertKeyFileName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Errorf("private key mode = %v", info.Mode())
	}
}

func TestTrustReplacedCertSwapsOldForNew(t *testing.T) {
	dir := t.TempDir()
	old := writeCA(t, dir, -time.Hour)
	app, _ := loadTestCA(t, dir)

	var installed, removed []byte
	err := app.TrustReplacedCert(
		func(path string) error { installed = readFile(t, path); return nil },
		func(path string) error { removed = readFile(t, path); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, readFile(t, app.CertPath)) {
		t.Error("the new CA was not installed")
	}
	if !bytes.Equal(removed, old) {
		t.Error("the old CA was not removed")
	}

	// done: nothing left for the next start
	app, _ = loadTestCA(t, dir)
	if app.CertReplaced() {
		t.Error("still reported as replaced after it was trusted")
	}
	if err := app.TrustReplacedCert(mustNotInstall(t), mustNotInstall(t)); err != nil {
		t.Error(err)
	}
}

func TestTrustIsRetriedOnTheNextStart(t *testing.T) {
	dir := t.TempDir()
	old := writeCA(t, dir, -time.Hour)
	app, _ := loadTestCA(t, dir)

	declined := errors.New("declined")
	err := app.TrustReplacedCert(func(string) error { return declined }, mustNotInstall(t))
	if !errors.Is(err, declined) {
		t.Fatalf("err = %v, want %v", err, declined)
	}

	app, _ = loadTestCA(t, dir)
	if !app.CertReplaced() {
		t.Fatal("replacement forgotten after a failed install")
	}

	// still removes the CA that was trusted before
	var removed []byte
	err = app.TrustReplacedCert(func(string) error { return nil },
		func(path string) error { removed = readFile(t, path); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(removed, old) {
		t.Error("the previously trusted CA was not removed")
	}
}
