//go:build !windows

package i18n

import (
	"os"
	"strings"
)

// systemLanguage reads the POSIX locale variables in precedence order. The
// first non-empty variable decides: a recognized locale maps to its language,
// anything else (including C and POSIX) falls back to English.
func systemLanguage() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.TrimSpace(os.Getenv(name))
		if value == "" {
			continue
		}
		if language, ok := Parse(value); ok {
			return language
		}
		return LangEnglish
	}
	return LangEnglish
}
