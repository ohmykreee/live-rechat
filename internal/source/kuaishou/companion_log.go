package kuaishou

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const companionNativeLogLayout = "2006-01-02 15-04-05"
const companionNativeLogSuffix = ".txt"
const companionFrontendLogPrefix = "electron-frontend-"
const companionFrontendLogSuffix = ".log"
const companionLogChunk = 256 << 10
const companionLogMaxPending = 8 << 20

// companionLogDirectory is where the Windows live companion writes its
// frontend event log. The path is internal to the companion, so there is no
// configuration for it.
func companionAppData() (string, error) {
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	if appData == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			appData = dir
		}
	}
	if appData == "" {
		return "", errors.New("cannot locate the live companion data directory, make sure the current user has run the companion")
	}
	return appData, nil
}

func companionLogDirectory() (string, error) {
	appData, err := companionAppData()
	if err != nil {
		return "", err
	}
	return filepath.Join(appData, "KwaiLive", "logs"), nil
}

func latestCompanionLog(directory string) (string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("no live companion log found, open and sign in to the companion first")
		}
		return "", fmt.Errorf("cannot read the live companion log directory: %w", err)
	}
	bestNative := ""
	var bestNativeTime time.Time
	bestFrontend := ""
	var bestFrontendTime time.Time
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		native := companionNativeLogName(name)
		frontend := strings.HasPrefix(name, companionFrontendLogPrefix) &&
			strings.HasSuffix(name, companionFrontendLogSuffix)
		if !native && !frontend {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if native {
			if newerLogFile(name, info.ModTime(), bestNative, bestNativeTime) {
				bestNative = name
				bestNativeTime = info.ModTime()
			}
			continue
		}
		if newerLogFile(name, info.ModTime(), bestFrontend, bestFrontendTime) {
			bestFrontend = name
			bestFrontendTime = info.ModTime()
		}
	}
	if bestNative != "" {
		return filepath.Join(directory, bestNative), nil
	}
	if bestFrontend != "" {
		return filepath.Join(directory, bestFrontend), nil
	}
	return "", errors.New("no live companion log found, open and sign in to the companion first")
}

func companionNativeLogName(name string) bool {
	if !strings.HasSuffix(name, companionNativeLogSuffix) {
		return false
	}
	_, err := time.Parse(companionNativeLogLayout, strings.TrimSuffix(name, companionNativeLogSuffix))
	return err == nil
}

func newerLogFile(name string, modified time.Time, current string, currentTime time.Time) bool {
	return current == "" || modified.After(currentTime) ||
		(modified.Equal(currentTime) && name > current)
}

// companionLogTail follows the newest native companion log, falling back to
// the older frontend log when necessary. The native log contains the feed
// pushes the companion renders; the frontend log only contains module state.
// It skips history at startup and survives rotation or truncation.
type companionLogTail struct {
	directory    string
	path         string
	file         *os.File
	offset       int64
	pending      []byte
	skipFragment bool
}

func newCompanionLogTail(directory string) (*companionLogTail, error) {
	path, err := latestCompanionLog(directory)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the live companion log: %w", err)
	}
	tail := &companionLogTail{directory: directory, path: path, file: file}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("cannot read the live companion log: %w", err)
	}
	tail.offset = info.Size()
	if tail.offset > 0 {
		if _, err := file.Seek(tail.offset-1, io.SeekStart); err == nil {
			var last [1]byte
			if n, readErr := file.Read(last[:]); readErr == nil && n == 1 && last[0] != '\n' {
				tail.skipFragment = true
			}
		}
	}
	if _, err := file.Seek(tail.offset, io.SeekStart); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("cannot read the live companion log: %w", err)
	}
	return tail, nil
}

func (t *companionLogTail) Close() {
	if t == nil || t.file == nil {
		return
	}
	_ = t.file.Close()
	t.file = nil
}

func (t *companionLogTail) Read() ([]string, error) {
	if t == nil || t.file == nil {
		return nil, errors.New("the live companion log is closed")
	}
	newest, err := latestCompanionLog(t.directory)
	if err != nil {
		return nil, err
	}
	if newest != t.path {
		if err := t.reopen(newest, 0); err != nil {
			return nil, err
		}
	}
	info, err := t.file.Stat()
	if err != nil {
		return nil, fmt.Errorf("cannot read the live companion log: %w", err)
	}
	if info.Size() < t.offset {
		if err := t.reopen(t.path, 0); err != nil {
			return nil, err
		}
	}

	var lines []string
	buffer := make([]byte, companionLogChunk)
	for {
		n, readErr := t.file.Read(buffer)
		if n > 0 {
			t.offset += int64(n)
			t.pending = append(t.pending, buffer[:n]...)
			for {
				index := bytes.IndexByte(t.pending, '\n')
				if index < 0 {
					break
				}
				line := t.pending[:index]
				t.pending = t.pending[index+1:]
				if t.skipFragment {
					t.skipFragment = false
					continue
				}
				lines = append(lines, string(line))
			}
			if len(t.pending) > companionLogMaxPending {
				t.pending = nil
				t.skipFragment = true
			}
		}
		if readErr == io.EOF || n == 0 {
			break
		}
		if readErr != nil {
			return lines, fmt.Errorf("failed to read the live companion log: %w", readErr)
		}
	}
	return lines, nil
}

func (t *companionLogTail) reopen(path string, offset int64) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot read the live companion log: %w", err)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		_ = file.Close()
		return fmt.Errorf("cannot read the live companion log: %w", err)
	}
	if t.file != nil {
		_ = t.file.Close()
	}
	t.path = path
	t.file = file
	t.offset = offset
	t.pending = nil
	t.skipFragment = false
	return nil
}
