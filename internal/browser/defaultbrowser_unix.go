//go:build !windows

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func defaultBrowserExecutable() string {
	if runtime.GOOS == "darwin" {
		return darwinDefaultBrowser()
	}
	return linuxDefaultBrowser()
}

func darwinDefaultBrowser() string {
	for _, domain := range []string{
		"com.apple.LaunchServices/com.apple.launchservices.secure",
		"com.apple.LaunchServices",
	} {
		out, err := exec.Command("defaults", "read", domain, "LSHandlers").Output()
		if err != nil {
			continue
		}
		if bundle := macHTTPHandler(string(out)); bundle != "" {
			if path := macBrowserPath(bundle); path != "" {
				return path
			}
		}
	}
	return ""
}

func macHTTPHandler(output string) string {
	isHTTP := false
	bundle := ""
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "{") {
			isHTTP = false
			bundle = ""
			continue
		}
		if strings.HasPrefix(trimmed, "}") {
			if isHTTP && bundle != "" {
				return bundle
			}
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 3 {
			continue
		}
		switch fields[0] {
		case "LSHandlerURLScheme":
			if fields[2] == "http;" || fields[2] == "https;" {
				isHTTP = true
			}
		case "LSHandlerRoleAll":
			bundle = strings.Trim(strings.TrimSuffix(fields[2], ";"), `"`)
		}
	}
	return ""
}

func macBrowserPath(bundle string) string {
	relative := map[string]string{
		"com.google.chrome":     "Google Chrome.app/Contents/MacOS/Google Chrome",
		"com.microsoft.edgemac": "Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"org.chromium.Chromium": "Chromium.app/Contents/MacOS/Chromium",
	}[bundle]
	if relative == "" {
		return ""
	}
	roots := []string{"/Applications"}
	if home := os.Getenv("HOME"); home != "" {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	for _, root := range roots {
		path := filepath.Join(root, relative)
		if isExecutable(path) {
			return path
		}
	}
	return ""
}

func linuxDefaultBrowser() string {
	if desktop := xdgDefaultDesktop(); desktop != "" {
		if path := desktopBrowser(desktop); path != "" {
			return path
		}
	}
	if desktop := gnomeDefaultDesktop(); desktop != "" {
		if path := desktopBrowser(desktop); path != "" {
			return path
		}
	}
	if browser := kdeDefaultBrowser(); browser != "" {
		if path := resolveBrowserCommand(browser); path != "" {
			return path
		}
	}
	return ""
}

func xdgDefaultDesktop() string {
	for _, args := range [][]string{
		{"xdg-settings", "get", "default-web-browser"},
		{"xdg-mime", "query", "default", "x-scheme-handler/http"},
	} {
		out, err := exec.Command(args[0], args[1:]...).Output()
		if err != nil {
			continue
		}
		if desktop := strings.TrimSpace(string(out)); desktop != "" {
			return desktop
		}
	}
	return ""
}

func gnomeDefaultDesktop() string {
	out, err := exec.Command("gio", "mime", "x-scheme-handler/http").Output()
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func kdeDefaultBrowser() string {
	for _, tool := range []string{"kreadconfig6", "kreadconfig5"} {
		out, err := exec.Command(tool, "--file", "kdeglobals", "--group", "General", "--key", "Browser").Output()
		if err != nil {
			continue
		}
		if value := strings.TrimSpace(string(out)); value != "" {
			return value
		}
	}
	return ""
}

func desktopBrowser(name string) string {
	if name == "" {
		return ""
	}
	path := findDesktopFile(name)
	if path == "" {
		return ""
	}
	return desktopExecutable(path)
}

func resolveBrowserCommand(value string) string {
	value = strings.TrimSpace(value)
	if fields := strings.Fields(value); len(fields) > 1 {
		value = fields[0]
	}
	if filepath.IsAbs(value) && isExecutable(value) {
		return value
	}
	if path, err := exec.LookPath(value); err == nil {
		return path
	}
	if path := desktopBrowser(value); path != "" {
		return path
	}
	if path := desktopBrowser(value + ".desktop"); path != "" {
		return path
	}
	return ""
}

func findDesktopFile(name string) string {
	dirs := []string{}
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		dirs = append(dirs, filepath.Join(dataHome, "applications"))
	} else if home := os.Getenv("HOME"); home != "" {
		dirs = append(dirs, filepath.Join(home, ".local/share/applications"))
	}
	if dataDirs := os.Getenv("XDG_DATA_DIRS"); dataDirs != "" {
		for _, dir := range strings.Split(dataDirs, ":") {
			if dir != "" {
				dirs = append(dirs, filepath.Join(dir, "applications"))
			}
		}
	}
	dirs = append(dirs, "/usr/local/share/applications", "/usr/share/applications")
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func desktopExecutable(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Exec=") {
			continue
		}
		command := strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
		if quoted, ok := quotedCommand(command); ok {
			command = quoted
		} else if fields := strings.Fields(command); len(fields) > 0 {
			command = fields[0]
		}
		if command == "" {
			return ""
		}
		if filepath.IsAbs(command) {
			if isExecutable(command) {
				return command
			}
			return ""
		}
		if resolved, err := exec.LookPath(command); err == nil {
			return resolved
		}
		return ""
	}
	return ""
}

func quotedCommand(command string) (string, bool) {
	if !strings.HasPrefix(command, `"`) {
		return "", false
	}
	end := strings.IndexByte(command[1:], '"')
	if end < 0 {
		return "", false
	}
	return command[1 : end+1], true
}
