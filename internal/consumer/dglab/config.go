package dglab

import "strings"

// Channel intensity and duration bounds shared by configuration validation and
// rule compilation. DG-LAB channels use the 0-200 range. A rule may raise the
// temporary intensity for at most one minute so a stalled trigger cannot leave
// the channel boosted for long.
const (
	MaxIntensityDefault = 100
	MaxIntensityMax     = 200
	IntensityMax        = 200
	DurationDefaultMS   = 3000
	DurationMinMS       = 100
	DurationMaxMS       = 60000
)

// Config controls a Coyote device through the DG-LAB 4 app. The program hosts
// the V4 socket endpoint itself, so the app pairs over the LAN without a relay
// server or an internet connection.
type Config struct {
	Enabled bool `toml:"enabled" json:"enabled"`
	// MaxIntensity caps the final channel intensity: the base intensity reported
	// by the app plus any temporary boost. A channel already at the limit gets
	// no boost.
	MaxIntensity int `toml:"max_intensity" json:"max_intensity"`
	// CustomWaveforms stores the .pulse text for the three upload slots. Rules
	// reference them as custom1, custom2 and custom3.
	CustomWaveforms []string `toml:"custom_waveforms" json:"custom_waveforms"`
	Rules           []Rule   `toml:"rules" json:"rules"`
}

// Rule mirrors the matching fields of an OSC rule and adds the device action.
// The first matching rule owns the message, like OSC and webhook.
type Rule struct {
	ID           string   `toml:"id" json:"id"`
	Name         string   `toml:"name" json:"name"`
	Enabled      bool     `toml:"enabled" json:"enabled"`
	Platforms    []string `toml:"platforms,omitempty" json:"platforms"`
	Kind         string   `toml:"kind,omitempty" json:"kind"`
	ContentRegex string   `toml:"content_regex,omitempty" json:"content_regex"`
	MappingID    string   `toml:"mapping_id" json:"mapping_id"`
	MappingName  string   `toml:"mapping_name,omitempty" json:"mapping_name"`
	MinAmount    float64  `toml:"min_amount" json:"min_amount"`
	MaxAmount    float64  `toml:"max_amount" json:"max_amount"`
	// DeviceSlots selects the devices exposed by the app. Empty uses the first
	// Coyote device that is currently connected.
	DeviceSlots []string `toml:"device_slots" json:"device_slots"`
	// Channel is "A" or "B".
	Channel string `toml:"channel" json:"channel"`
	// Intensity is the temporary intensity added for DurationMS, clamped so the
	// final intensity stays within the configured limit. Zero leaves the current
	// intensity untouched.
	Intensity int `toml:"intensity" json:"intensity"`
	// DurationMS is how long the pulse and the temporary intensity stay active.
	DurationMS int `toml:"duration_ms" json:"duration_ms"`
	// Waveform is a built-in preset id or custom1-custom3; empty sends no pulse
	// data.
	Waveform string `toml:"waveform" json:"waveform"`
}

// CustomWaveform returns one upload slot, or an empty string when the slot was
// never normalized.
func (c Config) CustomWaveform(index int) string {
	if index < 0 || index >= len(c.CustomWaveforms) {
		return ""
	}
	return strings.TrimSpace(c.CustomWaveforms[index])
}

// WaveformValid reports whether id names a built-in preset or a filled custom
// slot.
func (c Config) WaveformValid(id string) bool {
	if IsPreset(id) {
		return true
	}
	index, ok := SlotIndex(id)
	return ok && c.CustomWaveform(index) != ""
}
