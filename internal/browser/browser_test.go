package browser

import "testing"

func TestFilterCookieString(t *testing.T) {
	cookies := []cdpCookie{
		{Name: "SESSDATA", Value: "abc", Domain: ".bilibili.com"},
		{Name: "buvid3", Value: "def", Domain: ".bilibili.com"},
		{Name: "other", Value: "nope", Domain: ".example.com"},
		{Name: "evil", Value: "nope", Domain: ".evilbilibili.com"},
	}
	got := filterCookieString(cookies, []string{"bilibili.com"})
	want := "SESSDATA=abc; buvid3=def"
	if got != want {
		t.Fatalf("unexpected cookies %q, want %q", got, want)
	}
}

func TestCookieDomainMatching(t *testing.T) {
	cases := []struct {
		cookie string
		domain string
		ok     bool
	}{
		{".bilibili.com", "bilibili.com", true},
		{"bilibili.com", "bilibili.com", true},
		{"passport.bilibili.com", "bilibili.com", true},
		{".evilbilibili.com", "bilibili.com", false},
		{".kuaishou.com", "bilibili.com", false},
	}
	for _, test := range cases {
		cookies := []cdpCookie{{Name: "x", Value: "1", Domain: test.cookie}}
		got := filterCookieString(cookies, []string{test.domain}) != ""
		if got != test.ok {
			t.Fatalf("cookie domain %q for %q: got %v want %v", test.cookie, test.domain, got, test.ok)
		}
	}
}

func TestRequiredCookies(t *testing.T) {
	cookies := []cdpCookie{{Name: "buvid3", Value: "x"}, {Name: "SESSDATA", Value: "y"}}
	if !hasRequiredCookie(cookies, []string{"SESSDATA"}) {
		t.Fatal("expected required cookie")
	}
	if hasRequiredCookie(cookies, []string{"passToken"}) {
		t.Fatal("unexpected required cookie")
	}
	if !hasRequiredCookie(cookies, nil) {
		t.Fatal("empty requirements should pass")
	}
}
