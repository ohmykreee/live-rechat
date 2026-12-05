//go:build windows

package browser

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

func defaultBrowserExecutable() string {
	for _, scheme := range []string{"http", "https"} {
		progID := userChoiceProgID(scheme)
		if progID == "" {
			continue
		}
		command := classesOpenCommand(progID)
		if command == "" {
			continue
		}
		if path := commandExecutable(command); path != "" {
			return path
		}
	}
	return ""
}

func userChoiceProgID(scheme string) string {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\`+scheme+`\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue("ProgId")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func classesOpenCommand(progID string) string {
	key, err := registry.OpenKey(registry.CLASSES_ROOT, progID+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue("")
	if err != nil {
		return ""
	}
	return value
}
