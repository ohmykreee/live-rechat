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

const companionLogPrefix = "electron-frontend-"
const companionLogSuffix = ".log"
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
		return "", errors.New("无法定位直播伴侣数据目录，请确认当前用户已经运行过直播伴侣")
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
			return "", errors.New("未找到直播伴侣日志，请先打开并登录直播伴侣")
		}
		return "", fmt.Errorf("无法读取直播伴侣日志目录：%w", err)
	}
	bestName := ""
	var bestTime time.Time
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, companionLogPrefix) || !strings.HasSuffix(name, companionLogSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if bestName == "" || info.ModTime().After(bestTime) || (info.ModTime().Equal(bestTime) && name > bestName) {
			bestName = name
			bestTime = info.ModTime()
		}
	}
	if bestName == "" {
		return "", errors.New("未找到直播伴侣日志，请先打开并登录直播伴侣")
	}
	return filepath.Join(directory, bestName), nil
}

// companionLogTail follows the newest frontend log. It skips history at
// startup and survives daily rotation or truncation.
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
		return nil, fmt.Errorf("无法读取直播伴侣日志：%w", err)
	}
	tail := &companionLogTail{directory: directory, path: path, file: file}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("无法读取直播伴侣日志：%w", err)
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
		return nil, fmt.Errorf("无法读取直播伴侣日志：%w", err)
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
		return nil, errors.New("直播伴侣日志已关闭")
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
		return nil, fmt.Errorf("无法读取直播伴侣日志：%w", err)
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
			return lines, fmt.Errorf("读取直播伴侣日志失败：%w", readErr)
		}
	}
	return lines, nil
}

func (t *companionLogTail) reopen(path string, offset int64) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("无法读取直播伴侣日志：%w", err)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		_ = file.Close()
		return fmt.Errorf("无法读取直播伴侣日志：%w", err)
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
