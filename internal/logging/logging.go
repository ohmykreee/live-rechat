// Package logging owns the runtime log level so the settings switch takes effect immediately.
package logging

import "log/slog"

var Level = new(slog.LevelVar)

func Configure(debug bool) {
	if debug {
		Level.Set(slog.LevelDebug)
		return
	}
	Level.Set(slog.LevelInfo)
}
