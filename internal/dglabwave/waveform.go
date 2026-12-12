// Package dglabwave parses the waveform files exported by the DG-LAB app and
// renders the Pulse frames used by the Coyote V3 protocol.
//
// The .pulse text format has no official specification. This package accepts
// the subset described in docs/dev/dglab.md: all four frequency modes, up to
// ten sections, shape points limited by MaxPoints, and an optional rest period
// after the last section. The rendered output is capped at 60 seconds because
// a rule cannot run longer than that.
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
	MaxPoints = 10000
	// MaxBytes is the largest .pulse text accepted for one slot.
	MaxBytes = 128 * 1024
	// MaxRestMS is the longest rest period accepted after the last section.
	MaxRestMS = 600000
	// MaxDurationMS is the longest parsed waveform, including the rest period.
	MaxDurationMS = 3600000
	// MaxRenderMS is the longest waveform cycle rendered for one trigger. Rules
	// run for at most 60 seconds, so a longer cycle is only used from its start.
	MaxRenderMS = 60000
	// MinPreviewMS is the shortest built-in preset preview. Presets are cyclic,
	// so a short preset is repeated enough for the progress bar to be usable.
	// Custom .pulse previews are not extended: they stop at the file's end.
	MinPreviewMS = 2000
	// FrameMS is the duration covered by one Pulse frame.
	FrameMS = 100
	// subframeMS is the duration covered by one value in a Pulse frame.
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
	// Repeats is how many complete shape passes cover DurationMS.
	Repeats int
}

// Waveform is a parsed .pulse file.
type Waveform struct {
	Speed    int
	RestMS   int
	Sections []Section
}

// PreviewSample is one 25 ms value used by the configuration page preview.
type PreviewSample struct {
	TimeMS    int `json:"time_ms"`
	Amplitude int `json:"amplitude"`
	PeriodMS  int `json:"period_ms"`
	Section   int `json:"section"`
}

// Preview describes one rendered waveform cycle for the configuration page.
// DurationMS is the parsed cycle length; RenderedMS and Samples stop at
// MaxRenderMS.
type Preview struct {
	Speed      int             `json:"speed"`
	Sections   int             `json:"sections"`
	RestMS     int             `json:"rest_ms"`
	DurationMS int             `json:"duration_ms"`
	RenderedMS int             `json:"rendered_ms"`
	Frames     int             `json:"frames"`
	Truncated  bool            `json:"truncated"`
	Samples    []PreviewSample `json:"samples"`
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
	if body == "" {
		return nil, errors.New("file has no waveform sections")
	}
	parts := strings.Split(body, "+section+")
	if len(parts) > MaxSections {
		return nil, fmt.Errorf("file has %d sections; the limit is %d", len(parts), MaxSections)
	}

	first := parts[0]
	speed := 1
	restMS := 0
	sectionTexts := parts
	if equal := strings.IndexByte(first, '='); equal >= 0 {
		parsedRest, parsedSpeed, err := parseMetadata(first[:equal])
		if err != nil {
			return nil, err
		}
		speed, restMS = parsedSpeed, parsedRest
		sectionTexts = append([]string{first[equal+1:]}, parts[1:]...)
	}

	waveform := &Waveform{Speed: speed, RestMS: restMS}
	totalMS := restMS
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
			return nil, fmt.Errorf("waveform lasts more than %d ms; shorten the sections or the rest period", MaxDurationMS)
		}
		waveform.Sections = append(waveform.Sections, *section)
	}
	if len(waveform.Sections) == 0 {
		return nil, errors.New("file has no enabled sections")
	}
	return waveform, nil
}

// parseMetadata decodes the optional "<rest>,<speed>,<balance>=" header. Older
// exports omit the header entirely; that form is accepted with the app
// defaults (no rest, 1x speed).
func parseMetadata(raw string) (int, int, error) {
	fields := strings.Split(raw, ",")
	if len(fields) != 3 {
		return 0, 0, fmt.Errorf("metadata must contain 3 numbers, got %d", len(fields))
	}
	values := make([]int, 3)
	for i, field := range fields {
		value, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return 0, 0, fmt.Errorf("metadata value %q is not a number", strings.TrimSpace(field))
		}
		values[i] = value
	}
	if values[0] < 0 || values[0] > MaxRestMS/FrameMS {
		return 0, 0, fmt.Errorf("rest period must be between 0 and %d ms", MaxRestMS)
	}
	switch values[1] {
	case 1, 2, 4:
	default:
		return 0, 0, fmt.Errorf("speed %d is not supported; use 1, 2 or 4", values[1])
	}
	// The third value is not used for rendering. The app writes 16 by default,
	// but older files contain other values, so it is only checked for being a
	// number.
	return values[0] * FrameMS, values[1], nil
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
	if durationIndex < 0 || durationIndex >= len(durationTableMS) {
		return nil, errors.New("duration index is outside 0-99")
	}
	if mode < 1 || mode > 4 {
		return nil, fmt.Errorf("frequency mode %d is outside 1-4", mode)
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
	repeats := 1
	if effectiveMS < durationMS {
		repeats = (durationMS + effectiveMS - 1) / effectiveMS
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
		Repeats:       repeats,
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

// durationTableMS is the app's section-length slider. Index 0 is 0.1 s, index
// 49 is 5.0 s, and the values become coarser up to 300 s at index 99.
var durationTableMS = buildDurationTable()

func buildDurationTable() []int {
	table := make([]int, 0, 100)
	for tenths := 1; tenths <= 49; tenths++ {
		table = append(table, tenths*100)
	}
	for tenths := 50; tenths <= 78; tenths += 2 {
		table = append(table, tenths*100)
	}
	for _, tenths := range []int{80, 85, 90, 95} {
		table = append(table, tenths*100)
	}
	for seconds := 10; seconds <= 19; seconds++ {
		table = append(table, seconds*1000)
	}
	for _, seconds := range []float64{20, 23.4, 26.6, 30, 33.4, 36.6} {
		table = append(table, int(math.Round(seconds*1000)))
	}
	for _, seconds := range []int{40, 45, 50, 55, 60, 70, 80, 90, 100, 120, 140, 160, 180, 200, 250, 300} {
		table = append(table, seconds*1000)
	}
	return table
}

func sectionDurationMS(index int) int {
	if index < 0 || index >= len(durationTableMS) {
		return FrameMS
	}
	return durationTableMS[index]
}

// DurationMS returns the length of one rendered waveform cycle, including the
// rest period.
func (w *Waveform) DurationMS() int {
	total := w.RestMS
	for _, section := range w.Sections {
		total += section.DurationMS
	}
	return total
}

// Frames renders the waveform and repeats it to cover durationMS. The result
// always contains at least one frame and is capped at MaxRenderMS.
func (w *Waveform) Frames(durationMS int) []string {
	target := durationMS / FrameMS
	if target < 1 {
		target = 1
	}
	if maxFrames := MaxRenderMS / FrameMS; target > maxFrames {
		target = maxFrames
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

// Preview renders one cycle as 25 ms samples for the configuration page.
func (w *Waveform) Preview() Preview {
	subframes := w.renderSubframes(MaxRenderMS)
	samples := make([]PreviewSample, 0, len(subframes))
	for _, frame := range subframes {
		samples = append(samples, PreviewSample{
			TimeMS:    len(samples) * subframeMS,
			Amplitude: frame.strength,
			PeriodMS:  frame.periodMS,
			Section:   frame.section,
		})
	}
	// Match cycleFrames: a partial frame is padded, then short cycles repeat so
	// the progress bar is usable.
	for len(samples)%4 != 0 {
		samples = append(samples, PreviewSample{
			TimeMS:   len(samples) * subframeMS,
			PeriodMS: 10,
			Section:  0,
		})
	}
	duration := w.DurationMS()
	rendered := len(samples) * subframeMS
	return Preview{
		Speed:      w.Speed,
		Sections:   len(w.Sections),
		RestMS:     w.RestMS,
		DurationMS: duration,
		RenderedMS: rendered,
		Frames:     len(samples) / 4,
		Truncated:  rendered < duration,
		Samples:    samples,
	}
}

// PreviewFrames builds a preview from already-encoded 100 ms frames. It is
// used by the built-in presets, which are generated as frames instead of being
// parsed from a .pulse file.
func PreviewFrames(frames []string) Preview {
	limit := MaxRenderMS / subframeMS
	samples := make([]PreviewSample, 0, len(frames)*4)
	for _, text := range frames {
		raw, err := hex.DecodeString(text)
		if err != nil || len(raw) != 8 {
			continue
		}
		for offset := 0; offset < 4 && len(samples) < limit; offset++ {
			samples = append(samples, PreviewSample{
				TimeMS:    len(samples) * subframeMS,
				Amplitude: int(raw[4+offset]),
				PeriodMS:  periodFromValue(int(raw[offset])),
				Section:   1,
			})
		}
		if len(samples) >= limit {
			break
		}
	}
	samples = extendPreviewSamples(samples)
	duration := len(frames) * FrameMS
	rendered := len(samples) * subframeMS
	return Preview{
		Speed:      1,
		Sections:   1,
		DurationMS: duration,
		RenderedMS: rendered,
		Frames:     len(samples) / 4,
		Truncated:  rendered < duration,
		Samples:    samples,
	}
}

// extendPreviewSamples repeats a short cycle until the preview is at least
// MinPreviewMS long. Samples are assumed to be frame-aligned.
func extendPreviewSamples(samples []PreviewSample) []PreviewSample {
	if len(samples) == 0 {
		return samples
	}
	cycleMS := len(samples) * subframeMS
	if cycleMS >= MinPreviewMS {
		return samples
	}
	target := (MinPreviewMS + cycleMS - 1) / cycleMS * cycleMS
	targetSamples := target / subframeMS
	out := make([]PreviewSample, 0, targetSamples)
	for len(out) < targetSamples {
		for _, sample := range samples {
			if len(out) >= targetSamples {
				break
			}
			out = append(out, PreviewSample{
				TimeMS:    len(out) * subframeMS,
				Amplitude: sample.Amplitude,
				PeriodMS:  sample.PeriodMS,
				Section:   sample.Section,
			})
		}
	}
	return out
}

// periodFromValue reverses the 10-240 Pulse value back to milliseconds. The
// mapping is lossy because the frame only stores the compressed value.
func periodFromValue(value int) int {
	switch {
	case value <= 100:
		return clamp(value, 10, 100)
	case value <= 200:
		return (value-100)*5 + 100
	default:
		return (value-200)*10 + 600
	}
}

type subframe struct {
	periodMS int
	strength int
	section  int
}

func (w *Waveform) cycleFrames() []string {
	subframes := w.renderSubframes(MaxRenderMS)
	for len(subframes)%4 != 0 {
		subframes = append(subframes, subframe{periodMS: 10})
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

func (w *Waveform) renderSubframes(limitMS int) []subframe {
	limit := limitMS / subframeMS
	if limit < 1 {
		limit = 1
	}
	out := make([]subframe, 0, 128)
	perPoint := 4 / w.Speed
	for sectionIndex, section := range w.Sections {
		if len(out) >= limit {
			break
		}
		totalPoints := len(section.Points) * section.Repeats
		for pointIndex := 0; pointIndex < totalPoints && len(out) < limit; pointIndex++ {
			strength := section.Points[pointIndex%len(section.Points)]
			period := sectionPeriod(section, pointIndex, totalPoints)
			for copyIndex := 0; copyIndex < perPoint && len(out) < limit; copyIndex++ {
				out = append(out, subframe{periodMS: period, strength: strength, section: sectionIndex + 1})
			}
		}
	}
	restFrames := w.RestMS / subframeMS
	for i := 0; i < restFrames && len(out) < limit; i++ {
		out = append(out, subframe{periodMS: 10})
	}
	return out
}

func sectionPeriod(section Section, index, totalPoints int) int {
	progress := 0.0
	switch section.Mode {
	case 2:
		if totalPoints > 1 {
			progress = float64(index) / float64(totalPoints-1)
		}
	case 3:
		if points := len(section.Points); points > 1 {
			progress = float64(index%points) / float64(points-1)
		}
	case 4:
		if points := len(section.Points); points > 0 && section.Repeats > 1 {
			progress = float64(index/points) / float64(section.Repeats-1)
		}
	}
	if progress == 0 {
		return section.StartPeriodMS
	}
	return int(math.Round(float64(section.StartPeriodMS) + float64(section.EndPeriodMS-section.StartPeriodMS)*progress))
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

// EncodeFrame builds one 100 ms Pulse frame from a period in milliseconds and
// an amplitude in percent. All four subframes use the same value.
func EncodeFrame(periodMS, level int) string {
	frequency := periodValue(periodMS)
	level = clamp(level, 0, 100)
	raw := [8]byte{
		byte(frequency), byte(frequency), byte(frequency), byte(frequency),
		byte(level), byte(level), byte(level), byte(level),
	}
	return strings.ToUpper(hex.EncodeToString(raw[:]))
}

// periodValue compresses a Pulse period in milliseconds to the 10-240 value
// sent in V3 frames.
func periodValue(periodMS int) int {
	switch {
	case periodMS <= 100:
		return clamp(periodMS, 10, 100)
	case periodMS <= 600:
		return 100 + int(math.Round(float64(periodMS-100)/5))
	case periodMS <= 1000:
		return 200 + int(math.Round(float64(periodMS-600)/10))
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
