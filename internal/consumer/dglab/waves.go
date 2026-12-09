package dglab

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/dglabwave"
)

// A frame covers 100 ms of output on one channel. The first four bytes are
// Pulse frequency values (10-240) and the last four are Pulse intensity values
// (0-100); the app plays one frame per tick. The controller generates frames
// locally so a rule only stores a preset name.
const frameMillis = 100

type preset struct {
	frequencyHz int
	// levels is one intensity cycle in percent. The cycle repeats until the
	// rule duration is covered.
	levels []int
}

// presets are generated from simple envelopes instead of copied waveform
// files. They stay inside the documented intensity and frequency range and
// keep the frame data small enough for a single device.op request.
var presets = map[string]preset{
	config.DGLabWaveformSteady: {frequencyHz: 20, levels: []int{60}},
	config.DGLabWaveformBreathe: {
		frequencyHz: 20,
		levels:      cosineLevels(40, 0, 100),
	},
	config.DGLabWaveformTide: {
		frequencyHz: 30,
		levels:      triangleLevels(60, 15, 100),
	},
	config.DGLabWaveformPulse: {
		frequencyHz: 40,
		levels:      []int{100, 100, 100, 0, 0, 0},
	},
	config.DGLabWaveformTap: {
		frequencyHz: 30,
		levels:      []int{0, 0, 0, 0, 0, 0, 0, 100, 0, 0},
	},
	config.DGLabWaveformHeartbeat: {
		frequencyHz: 25,
		levels:      []int{0, 85, 100, 55, 0, 0, 0, 70, 85, 35, 0, 0},
	},
}

// waveformFrames builds the Pulse frames for one rule. An empty preset returns
// nil so the rule only changes the channel intensity. Custom slots are parsed
// from the .pulse text stored in the configuration.
func waveformFrames(id string, durationMS int, custom []string) ([]string, error) {
	if id == "" {
		return nil, nil
	}
	selected, ok := presets[id]
	if !ok {
		index, customID := dglabwave.SlotIndex(id)
		if !customID {
			return nil, fmt.Errorf("unknown waveform preset %q", id)
		}
		text := ""
		if index < len(custom) {
			text = strings.TrimSpace(custom[index])
		}
		if text == "" {
			return nil, fmt.Errorf("custom waveform %q is not set", id)
		}
		waveform, err := dglabwave.Parse(text)
		if err != nil {
			return nil, fmt.Errorf("custom waveform %q is invalid: %w", id, err)
		}
		return waveform.Frames(durationMS), nil
	}
	count := durationMS / frameMillis
	if count < 1 {
		count = 1
	}
	frequency := pulseFrequency(selected.frequencyHz)
	frames := make([]string, count)
	for i := range frames {
		level := selected.levels[i%len(selected.levels)]
		frames[i] = encodeFrame(frequency, level)
	}
	return frames, nil
}

// pulseFrequency converts an electrical pulse frequency in Hz to the
// transmitted 10-240 value documented for Coyote V3 Pulse frames.
func pulseFrequency(hz int) int {
	if hz <= 0 {
		return 10
	}
	unitMS := 1000 / hz
	switch {
	case unitMS <= 100:
		return clampInt(unitMS, 10, 100)
	case unitMS <= 600:
		return (unitMS-100)/5 + 100
	case unitMS <= 1000:
		return (unitMS-600)/10 + 200
	default:
		return 10
	}
}

func encodeFrame(frequency, level int) string {
	frequency = clampInt(frequency, 10, 240)
	level = clampInt(level, 0, 100)
	raw := [8]byte{
		byte(frequency), byte(frequency), byte(frequency), byte(frequency),
		byte(level), byte(level), byte(level), byte(level),
	}
	return strings.ToUpper(hex.EncodeToString(raw[:]))
}

// cosineLevels fills count levels following one full cosine cycle, so the
// envelope starts and ends at the low value.
func cosineLevels(count, low, high int) []int {
	out := make([]int, count)
	midpoint := float64(low+high) / 2
	amplitude := float64(high-low) / 2
	for i := range out {
		out[i] = int(math.Round(midpoint - amplitude*math.Cos(2*math.Pi*float64(i)/float64(count))))
	}
	return out
}

// triangleLevels rises from low to high and back for one cycle.
func triangleLevels(count, low, high int) []int {
	out := make([]int, count)
	period := count / 2
	if period < 1 {
		period = 1
	}
	for i := range out {
		position := i % (period * 2)
		value := low
		if position <= period {
			value = low + (high-low)*position/period
		} else {
			value = high - (high-low)*(position-period)/period
		}
		out[i] = clampInt(value, 0, 100)
	}
	return out
}

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
