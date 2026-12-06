package kuaishou

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const companionExecutableName = "kwailive.exe"

// FindCompanionExecutable resolves a configured path, or searches the usual
// KwaiLive install roots for the newest version.
func FindCompanionExecutable(configured string) (string, error) {
	if value := strings.Trim(strings.TrimSpace(configured), `"`); value != "" {
		return resolveCompanionExecutable(value)
	}
	if path, err := exec.LookPath(companionExecutableName); err == nil {
		return path, nil
	}
	for _, root := range companionInstallRoots() {
		if path, ok := findCompanionInRoot(root); ok {
			return path, nil
		}
	}
	return "", errors.New("live companion not found, install it first or set the kwailive.exe path in the kuaishou settings")
}

func resolveCompanionExecutable(value string) (string, error) {
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", errors.New("invalid companion path, check it and try again")
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", errors.New("the configured companion does not exist, check the executable path in the kuaishou settings")
	}
	if info.IsDir() {
		if path, ok := findCompanionInRoot(absolute); ok {
			return path, nil
		}
		return "", errors.New("kwailive.exe not found in the given directory, enter the executable path")
	}
	return absolute, nil
}

func companionInstallRoots() []string {
	roots := []string{}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		if base := strings.TrimSpace(os.Getenv(env)); base != "" {
			roots = append(roots, filepath.Join(base, "KwaiLive"))
			roots = append(roots, filepath.Join(base, "Programs", "KwaiLive"))
		}
	}
	return roots
}

func findCompanionInRoot(root string) (string, bool) {
	if info, err := os.Stat(filepath.Join(root, companionExecutableName)); err == nil && !info.IsDir() {
		return filepath.Join(root, companionExecutableName), true
	}
	bin := filepath.Join(root, "bin")
	entries, err := os.ReadDir(bin)
	if err != nil {
		return "", false
	}
	type candidate struct {
		path    string
		version string
	}
	candidates := []candidate{}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasSuffix(entry.Name(), "_deleted") {
			continue
		}
		path := filepath.Join(bin, entry.Name(), companionExecutableName)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			candidates = append(candidates, candidate{path: path, version: entry.Name()})
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	sort.Slice(candidates, func(i, j int) bool {
		return compareCompanionVersion(candidates[i].version, candidates[j].version) > 0
	})
	return candidates[0].path, true
}

func compareCompanionVersion(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var av, bv int
		if i < len(as) {
			av, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			bv, _ = strconv.Atoi(bs[i])
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

// CompanionRunning reports whether the live companion process is already open.
func CompanionRunning() bool {
	return runtime.GOOS == "windows" && companionRunning()
}

func companionInspectorAvailable() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://127.0.0.1:9229/json/version")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// OpenCompanion brings up the live companion without duplicating an existing
// process. It returns the executable and whether a new process was launched.
// The companion is started through a detached shell helper, so its lifetime is
// independent of this process.
func OpenCompanion(configured string, inject bool) (string, bool, error) {
	if runtime.GOOS != "windows" {
		return "", false, errors.New("the kuaishou live companion is only supported on Windows")
	}
	if CompanionRunning() {
		if inject && !companionInspectorAvailable() {
			return "", false, errors.New("the live companion is running without the injection endpoint, quit it completely and open it again")
		}
		return "", false, nil
	}
	executable, err := FindCompanionExecutable(configured)
	if err != nil {
		return "", false, err
	}
	arguments := []string{}
	if inject {
		arguments = append(arguments, "--inspect=9229")
	}
	if err := launchCompanion(executable, arguments...); err != nil {
		return executable, false, err
	}
	return executable, true, nil
}
