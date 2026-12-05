package server

import (
	"net"
	"net/http"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/config"
)

// proxyResolver reads client addresses forwarded by trusted reverse proxies.
// The result is only used for logging. Access is never granted or denied based
// on these headers.
type proxyResolver struct {
	trusted []*net.IPNet
}

func newProxyResolver(raw string) proxyResolver {
	networks, err := config.ParseIPRanges(raw)
	if err != nil {
		return proxyResolver{}
	}
	return proxyResolver{trusted: networks}
}

// clientIP returns the direct peer address, or the forwarded client address
// when the direct peer is a configured trusted proxy. The second return value
// names the header that supplied the address.
func (p proxyResolver) clientIP(r *http.Request) (net.IP, string) {
	direct := remoteIP(r)
	if direct == nil || !config.IPInRanges(direct, p.trusted) {
		return direct, ""
	}
	for _, header := range forwardedHeaders {
		value := strings.Join(r.Header.Values(header.name), ",")
		if value == "" {
			continue
		}
		if ip := header.parse(value); ip != nil {
			return ip, header.name
		}
	}
	return direct, ""
}

func remoteIP(r *http.Request) net.IP {
	host := strings.TrimSpace(r.RemoteAddr)
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	return net.ParseIP(strings.Trim(host, "[]"))
}

type forwardedHeader struct {
	name  string
	parse func(string) net.IP
}

// Common headers written by reverse proxy software (nginx, Apache, Envoy,
// Traefik, Caddy, HAProxy) and reverse proxy services (Cloudflare, Fastly,
// Fly.io, Azure, Akamai).
var forwardedHeaders = []forwardedHeader{
	{"CF-Connecting-IP", firstHeaderIP},
	{"True-Client-IP", firstHeaderIP},
	{"CloudFront-Viewer-Address", firstHeaderIP},
	{"X-Azure-ClientIP", firstHeaderIP},
	{"Fastly-Client-IP", firstHeaderIP},
	{"Fly-Client-IP", firstHeaderIP},
	{"X-Real-IP", firstHeaderIP},
	{"X-Envoy-External-Address", firstHeaderIP},
	{"X-ARR-Client-IP", firstHeaderIP},
	{"X-Client-IP", firstHeaderIP},
	{"X-Original-IP", firstHeaderIP},
	{"X-Original-Forwarded-For", firstHeaderIP},
	{"X-Forwarded-For", firstHeaderIP},
	{"Forwarded", forwardedHeaderIP},
	{"X-Forwarded", firstHeaderIP},
	{"Proxy-Client-IP", firstHeaderIP},
	{"WL-Proxy-Client-IP", firstHeaderIP},
	{"X-Cluster-Client-IP", firstHeaderIP},
}

func firstHeaderIP(value string) net.IP {
	for _, part := range strings.Split(value, ",") {
		if ip := parseIPToken(part); ip != nil {
			return ip
		}
	}
	return nil
}

// forwardedHeaderIP parses RFC 7239 Forwarded values such as
// `for=192.0.2.60;proto=https` or `for="[2001:db8::1]:4711"`.
func forwardedHeaderIP(value string) net.IP {
	for _, element := range strings.Split(value, ",") {
		for _, parameter := range strings.Split(element, ";") {
			parameter = strings.TrimSpace(parameter)
			if len(parameter) < 4 || !strings.EqualFold(parameter[:4], "for=") {
				continue
			}
			if ip := parseIPToken(parameter[4:]); ip != nil {
				return ip
			}
		}
	}
	return nil
}

func parseIPToken(raw string) net.IP {
	token := strings.TrimSpace(raw)
	token = strings.Trim(token, `"`)
	if token == "" || strings.EqualFold(token, "unknown") || strings.HasPrefix(token, "_") {
		return nil
	}
	if ip := net.ParseIP(token); ip != nil {
		return ip
	}
	if strings.HasPrefix(token, "[") {
		if host, _, err := net.SplitHostPort(token); err == nil {
			token = host
		} else {
			token = strings.Trim(token, "[]")
		}
	} else if host, _, err := net.SplitHostPort(token); err == nil {
		token = host
	}
	return net.ParseIP(strings.Trim(token, "[]"))
}
