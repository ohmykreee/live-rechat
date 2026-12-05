//go:build !windows

package kuaishou

import "errors"

func companionRunning() bool { return false }

func launchCompanion(string, ...string) error {
	return errors.New("the kuaishou live companion is only supported on Windows")
}
