//go:build windows && !amd64 && !arm64

package firewall

import "context"

func available() bool { return false }

func fix(context.Context, int) (Result, error) {
	return Result{}, ErrUnsupported
}

func runHelper([]string) int { return 1 }
