package config

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

// TLSMaterial returns the certificate chain and private key in PEM form.
// Certificate files supplied by a startup flag or environment variable take
// precedence over the inline PEM values stored in the configuration file.
func (c Config) TLSMaterial() (certPEM, keyPEM []byte, err error) {
	certFile := strings.TrimSpace(c.Server.TLSCertFile)
	keyFile := strings.TrimSpace(c.Server.TLSKeyFile)
	if certFile == "" && keyFile == "" {
		return []byte(c.Server.TLSCertPEM), []byte(c.Server.TLSKeyPEM), nil
	}
	if certFile == "" || keyFile == "" {
		return nil, nil, errors.New("provide the certificate and private key files together")
	}
	certPEM, err = os.ReadFile(certFile)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read certificate file %s: %w", certFile, err)
	}
	keyPEM, err = os.ReadFile(keyFile)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read private key file %s: %w", keyFile, err)
	}
	return certPEM, keyPEM, nil
}

// CertificateDomains returns the DNS names embedded in the first certificate
// of a PEM chain. It is used by the startup banner so users can see which
// hostname the configured certificate is valid for.
func CertificateDomains(certPEM string) []string {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || block.Type != "CERTIFICATE" {
		return nil
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(certificate.DNSNames)+1)
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		names = append(names, name)
	}
	for _, name := range certificate.DNSNames {
		add(name)
	}
	if len(certificate.DNSNames) == 0 {
		commonName := strings.TrimSpace(certificate.Subject.CommonName)
		if commonName != "" && net.ParseIP(commonName) == nil && !strings.ContainsAny(commonName, " /\\:") {
			add(commonName)
		}
	}
	return names
}
