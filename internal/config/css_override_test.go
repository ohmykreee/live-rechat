package config

import (
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestSanitizeCSSOverrideKeepsValidStylesheet(t *testing.T) {
	tests := []string{
		".lr-chat-text { font-size: 20px; }\n.lr-user-name { color: #ff0000; }",
		".lr-message-card > .lr-message-main { opacity: 0.9; }",
		`@media (max-width: 600px) { .lr-chat-text { font-size: 16px; } }`,
		`.lr-chat-text::before { content: "→"; }`,
		`.lr-present-avatar { background-image: url("data:image/png;base64,AAAA"); }`,
		"/* note */ .lr-overlay { background: transparent; }",
	}
	for _, input := range tests {
		if got := SanitizeCSSOverride(input); got != input {
			t.Errorf("SanitizeCSSOverride(%q) = %q, want unchanged", input, got)
		}
	}
}

func TestSanitizeCSSOverrideRejectsMarkup(t *testing.T) {
	tests := []string{
		`</style><script>alert(1)</script><style>.lr-chat-text{color:red}`,
		`<style>.lr-chat-text{color:red}</style>`,
		`<div>hello</div>`,
		`</style><style>.lr-chat-text{color:red}</style>`,
		`<!-- <script>alert(1)</script> -->`,
	}
	for _, input := range tests {
		if got := SanitizeCSSOverride(input); got != "" {
			t.Errorf("SanitizeCSSOverride(%q) = %q, want empty", input, got)
		}
	}
}

func TestSanitizeCSSOverrideDropsInjectedMarkupAndKeepsCSS(t *testing.T) {
	got := SanitizeCSSOverride(`.lr-chat-text { color: red }</style><img src=x onerror=alert(1)>`)
	if strings.Contains(strings.ToLower(got), "<img") || strings.Contains(got, "onerror") {
		t.Fatalf("injected markup survived: %q", got)
	}
	if got == "" {
		t.Fatal("ordinary CSS before the injected markup should survive")
	}
}

func TestSanitizeCSSOverrideStripsLegacyAndExternalCSS(t *testing.T) {
	input := "@import url(\"https://example.com/a.css\");\n" +
		".lr-chat-text { color: red; width: expression(alert(1)); }\n" +
		".lr-user-name { background: url(javascript:alert(1)); }\n" +
		".lr-event-icon { -moz-binding: url(x); behavior: url(y); }"
	got := SanitizeCSSOverride(input)
	for _, banned := range []string{"@import", "expression", "javascript:", "-moz-binding", "behavior:"} {
		if strings.Contains(strings.ToLower(got), banned) {
			t.Errorf("sanitized CSS still contains %q: %q", banned, got)
		}
	}
	if !strings.Contains(got, ".lr-chat-text") {
		t.Errorf("sanitized CSS lost ordinary rules: %q", got)
	}
}

func TestSanitizeCSSOverrideEmptyAndLongInput(t *testing.T) {
	if got := SanitizeCSSOverride("  \n\t "); got != "" {
		t.Errorf("whitespace-only override should be empty, got %q", got)
	}
	long := ".lr-chat-text { color: red; }\n" + strings.Repeat("/* filler */\n", 20000)
	got := SanitizeCSSOverride(long)
	if len(got) > CSSOverrideMaxBytes {
		t.Fatalf("sanitized override is %d bytes, want at most %d", len(got), CSSOverrideMaxBytes)
	}
	if !strings.HasPrefix(got, ".lr-chat-text { color: red; }") {
		t.Fatalf("truncation lost the stylesheet start: %q", got[:64])
	}
}

func TestCSSOverrideValidation(t *testing.T) {
	cfg := Default()
	normalize(&cfg)
	cfg.Consumers.Web.CSSOverride = ".lr-chat-text {\r\n  color: red;\r\n}"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("CRLF override rejected: %v", err)
	}
	cfg.Consumers.Web.CSSOverride = "</style><script>alert(1)</script>"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "CSS override") {
		t.Fatalf("unsafe override should be rejected, got %v", err)
	}
	cfg.Consumers.Web.CSSOverride = strings.Repeat("a", CSSOverrideMaxBytes+1)
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "64 KB") {
		t.Fatalf("oversized override should be rejected, got %v", err)
	}
}

func TestCSSOverrideNormalizeCleansHandEditedFile(t *testing.T) {
	cfg := Default()
	cfg.Consumers.Web.CSSOverride = "@import url(x);\n.lr-chat-text { color: red; }"
	normalize(&cfg)
	if strings.Contains(cfg.Consumers.Web.CSSOverride, "@import") {
		t.Fatalf("normalize left unsafe CSS: %q", cfg.Consumers.Web.CSSOverride)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("normalized override should validate: %v", err)
	}
}

func TestCSSOverrideTOMLRoundTrip(t *testing.T) {
	cfg := Default()
	cfg.Consumers.Web.CSSOverride = ".lr-chat-text {\n  color: #ff0000;\n}\n.lr-user-name { color: #00ff00; }"
	data, err := toml.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded Config
	if _, err := toml.Decode(string(data), &loaded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if loaded.Consumers.Web.CSSOverride != cfg.Consumers.Web.CSSOverride {
		t.Fatalf("css override did not round-trip through TOML: %q", loaded.Consumers.Web.CSSOverride)
	}
}
