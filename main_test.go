package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestCertificateConsoleURLsRequireHTTPS(t *testing.T) {
	certPEM, _ := bannerTestCertificate(t)
	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.Server.Port = 8420
	cfg.Server.TLSCertPEM = certPEM

	if got := certificateConsoleURLs(cfg); len(got) != 0 {
		t.Fatalf("HTTPS disabled must not advertise certificate domains: %#v", got)
	}

	cfg.Server.HTTPS = true
	got := certificateConsoleURLs(cfg)
	if len(got) != 1 || got[0] != "https://example.com:8420/" {
		t.Fatalf("unexpected certificate console URLs: %#v", got)
	}
}

func TestCertificateConsoleURLsFromFiles(t *testing.T) {
	certPEM, keyPEM := bannerTestCertificate(t)
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.Server.Port = 8420
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertFile = certPath
	cfg.Server.TLSKeyFile = keyPath
	got := certificateConsoleURLs(cfg)
	if len(got) != 1 || got[0] != "https://example.com:8420/" {
		t.Fatalf("unexpected certificate console URLs: %#v", got)
	}
}

func TestConsoleURLs(t *testing.T) {
	certPEM, _ := bannerTestCertificate(t)
	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.Server.Port = 8420
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.TLSCertPEM = certPEM

	urls := consoleURLs(cfg, "http://127.0.0.1:8420/")
	if len(urls) == 0 || urls[0] != "http://127.0.0.1:8420/" {
		t.Fatalf("HTTPS disabled must list the listen address first: %#v", urls)
	}
	for _, url := range urls {
		if strings.Contains(url, "example.com") {
			t.Fatalf("HTTPS disabled must not list certificate domains: %#v", urls)
		}
	}

	cfg.Server.HTTPS = true
	urls = consoleURLs(cfg, "https://127.0.0.1:8420")
	if len(urls) < 2 || urls[0] != "https://example.com:8420/" || urls[1] != "https://127.0.0.1:8420/" {
		t.Fatalf("certificate domain must come first, loopback second: %#v", urls)
	}

	cfg.Server.Host = "example.com"
	urls = consoleURLs(cfg, "https://example.com:8420")
	if len(urls) != 1 || urls[0] != "https://example.com:8420/" {
		t.Fatalf("the listen address must not repeat the certificate domain: %#v", urls)
	}
}

func TestBannerLines(t *testing.T) {
	certPEM, _ := bannerTestCertificate(t)
	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.Server.Port = 8420
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.TLSCertPEM = certPEM
	rt := config.Runtime{ConfigPath: `D:\ReChat\config.toml`, DatabasePath: `D:\ReChat\data\live-rechat.db`}

	lines := strings.Join(bannerLines(cfg, rt, consoleURLs(cfg, "http://127.0.0.1:8420"), `D:\ReChat\logs\live-rechat.log`), "\n")
	if strings.Contains(lines, "弹幕层") {
		t.Fatalf("banner must not contain an overlay line:\n%s", lines)
	}
	if strings.Contains(lines, "example.com") {
		t.Fatalf("banner must not show a domain while HTTPS is off:\n%s", lines)
	}
	if !strings.Contains(lines, bannerDivider+"\n  提示") {
		t.Fatalf("banner must separate the warning with a divider:\n%s", lines)
	}

	cfg.Server.HTTPS = true
	lines = strings.Join(bannerLines(cfg, rt, consoleURLs(cfg, "https://127.0.0.1:8420"), `D:\ReChat\logs\live-rechat.log`), "\n")
	if !strings.Contains(lines, "  控制台   https://example.com:8420/\n           https://127.0.0.1:8420/") {
		t.Fatalf("banner must label the certificate domain as the console and list loopback after it:\n%s", lines)
	}
	if !strings.Contains(lines, `  日志     D:\ReChat\logs\live-rechat.log`) {
		t.Fatalf("banner missing the log path:\n%s", lines)
	}

	cfg.Server.Host = "127.0.0.1"
	lines = strings.Join(bannerLines(cfg, rt, consoleURLs(cfg, "https://127.0.0.1:8420"), ""), "\n")
	if strings.Contains(lines, "提示") {
		t.Fatalf("loopback banner must not show the warning:\n%s", lines)
	}
	if !strings.Contains(lines, bannerDivider+"\n  按 Ctrl+C 退出") {
		t.Fatalf("banner must keep the bottom divider without a warning:\n%s", lines)
	}

	cfg.App.Language = "en"
	lines = strings.Join(bannerLines(cfg, rt, consoleURLs(cfg, "https://127.0.0.1:8420"), ""), "\n")
	if !strings.Contains(lines, "Console") || !strings.Contains(lines, "Press Ctrl+C to exit") {
		t.Fatalf("banner should follow the English language:\n%s", lines)
	}
}

func TestExternalConsoleURLs(t *testing.T) {
	cfg := config.Default()
	cfg.App.Language = "zh-Hans"
	cfg.Server.Port = 8420
	for _, host := range []string{"127.0.0.1", "localhost", "192.168.1.5", "::1"} {
		cfg.Server.Host = host
		if urls := externalConsoleURLs(cfg); len(urls) != 0 {
			t.Fatalf("host %s must not add wildcard URLs: %#v", host, urls)
		}
	}

	cfg.Server.Host = "0.0.0.0"
	urls := externalConsoleURLs(cfg)
	for _, url := range urls {
		if !strings.HasPrefix(url, "http://") || strings.Contains(url, "127.0.0.1") || strings.Contains(url, "fe80") {
			t.Fatalf("unexpected external console URL: %q", url)
		}
	}

	cfg.Server.HTTPS = true
	for _, url := range externalConsoleURLs(cfg) {
		if !strings.HasPrefix(url, "https://") {
			t.Fatalf("HTTPS external console URL was not https: %q", url)
		}
	}
}

func bannerTestCertificate(t *testing.T) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "example.com"},
		DNSNames:     []string{"example.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return string(certPEM), string(keyPEM)
}
