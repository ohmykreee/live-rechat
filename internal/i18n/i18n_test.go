package i18n

import (
	"strings"
	"testing"
)

func TestParseLanguage(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"zh-Hans", LangSimplifiedChinese, true},
		{"zh_CN.UTF-8", LangSimplifiedChinese, true},
		{"zh", LangSimplifiedChinese, true},
		{"zh-SG", LangSimplifiedChinese, true},
		{"zh-Hant", LangTraditionalChinese, true},
		{"zh_TW.UTF-8", LangTraditionalChinese, true},
		{"zh-HK", LangTraditionalChinese, true},
		{"zh-MO", LangTraditionalChinese, true},
		{"ja", LangJapanese, true},
		{"ja_JP.UTF-8", LangJapanese, true},
		{"jp", LangJapanese, true},
		{"en", LangEnglish, true},
		{"en-US", LangEnglish, true},
		{"", "", false},
		{"fr", "", false},
		{"C", "", false},
		{"POSIX", "", false},
	}
	for _, test := range tests {
		got, ok := Parse(test.input)
		if ok != test.ok || got != test.want {
			t.Errorf("Parse(%q) = %q, %v; want %q, %v", test.input, got, ok, test.want, test.ok)
		}
	}
}

func TestLanguageFromWindowsLangID(t *testing.T) {
	tests := map[uint16]string{
		0x0804: LangSimplifiedChinese,  // zh-CN
		0x1004: LangSimplifiedChinese,  // zh-SG
		0x0404: LangTraditionalChinese, // zh-TW
		0x0C04: LangTraditionalChinese, // zh-HK
		0x1404: LangTraditionalChinese, // zh-MO
		0x0411: LangJapanese,
		0x0409: LangEnglish,
		0x040C: LangEnglish, // French falls back to English
	}
	for langID, want := range tests {
		if got := languageFromWindowsLangID(langID); got != want {
			t.Errorf("languageFromWindowsLangID(%#04x) = %q; want %q", langID, got, want)
		}
	}
}

func TestEveryLanguageHasEveryMessage(t *testing.T) {
	base := messages[LangSimplifiedChinese]
	for _, language := range Languages {
		dictionary := messages[language]
		if len(dictionary) != len(base) {
			t.Errorf("%s has %d messages; want %d", language, len(dictionary), len(base))
		}
		for key := range base {
			if strings.TrimSpace(dictionary[key]) == "" {
				t.Errorf("%s is missing %q", language, key)
			}
		}
		for key := range dictionary {
			if _, ok := base[key]; !ok {
				t.Errorf("%s has an unknown key %q", language, key)
			}
		}
	}
}

func TestUnknownLanguageFallsBackToEnglish(t *testing.T) {
	if got, want := Text("fr", "banner.console"), messages[LangEnglish]["banner.console"]; got != want {
		t.Fatalf("Text fallback = %q; want English %q", got, want)
	}
}

func TestMappingTemplate(t *testing.T) {
	tests := []struct {
		language string
		kind     string
		values   [4]string
		want     string
	}{
		{LangEnglish, "gift", [4]string{"Rose", "", "", ""}, "{user} sent Rose ×{count}"},
		{LangEnglish, "gift", [4]string{"", "", "", ""}, "{user} sent a gift ×{count}"},
		{LangSimplifiedChinese, "membership", [4]string{"", "", "", "舰长"}, "{user} 开通了 舰长"},
		{LangJapanese, "enter", [4]string{"", "", "", "艦長"}, "{user} が 艦長 として配信に入室しました"},
		{LangEnglish, "unknown", [4]string{"", "", "", ""}, "{user}: {content}"},
	}
	for _, test := range tests {
		got := MappingTemplate(test.language, test.kind, test.values[0], test.values[1], test.values[2], test.values[3])
		if got != test.want {
			t.Errorf("MappingTemplate(%s, %s) = %q; want %q", test.language, test.kind, got, test.want)
		}
	}
}
