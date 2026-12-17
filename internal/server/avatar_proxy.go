package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	avatarProxyPath    = "/overlay/avatar"
	avatarMaxBytes     = 2 << 20
	avatarFetchTimeout = 10 * time.Second
	avatarUserAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36"
)

// avatarProxy fetches external images for the overlay. Strict hosts such as
// OBS's browser source apply their own img-src allowlist and reject common
// avatar CDNs, so the overlay requests the image through this origin instead.
type avatarProxy struct {
	client *http.Client
	cache  *avatarCache
	limit  int
	slots  avatarLimiter
}

// avatarLimiter is a counting semaphore whose waiters give up with the request
// context.
type avatarLimiter struct {
	mu      sync.Mutex
	active  int
	changed chan struct{}
}

func (l *avatarLimiter) acquire(ctx context.Context, limit int) error {
	for {
		l.mu.Lock()
		if l.active < limit {
			l.active++
			l.mu.Unlock()
			return nil
		}
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		changed := l.changed
		l.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (l *avatarLimiter) release() {
	l.mu.Lock()
	l.active--
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
	l.mu.Unlock()
}

func newAvatarProxy(limit int) *avatarProxy {
	if limit < 1 {
		limit = 1
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   rejectNonPublicAddress,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          16,
	}
	return &avatarProxy{
		client: &http.Client{
			Transport: transport,
			Timeout:   avatarFetchTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				if _, err := validateAvatarURL(req.URL.String()); err != nil {
					return err
				}
				return nil
			},
		},
		cache: newAvatarCache(avatarCacheMaxEntries, avatarCacheMaxBytes),
		limit: limit,
	}
}

func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request) {
	target, err := validateAvatarURL(r.URL.Query().Get("url"))
	if err != nil {
		http.Error(w, "avatar url is not allowed", http.StatusBadRequest)
		return
	}
	cacheKey := target.String()
	if contentType, body, ok := s.avatars.cache.get(cacheKey); ok {
		writeAvatar(w, contentType, body)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		http.Error(w, "avatar request is invalid", http.StatusBadGateway)
		return
	}
	// Do not forward the overlay referrer. Image CDNs such as Bilibili reject a
	// localhost referrer even when the requested image is public.
	req.Header.Set("User-Agent", avatarUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")

	if err := s.avatars.slots.acquire(r.Context(), s.avatars.limit); err != nil {
		return
	}
	defer s.avatars.slots.release()

	resp, err := s.avatars.client.Do(req)
	if err != nil {
		s.logger.Debug("avatar fetch failed", "host", target.Host, "error", err)
		http.Error(w, "avatar is unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		s.logger.Debug("avatar fetch returned unexpected status", "host", target.Host, "status", resp.StatusCode)
		http.Error(w, "avatar is unavailable", http.StatusBadGateway)
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if !strings.HasPrefix(contentType, "image/") {
		http.Error(w, "avatar is not an image", http.StatusBadGateway)
		return
	}
	if resp.ContentLength > avatarMaxBytes {
		http.Error(w, "avatar is too large", http.StatusBadGateway)
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxBytes+1))
	if err != nil {
		http.Error(w, "avatar is unavailable", http.StatusBadGateway)
		return
	}
	if len(body) == 0 || len(body) > avatarMaxBytes {
		http.Error(w, "avatar is too large", http.StatusBadGateway)
		return
	}

	s.avatars.cache.put(cacheKey, contentType, body)
	writeAvatar(w, contentType, body)
}

func writeAvatar(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func validateAvatarURL(raw string) (*url.URL, error) {
	if raw == "" || len(raw) > 2048 {
		return nil, errors.New("avatar url is empty or too long")
	}
	target, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(target.Scheme, "https") || target.Host == "" || target.User != nil || target.Fragment != "" {
		return nil, errors.New("avatar url must be a plain https url")
	}
	if port := target.Port(); port != "" && port != "443" {
		return nil, errors.New("avatar url must use port 443")
	}
	host := strings.TrimSuffix(strings.ToLower(target.Hostname()), ".")
	if host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return nil, errors.New("avatar url must use a public host name")
	}
	return target, nil
}

func rejectNonPublicAddress(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if blockedIP(net.ParseIP(host)) {
		return errors.New("avatar address is not public")
	}
	return nil
}

func blockedIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}
