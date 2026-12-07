//go:build windows

package i18n

import "golang.org/x/sys/windows"

var procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// systemLanguage reads the Windows display language. The process environment
// is not consulted: LANG is rarely set for programs launched from Explorer.
func systemLanguage() string {
	result, _, _ := procGetUserDefaultUILanguage.Call()
	if result == 0 {
		return LangEnglish
	}
	return languageFromWindowsLangID(uint16(result))
}
