package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestServeHTTPS(t *testing.T) {
	certPEM, keyPEM := selfSignedCertificate(t, "example.com")
	certDir := t.TempDir()
	certPath := filepath.Join(certDir, "cert.pem")
	keyPath := filepath.Join(certDir, "key.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		apply func(*config.Config)
	}{
		{"inline", func(cfg *config.Config) {
			cfg.Server.TLSCertPEM = certPEM
			cfg.Server.TLSKeyPEM = keyPEM
		}},
		{"files", func(cfg *config.Config) {
			cfg.Server.TLSCertFile = certPath
			cfg.Server.TLSKeyFile = keyPath
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := config.Default()
			cfg.Server.Port = 0
			cfg.Server.HTTPS = true
			test.apply(&cfg)
			runtime := config.Runtime{
				ConfigPath:   filepath.Join(dir, "config.toml"),
				ConfigDir:    dir,
				DataDir:      filepath.Join(dir, "data"),
				DatabasePath: filepath.Join(dir, "data", "live-rechat.db"),
			}
			if err := os.MkdirAll(filepath.Dir(runtime.DatabasePath), 0o755); err != nil {
				t.Fatal(err)
			}
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			application, err := app.New(cfg, runtime, logger)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			application.Start(ctx)
			defer application.Stop()

			s := New(application, logger, fstest.MapFS{
				"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>test</title>")},
			})
			baseURL, err := s.Listen()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(baseURL, "https://") {
				t.Fatalf("unexpected base URL: %q", baseURL)
			}
			go func() { _ = s.Serve() }()
			defer func() {
				shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer shutdownCancel()
				_ = s.Shutdown(shutdownCtx)
			}()

			client := &http.Client{Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			}}
			response, err := client.Get("https://" + s.listener.Addr().String() + "/api/health")
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("unexpected status: %d", response.StatusCode)
			}
			if response.TLS == nil {
				t.Fatal("expected a TLS connection")
			}
		})
	}
}

func selfSignedCertificate(t *testing.T, commonName string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     []string{commonName},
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
