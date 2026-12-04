package config

import (
	"net"
	"testing"
)

func TestParseIPRanges(t *testing.T) {
	networks, err := ParseIPRanges(" 127.0.0.1, 10.0.0.0/8, 2001:db8::/32, ::1 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(networks) != 4 {
		t.Fatalf("unexpected network count: %d", len(networks))
	}
	for _, test := range []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"10.5.6.7", true},
		{"192.168.1.1", false},
		{"2001:db8::5", true},
		{"::1", true},
		{"2001:db9::5", false},
	} {
		if got := IPInRanges(net.ParseIP(test.ip), networks); got != test.want {
			t.Fatalf("%s: got %v, want %v", test.ip, got, test.want)
		}
	}
}

func TestParseIPRangesRejectsInvalidValues(t *testing.T) {
	for _, raw := range []string{"not-an-ip", "10.0.0.0/33", "127.0.0.1, bad", " , "} {
		if _, err := ParseIPRanges(raw); err == nil {
			t.Fatalf("expected %q to fail", raw)
		}
	}
	if networks, err := ParseIPRanges(""); err != nil || networks != nil {
		t.Fatalf("empty value should mean no ranges: %v %v", networks, err)
	}
}
