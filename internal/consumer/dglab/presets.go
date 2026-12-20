package dglab

import (
	"fmt"
	"math"
	"strings"
)

// Built-in preset identifiers accepted by rule waveform settings.
const (
	PresetSteady    = "steady"
	PresetBreathe   = "breathe"
	PresetTide      = "tide"
	PresetPulse     = "pulse"
	PresetTap       = "tap"
	PresetHeartbeat = "heartbeat"
	PresetBubble    = "bubble"
	PresetRhythm    = "rhythm"
	PresetWave      = "wave"
	PresetClimb     = "climb"
)

// PresetIDs lists the built-in preset identifiers in display order.
func PresetIDs() []string {
	return []string{
		PresetSteady, PresetBreathe, PresetTide, PresetPulse, PresetTap,
		PresetHeartbeat, PresetBubble, PresetRhythm, PresetWave, PresetClimb,
	}
}

// IsPreset reports whether id names a built-in preset.
func IsPreset(id string) bool {
	_, ok := presets[id]
	return ok
}

// presets are generated from envelopes inspired by the app's built-in
// waveforms. They keep the same 100 ms frame layout and frequency/amplitude
// ranges, but they are not copies of the app's or dglab-kit's raw frame data.
var presets = buildPresets()

func buildPresets() map[string][]string {
	return map[string][]string{
		PresetSteady:    steadyCycle(),
		PresetBreathe:   breatheCycle(),
		PresetTide:      tideCycle(),
		PresetPulse:     pulseCycle(),
		PresetTap:       tapCycle(),
		PresetHeartbeat: heartbeatCycle(),
		PresetBubble:    bubbleCycle(),
		PresetRhythm:    rhythmCycle(),
		PresetWave:      waveCycle(),
		PresetClimb:     climbCycle(),
	}
}

// waveformFrames builds the Pulse frames for one rule. An empty preset returns
// nil so the rule only changes the channel intensity. Custom slots are parsed
// from the .pulse text stored in the configuration.
func waveformFrames(id string, durationMS int, custom []string) ([]string, error) {
	if id == "" {
		return nil, nil
	}
	cycle, ok := presets[id]
	if !ok {
		index, customID := SlotIndex(id)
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
		waveform, err := ParseWaveform(text)
		if err != nil {
			return nil, fmt.Errorf("custom waveform %q is invalid: %w", id, err)
		}
		return waveform.Frames(durationMS), nil
	}
	count := durationMS / FrameMS
	if count < 1 {
		count = 1
	}
	if maxFrames := MaxRenderMS / FrameMS; count > maxFrames {
		count = maxFrames
	}
	frames := make([]string, count)
	for i := range frames {
		frames[i] = cycle[i%len(cycle)]
	}
	return frames, nil
}

// PreviewPreset returns the rendered preview for one built-in preset. It uses
// the same preset frames a rule would send.
func PreviewPreset(id string) (Preview, bool) {
	cycle, ok := presets[id]
	if !ok {
		return Preview{}, false
	}
	return PreviewFrames(cycle), true
}

// steadyCycle follows the app's shade waveform: a constant 100 % envelope at
// 10 Hz.
func steadyCycle() []string {
	return []string{EncodeFrame(100, 100)}
}

// breatheCycle ramps up over 0.6 s, holds for 0.2 s, and rests for 0.4 s.
func breatheCycle() []string {
	periods := make([]int, 12)
	levels := make([]int, 12)
	for i := range periods {
		periods[i] = 10
	}
	for i := 0; i < 6; i++ {
		levels[i] = i * 20
	}
	levels[6], levels[7] = 100, 100
	return cycle(periods, levels)
}

// tideCycle repeats a slow amplitude wave twice while the period grows from
// 10 ms to 42 ms, then rests for one frame.
func tideCycle() []string {
	periods := make([]int, 23)
	levels := make([]int, 23)
	for i := 0; i < 22; i++ {
		periods[i] = int(math.Round(10 + 32*float64(i)/21))
		phase := i % 11
		if phase < 7 {
			levels[i] = int(math.Round(100 * float64(phase) / 6))
		} else {
			levels[i] = 100 - (phase-6)*8
		}
	}
	periods[22] = 10
	return cycle(periods, levels)
}

// pulseCycle keeps full amplitude while the period sweeps from 10 ms up to
// 400 ms.
func pulseCycle() []string {
	periods := make([]int, 16)
	levels := make([]int, 16)
	for i := 0; i < 11; i++ {
		periods[i] = int(math.Round(10 * math.Pow(7.8, float64(i)/10)))
		levels[i] = 100
	}
	for i := 11; i < len(periods); i++ {
		periods[i] = 140 + (i-11)*65
		levels[i] = 100
	}
	return cycle(periods, levels)
}

// tapCycle alternates three short pulses with four rests, then holds one long
// pulse and ends with a short rest.
func tapCycle() []string {
	periods := make([]int, 0, 84)
	levels := make([]int, 0, 84)
	for repeat := 0; repeat < 6; repeat++ {
		for _, level := range []int{100, 100, 100, 0, 0, 0, 0} {
			periods = append(periods, 24)
			levels = append(levels, level)
		}
	}
	for i := 0; i < 40; i++ {
		periods = append(periods, 160)
		levels = append(levels, 100)
	}
	periods = append(periods, 10, 10)
	levels = append(levels, 0, 0)
	return cycle(periods, levels)
}

// heartbeatCycle follows the app's double thump: a long first beat, a pause,
// a short rising second beat, then a longer pause.
func heartbeatCycle() []string {
	periods := make([]int, 0, 35)
	levels := make([]int, 0, 35)
	for i := 0; i < 6; i++ {
		periods = append(periods, 160)
		levels = append(levels, 100)
	}
	for i := 0; i < 5; i++ {
		periods = append(periods, 10)
		levels = append(levels, 0)
	}
	for _, level := range []int{75, 83, 91, 100} {
		periods = append(periods, 10)
		levels = append(levels, level)
	}
	for i := 0; i < 20; i++ {
		periods = append(periods, 10)
		levels = append(levels, 0)
	}
	return cycle(periods, levels)
}

func bubbleCycle() []string {
	return cycle([]int{45, 45}, []int{0, 100})
}

// rhythmCycle uses a short three-step ramp twice, then five full pulses with
// increasing periods.
func rhythmCycle() []string {
	periods := make([]int, 0, 13)
	levels := make([]int, 0, 13)
	for repeat := 0; repeat < 2; repeat++ {
		for _, level := range []int{0, 50, 100} {
			periods = append(periods, 10)
			levels = append(levels, level)
		}
	}
	for i := 0; i < 5; i++ {
		periods = append(periods, 25+int(4.5*float64(i)))
		levels = append(levels, 100)
	}
	periods = append(periods, 10, 10)
	levels = append(levels, 0, 0)
	return cycle(periods, levels)
}

// waveCycle ramps the period from 10 ms to 50 ms at full amplitude, then
// alternates full and zero amplitude at 10 Hz.
func waveCycle() []string {
	periods := make([]int, 0, 13)
	levels := make([]int, 0, 13)
	for i := 0; i < 4; i++ {
		periods = append(periods, 10+40*i/3)
		levels = append(levels, 100)
	}
	for i := 0; i < 9; i++ {
		periods = append(periods, 10)
		if i%2 == 0 {
			levels = append(levels, 0)
		} else {
			levels = append(levels, 100)
		}
	}
	return cycle(periods, levels)
}

// climbCycle raises both amplitude and frequency over six frames.
func climbCycle() []string {
	return cycle(
		[]int{48, 40, 32, 25, 17, 10},
		[]int{50, 60, 70, 80, 90, 100},
	)
}

func cycle(periods, levels []int) []string {
	if len(periods) != len(levels) || len(periods) == 0 {
		panic("dglab preset cycles must have matching, non-empty period and level lists")
	}
	frames := make([]string, len(periods))
	for i := range periods {
		frames[i] = EncodeFrame(periods[i], levels[i])
	}
	return frames
}
