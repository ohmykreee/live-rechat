// Package dglabwave parses the waveform files exported by the DG-LAB app and
// renders the Pulse frames used by the Coyote V3 protocol.
//
// The .pulse text format has no official specification. This package accepts
// the subset described in docs/dev/dglab.md: fixed frequency and section-wide
// gradient sections, at most ten sections, 500 shape points per section, and
// ten seconds of rendered output.
package dglabwave

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	// Prefix starts every .pulse file exported by the DG-LAB app.
	Prefix = "Dungeonlab+pulse:"
	// SlotCount is the number of custom waveform slots in the configuration.
	SlotCount = 3
	// MaxSections is the number of waveform sections a file may contain.
	MaxSections = 10
	// MaxPoints is the number of shape points allowed in one section.
	MaxPoints = 500
	// MaxDurationMS is the longest rendered waveform accepted for one slot.
	MaxDurationMS = 10000
	// MaxBytes is the largest .pulse text accepted for one slot.
	MaxBytes = 64 * 1024
	// FrameMS is the duration covered by one Pulse frame.
	FrameMS    = 100
	subframeMS = 25
)

// Section is one waveform section with a rendered frequency range and a
// strength envelope.
type Section struct {
	StartPeriodMS int
	EndPeriodMS   int
	DurationMS    int
	Mode          int
	Points        []int
}

// Waveform is a parsed .pulse file.
type Waveform struct {
	Speed    int
	Sections []Section
}

// SlotID returns the rule waveform identifier for a custom slot index.
func SlotID(index int) string {
	return fmt.Sprintf("custom%d", index+1)
}

// SlotIndex reports the zero-based slot index for a custom waveform id.
func SlotIndex(id string) (int, bool) {
	if !strings.HasPrefix(id, "custom") {
		return 0, false
	}
	value, err := strconv.Atoi(strings.TrimPrefix(id, "custom"))
	if err != nil || value < 1 || value > SlotCount {
		return 0, false
	}
	return value - 1, true
}

// Parse validates and decodes one .pulse text.
func Parse(text string) (*Waveform, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, errors.New("file is empty")
	}
	if len(trimmed) > MaxBytes {
		return nil, fmt.Errorf("file is larger than %d bytes", MaxBytes)
	}
	if !strings.HasPrefix(trimmed, Prefix) {
		return nil, fmt.Errorf("file does not start with %q", Prefix)
	}
	body := strings.TrimSpace(strings.TrimPrefix(trimmed, Prefix))
	parts := strings.Split(body, "+section+")
	if len(parts) > MaxSections {
		return nil, fmt.Errorf("file has %d sections; the limit is %d", len(parts), MaxSections)
	}
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return nil, errors.New("file has no waveform sections")
	}

	first := parts[0]
	equal := strings.IndexByte(first, '=')
	if equal < 0 {
		return nil, errors.New("file is missing the metadata prefix before '='")
	}
	speed, err := parseMetadata(first[:equal])
	if err != nil {
		return nil, err
	}
	sectionTexts := append([]string{first[equal+1:]}, parts[1:]...)

	waveform := &Waveform{Speed: speed}
	totalMS := 0
	for index, sectionText := range sectionTexts {
		section, err := parseSection(strings.TrimSpace(sectionText), speed)
		if err != nil {
			return nil, fmt.Errorf("section %d: %w", index+1, err)
		}
		if section.DurationMS == 0 {
			continue
		}
		totalMS += section.DurationMS
		if totalMS > MaxDurationMS {
			return nil, fmt.Errorf("waveform lasts more than %d ms; shorten the sections", MaxDurationMS)
		}
		waveform.Sections = append(waveform.Sections, *section)
	}
	if len(waveform.Sections) == 0 {
		return nil, errors.New("file has no enabled sections")
	}
	return waveform, nil
}

func parseMetadata(raw string) (int, error) {
	fields := strings.Split(raw, ",")
	if len(fields) != 3 {
		return 0, fmt.Errorf("metadata must contain 3 numbers, got %d", len(fields))
	}
	values := make([]int, 3)
	for i, field := range fields {
		value, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return 0, fmt.Errorf("metadata value %q is not a number", strings.TrimSpace(field))
		}
		values[i] = value
	}
	if values[0] < 0 {
		return 0, errors.New("metadata rest duration must not be negative")
	}
	switch values[1] {
	case 1, 2, 4:
	default:
		return 0, fmt.Errorf("speed %d is not supported; use 1, 2 or 4", values[1])
	}
	return values[1], nil
}

func parseSection(text string, speed int) (*Section, error) {
	if text == "" {
		return nil, errors.New("section is empty")
	}
	slash := strings.IndexByte(text, '/')
	if slash < 0 {
		return nil, errors.New("section is missing '/' before the shape points")
	}
	header := strings.Split(text[:slash], ",")
	if len(header) != 5 {
		return nil, fmt.Errorf("section header must contain 5 numbers, got %d", len(header))
	}
	values := make([]int, 5)
	for i, field := range header {
		value, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, fmt.Errorf("section header value %q is not a number", strings.TrimSpace(field))
		}
		values[i] = value
	}
	startPeriod, endPeriod := values[0], values[1]
	durationIndex, mode, enabled := values[2], values[3], values[4]
	if startPeriod < 0 || startPeriod >= len(periodTable) || endPeriod < 0 || endPeriod >= len(periodTable) {
		return nil, errors.New("frequency index is outside 0-83")
	}
	if durationIndex < 0 || durationIndex > 100 {
		return nil, errors.New("duration index is outside 0-100")
	}
	if mode < 1 || mode > 4 {
		return nil, fmt.Errorf("frequency mode %d is outside 1-4", mode)
	}
	if mode == 3 || mode == 4 {
		return nil, fmt.Errorf("frequency mode %d is not supported; only fixed and section-wide gradient sections can be imported", mode)
	}
	if enabled != 0 && enabled != 1 {
		return nil, errors.New("section switch must be 0 or 1")
	}

	rawPoints := strings.Split(text[slash+1:], ",")
	if len(rawPoints) < 2 || len(rawPoints) > MaxPoints {
		return nil, fmt.Errorf("section has %d shape points; the limit is 2-%d", len(rawPoints), MaxPoints)
	}
	points := make([]int, len(rawPoints))
	for i, rawPoint := range rawPoints {
		strength, err := parsePoint(strings.TrimSpace(rawPoint))
		if err != nil {
			return nil, fmt.Errorf("shape point %d: %w", i+1, err)
		}
		points[i] = strength
	}
	if enabled == 0 {
		return &Section{}, nil
	}

	durationMS := sectionDurationMS(durationIndex)
	pointMS := FrameMS / speed
	effectiveMS := len(points) * pointMS
	if effectiveMS < durationMS {
		repeats := (durationMS + effectiveMS - 1) / effectiveMS
		effectiveMS *= repeats
	}
	if effectiveMS > MaxDurationMS {
		return nil, fmt.Errorf("section lasts %d ms; the limit is %d ms", effectiveMS, MaxDurationMS)
	}
	return &Section{
		StartPeriodMS: periodTable[startPeriod],
		EndPeriodMS:   periodTable[endPeriod],
		DurationMS:    effectiveMS,
		Mode:          mode,
		Points:        points,
	}, nil
}

func parsePoint(raw string) (int, error) {
	dash := strings.LastIndexByte(raw, '-')
	if dash <= 0 || dash == len(raw)-1 {
		return 0, errors.New("expected <strength>-<type>")
	}
	strength, err := strconv.ParseFloat(strings.TrimSpace(raw[:dash]), 64)
	if err != nil || math.IsNaN(strength) || math.IsInf(strength, 0) {
		return 0, errors.New("strength is not a number")
	}
	if strength < 0 || strength > 100 {
		return 0, fmt.Errorf("strength %.2f is outside 0-100", strength)
	}
	kind, err := strconv.Atoi(strings.TrimSpace(raw[dash+1:]))
	if err != nil || (kind != 0 && kind != 1) {
		return 0, errors.New("point type must be 0 or 1")
	}
	return int(math.Round(strength)), nil
}

func sectionDurationMS(index int) int {
	duration := (index + 1) * FrameMS
	if duration > MaxDurationMS {
		duration = MaxDurationMS
	}
	return duration
}

// DurationMS returns the length of one rendered waveform cycle.
func (w *Waveform) DurationMS() int {
	total := 0
	for _, section := range w.Sections {
		total += section.DurationMS
	}
	return total
}

// Frames renders the waveform and repeats it to cover durationMS. The result
// always contains at least one frame.
func (w *Waveform) Frames(durationMS int) []string {
	target := durationMS / FrameMS
	if target < 1 {
		target = 1
	}
	cycle := w.cycleFrames()
	if len(cycle) == 0 {
		cycle = []string{"0A0A0A0A00000000"}
	}
	frames := make([]string, target)
	for i := range frames {
		frames[i] = cycle[i%len(cycle)]
	}
	return frames
}

type subframe struct {
	periodMS int
	strength int
}

func (w *Waveform) cycleFrames() []string {
	perPoint := 4 / w.Speed
	subframes := make([]subframe, 0, 128)
	for _, section := range w.Sections {
		pointMS := FrameMS / w.Speed
		repeats := section.DurationMS / (len(section.Points) * pointMS)
		if repeats < 1 {
			repeats = 1
		}
		totalPoints := len(section.Points) * repeats
		for i := 0; i < totalPoints; i++ {
			strength := section.Points[i%len(section.Points)]
			period := section.StartPeriodMS
			if section.Mode == 2 && totalPoints > 1 {
				progress := float64(i) / float64(totalPoints-1)
				period = int(math.Round(float64(section.StartPeriodMS) + float64(section.EndPeriodMS-section.StartPeriodMS)*progress))
			}
			for copyIndex := 0; copyIndex < perPoint; copyIndex++ {
				subframes = append(subframes, subframe{periodMS: period, strength: strength})
			}
		}
	}
	for len(subframes)%4 != 0 {
		subframes = append(subframes, subframe{periodMS: 10, strength: 0})
	}
	if len(subframes) > MaxDurationMS/subframeMS {
		subframes = subframes[:MaxDurationMS/subframeMS]
	}
	frames := make([]string, 0, len(subframes)/4)
	for i := 0; i < len(subframes); i += 4 {
		group := subframes[i : i+4]
		raw := [8]byte{
			byte(periodValue(group[0].periodMS)), byte(periodValue(group[1].periodMS)),
			byte(periodValue(group[2].periodMS)), byte(periodValue(group[3].periodMS)),
			byte(clamp(group[0].strength, 0, 100)), byte(clamp(group[1].strength, 0, 100)),
			byte(clamp(group[2].strength, 0, 100)), byte(clamp(group[3].strength, 0, 100)),
		}
		frames = append(frames, strings.ToUpper(hex.EncodeToString(raw[:])))
	}
	return frames
}

// periodTable maps the app's frequency slider to the Pulse period in
// milliseconds. The values follow the piecewise mapping used by the app.
var periodTable = buildPeriodTable()

func buildPeriodTable() []int {
	table := make([]int, 84)
	for index := range table {
		var value float64
		switch {
		case index <= 40:
			value = float64(index + 10)
		case index <= 55:
			value = float64(2*index - 30)
		case index <= 59:
			value = float64(5*index - 195)
		case index <= 69:
			value = float64(10*index - 490)
		case index <= 75:
			value = 33.321*float64(index) - 2099.4
		case index <= 79:
			value = float64(50*index - 3350)
		default:
			value = float64(100*index - 7300)
		}
		table[index] = int(math.Round(value))
	}
	return table
}

// periodValue compresses a Pulse period in milliseconds to the 10-240 value
// sent in V3 frames.
func periodValue(periodMS int) int {
	switch {
	case periodMS <= 100:
		return clamp(periodMS, 10, 100)
	case periodMS <= 600:
		return (periodMS-100)/5 + 100
	case periodMS <= 1000:
		return (periodMS-600)/10 + 200
	default:
		return 240
	}
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
