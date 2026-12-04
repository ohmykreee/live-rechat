package config

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"strings"
)

// CertificateDomains returns the DNS names embedded in the first certificate
// of a PEM chain. It is used by the startup banner so users can see which
// hostname the imported certificate is valid for.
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
