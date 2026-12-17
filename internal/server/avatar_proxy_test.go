package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type avatarTransport func(*http.Request) (*http.Response, error)

func (f avatarTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func avatarTestServer(transport avatarTransport) *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Server{
		logger: logger,
		avatars: &avatarProxy{client: &http.Client{
			Transport: transport,
		}, cache: newAvatarCache(avatarCacheMaxEntries, avatarCacheMaxBytes), limit: 8},
	}
}

func avatarRequest(raw string) *http.Request {
	return httptest.NewRequest(http.MethodGet, "/overlay/avatar?url="+url.QueryEscape(raw), nil)
}

func avatarImageResponse(body []byte) *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": []string{"image/jpeg"}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestAvatarProxyServesImage(t *testing.T) {
	var seen *http.Request
	s := avatarTestServer(func(req *http.Request) (*http.Response, error) {
		seen = req
		body := []byte("jpeg-data")
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"image/jpeg"}},
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
		}, nil
	})
	recorder := httptest.NewRecorder()
	s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/a.jpg"))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Body.String(); got != "jpeg-data" {
		t.Fatalf("body = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("content type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); !strings.Contains(got, "max-age=86400") {
		t.Fatalf("cache control = %q", got)
	}
	if seen == nil {
		t.Fatal("upstream request was not made")
	}
	if got := seen.Header.Get("Referer"); got != "" {
		t.Fatalf("referer = %q, want empty", got)
	}
}

func TestAvatarProxyCachesRepeatedURL(t *testing.T) {
	calls := 0
	s := avatarTestServer(func(*http.Request) (*http.Response, error) {
		calls++
		body := []byte("jpeg-data")
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"image/jpeg"}},
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
		}, nil
	})
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/a.jpg"))
		if recorder.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, recorder.Code)
		}
	}
	if calls != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls)
	}
}

func TestAvatarProxyRejectsInvalidURL(t *testing.T) {
	called := false
	s := avatarTestServer(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, nil
	})
	recorder := httptest.NewRecorder()
	s.handleAvatar(recorder, avatarRequest("http://i0.hdslb.com/a.jpg"))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if called {
		t.Fatal("invalid url must not be fetched")
	}
}

func TestAvatarProxyRejectsNonImageAndOversize(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		size        int
		contentLen  int64
	}{
		{name: "not an image", contentType: "text/html", size: 4},
		{name: "too large", contentType: "image/jpeg", size: 0, contentLen: avatarMaxBytes + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := avatarTestServer(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{tc.contentType}},
					Body:          io.NopCloser(bytes.NewReader(make([]byte, tc.size))),
					ContentLength: tc.contentLen,
				}, nil
			})
			recorder := httptest.NewRecorder()
			s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/a.jpg"))
			if recorder.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502", recorder.Code)
			}
		})
	}
}

func TestAvatarProxyLimitsConcurrentFetches(t *testing.T) {
	firstStarted := make(chan struct{})
	secondStarted := make(chan struct{})
	allowFirst := make(chan struct{})
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(allowFirst) }) }
	defer releaseFirst()
	var active atomic.Int32
	s := avatarTestServer(func(req *http.Request) (*http.Response, error) {
		active.Add(1)
		defer active.Add(-1)
		if strings.Contains(req.URL.Path, "first") {
			close(firstStarted)
			<-allowFirst
		} else {
			close(secondStarted)
		}
		return avatarImageResponse([]byte("jpeg-data")), nil
	})
	s.avatars.limit = 1

	firstDone := make(chan int, 1)
	go func() {
		recorder := httptest.NewRecorder()
		s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/first.jpg"))
		firstDone <- recorder.Code
	}()
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first avatar fetch did not start")
	}

	secondDone := make(chan int, 1)
	go func() {
		recorder := httptest.NewRecorder()
		s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/second.jpg"))
		secondDone <- recorder.Code
	}()
	select {
	case <-secondStarted:
		t.Fatal("second avatar fetch started while the only slot was busy")
	case code := <-secondDone:
		t.Fatalf("second avatar request finished with status %d while it should wait", code)
	case <-time.After(100 * time.Millisecond):
	}
	if got := active.Load(); got != 1 {
		t.Fatalf("active avatar fetches = %d, want 1", got)
	}

	releaseFirst()
	select {
	case code := <-firstDone:
		if code != http.StatusOK {
			t.Fatalf("first avatar status = %d, want 200", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first avatar request did not finish")
	}
	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second avatar fetch did not start after the first released its slot")
	}
	select {
	case code := <-secondDone:
		if code != http.StatusOK {
			t.Fatalf("second avatar status = %d, want 200", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second avatar request did not finish")
	}
}

func TestAvatarProxyWaitHonorsRequestContext(t *testing.T) {
	firstStarted := make(chan struct{})
	unblock := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(unblock) }) }
	defer release()
	var calls atomic.Int32
	s := avatarTestServer(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		close(firstStarted)
		<-unblock
		return avatarImageResponse([]byte("jpeg-data")), nil
	})
	s.avatars.limit = 1
	firstDone := make(chan struct{})
	go func() {
		recorder := httptest.NewRecorder()
		s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/first.jpg"))
		close(firstDone)
	}()
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first avatar fetch did not start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	waiterDone := make(chan struct{})
	go func() {
		recorder := httptest.NewRecorder()
		s.handleAvatar(recorder, avatarRequest("https://i0.hdslb.com/bfs/face/waiting.jpg").WithContext(ctx))
		close(waiterDone)
	}()
	cancel()
	select {
	case <-waiterDone:
	case <-time.After(2 * time.Second):
		t.Fatal("canceled avatar request stayed queued")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("canceled avatar request reached upstream: calls = %d", got)
	}
	release()
	select {
	case <-firstDone:
	case <-time.After(2 * time.Second):
		t.Fatal("first avatar request did not finish")
	}
}

func TestValidateAvatarURL(t *testing.T) {
	valid := []string{
		"https://i0.hdslb.com/bfs/face/a.jpg",
		"https://example.com:443/avatar.png",
		"https://example.com/a.jpg?size=large",
	}
	for _, raw := range valid {
		if _, err := validateAvatarURL(raw); err != nil {
			t.Fatalf("validateAvatarURL(%q) = %v", raw, err)
		}
	}

	invalid := []string{
		"",
		"http://i0.hdslb.com/a.jpg",
		"https://127.0.0.1/a.jpg",
		"https://localhost/a.jpg",
		"https://example.com:8443/a.jpg",
		"https://user:pass@example.com/a.jpg",
		"https://example.com/a.jpg#fragment",
		"javascript:alert(1)",
	}
	for _, raw := range invalid {
		if _, err := validateAvatarURL(raw); err == nil {
			t.Fatalf("validateAvatarURL(%q) should fail", raw)
		}
	}
}

func TestBlockedIP(t *testing.T) {
	blocked := []string{
		"0.0.0.0", "127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.1.1", "100.64.0.1", "224.0.0.1", "::1", "fc00::1", "ff02::1",
	}
	for _, raw := range blocked {
		if !blockedIP(net.ParseIP(raw)) {
			t.Fatalf("blockedIP(%s) = false", raw)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, raw := range allowed {
		if blockedIP(net.ParseIP(raw)) {
			t.Fatalf("blockedIP(%s) = true", raw)
		}
	}
}
