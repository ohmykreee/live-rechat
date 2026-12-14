package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestPairingHostsUsesBackendAddresses(t *testing.T) {
	certPEM, keyPEM := selfSignedCertificate(t, "live.example.com")
	cfg := config.Default()
	cfg.Server.Host = "192.0.2.44"
	cfg.Server.HTTPS = true
	cfg.Server.TLSCertPEM = certPEM
	cfg.Server.TLSKeyPEM = keyPEM

	got := pairingHosts(cfg, false)
	want := []string{"live.example.com", "192.0.2.44"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected pairing hosts: %#v, want %#v", got, want)
	}

	cfg.Server.HTTPS = false
	got = pairingHosts(cfg, false)
	want = []string{"192.0.2.44"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("inactive certificate must not add a domain: %#v, want %#v", got, want)
	}

	cfg.Server.HTTPS = true
	got = pairingHosts(cfg, true)
	want = []string{"127.0.0.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loopback pairing hosts: %#v, want %#v", got, want)
	}
}

func TestDGLabPairingIgnoresRequestHost(t *testing.T) {
	ts, application := newTestServer(t)
	cfg := application.Config()
	cfg.Server.Host = "0.0.0.0"
	if _, err := application.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/consumers/dglab/pairing", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "proxy.example.com"
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.StatusCode)
	}
	var pairing struct {
		URLs []string `json:"urls"`
	}
	if err := json.NewDecoder(response.Body).Decode(&pairing); err != nil {
		t.Fatal(err)
	}
	if len(pairing.URLs) == 0 {
		t.Fatal("expected at least one pairing url")
	}
	for _, pairingURL := range pairing.URLs {
		if strings.Contains(pairingURL, "proxy.example.com") {
			t.Fatalf("pairing url must not use the request host: %s", pairingURL)
		}
	}
}
