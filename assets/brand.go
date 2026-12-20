// Package assets exposes the tracked ReChat brand images that are embedded in
// the application at build time.
package assets

import _ "embed"

// VTSPluginIcon is the 128x128 PNG shown in VTube Studio's plugin access
// request. VTube Studio requires this exact size for pluginIcon.
//
//go:embed vts-plugin-icon.png
var VTSPluginIcon []byte
