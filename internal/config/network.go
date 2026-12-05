package config

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

// ParseIPRanges parses a comma-separated list of IP addresses and CIDR blocks.
// It is used for the trusted reverse proxy list, which only controls whether
// forwarded headers are read for logging. It never grants or denies access.
func ParseIPRanges(raw string) ([]*net.IPNet, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	networks := make([]*net.IPNet, 0, strings.Count(raw, ",")+1)
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			_, network, err := net.ParseCIDR(item)
			if err != nil {
				return nil, fmt.Errorf("\"%s\" is not a valid IP range", item)
			}
			networks = append(networks, network)
			continue
		}
		ip := net.ParseIP(strings.Trim(item, "[]"))
		if ip == nil {
			return nil, fmt.Errorf("\"%s\" is not a valid IP address", item)
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	if len(networks) == 0 {
		return nil, errors.New("enter at least one IP address or IP range")
	}
	return networks, nil
}

// IPInRanges reports whether ip belongs to any of the parsed networks.
func IPInRanges(ip net.IP, networks []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, network := range networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
