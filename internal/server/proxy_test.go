package server

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPFromTrustedProxy(t *testing.T) {
	resolver := newProxyResolver("192.0.2.0/24, 2001:db8::/32")
	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		wantIP     string
		wantVia    string
	}{
		{
			name:       "forwarded for",
			remoteAddr: "192.0.2.10:1234",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.5, 192.0.2.10"},
			wantIP:     "203.0.113.5",
			wantVia:    "X-Forwarded-For",
		},
		{
			name:       "cloudflare wins over forwarded for",
			remoteAddr: "192.0.2.10:1234",
			headers: map[string]string{
				"CF-Connecting-IP": "198.51.100.20",
				"X-Forwarded-For":  "203.0.113.5",
			},
			wantIP:  "198.51.100.20",
			wantVia: "CF-Connecting-IP",
		},
		{
			name:       "real ip",
			remoteAddr: "192.0.2.10:1234",
			headers:    map[string]string{"X-Real-IP": "203.0.113.7"},
			wantIP:     "203.0.113.7",
			wantVia:    "X-Real-IP",
		},
		{
			name:       "rfc forwarded",
			remoteAddr: "192.0.2.10:1234",
			headers:    map[string]string{"Forwarded": `for="[2001:db8::1]:4711";proto=https`},
			wantIP:     "2001:db8::1",
			wantVia:    "Forwarded",
		},
		{
			name:       "ipv6 proxy",
			remoteAddr: "[2001:db8::10]:1234",
			headers:    map[string]string{"X-Forwarded-For": "2001:db8::99"},
			wantIP:     "2001:db8::99",
			wantVia:    "X-Forwarded-For",
		},
		{
			name:       "untrusted peer ignores headers",
			remoteAddr: "198.51.100.1:1234",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.5"},
			wantIP:     "198.51.100.1",
		},
		{
			name:       "invalid header falls back to peer",
			remoteAddr: "192.0.2.10:1234",
			headers:    map[string]string{"X-Real-IP": "unknown"},
			wantIP:     "192.0.2.10",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/", nil)
			request.RemoteAddr = test.remoteAddr
			for name, value := range test.headers {
				request.Header.Set(name, value)
			}
			ip, via := resolver.clientIP(request)
			if ip == nil || ip.String() != test.wantIP {
				t.Fatalf("client IP = %v, want %s", ip, test.wantIP)
			}
			if via != test.wantVia {
				t.Fatalf("via = %q, want %q", via, test.wantVia)
			}
		})
	}
}

func TestParseIPToken(t *testing.T) {
	tests := map[string]string{
		"192.0.2.1":         "192.0.2.1",
		"192.0.2.1:8080":    "192.0.2.1",
		" 203.0.113.9 ":     "203.0.113.9",
		"[2001:db8::1]:443": "2001:db8::1",
		"2001:db8::1":       "2001:db8::1",
		`"198.51.100.4"`:    "198.51.100.4",
		"unknown":           "",
		"_hidden":           "",
		"not-an-ip":         "",
	}
	for raw, want := range tests {
		got := parseIPToken(raw)
		if want == "" {
			if got != nil {
				t.Fatalf("parseIPToken(%q) = %v, want nil", raw, got)
			}
			continue
		}
		if got == nil || got.String() != want {
			t.Fatalf("parseIPToken(%q) = %v, want %s", raw, got, want)
		}
	}
}
