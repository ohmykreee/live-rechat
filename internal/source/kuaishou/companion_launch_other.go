//go:build !windows

package kuaishou

import "errors"

func companionRunning() bool { return false }

func launchCompanion(string, ...string) error {
	return errors.New("快手直播伴侣仅支持 Windows")
}
