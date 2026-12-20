package dglab

import (
	"strings"
	"testing"
)

func TestDurationTable(t *testing.T) {
	cases := map[int]int{
		0: 100, 49: 5000, 50: 5200, 65: 8500, 68: 10000, 69: 11000,
		78: 20000, 83: 36600, 92: 100000, 99: 300000,
	}
	if len(durationTableMS) != 100 {
		t.Fatalf("duration table has %d entries, want 100", len(durationTableMS))
	}
	for index, want := range cases {
		if got := durationTableMS[index]; got != want {
			t.Fatalf("durationTableMS[%d] = %d, want %d", index, got, want)
		}
	}
}

func TestPeriodTable(t *testing.T) {
	cases := map[int]int{
		0: 10, 40: 50, 41: 52, 55: 80, 59: 100, 69: 200,
		70: 233, 75: 400, 76: 450, 79: 600, 80: 700, 83: 1000,
	}
	for index, want := range cases {
		if got := periodTable[index]; got != want {
			t.Fatalf("periodTable[%d] = %d, want %d", index, got, want)
		}
	}
}

func TestParseFixedWaveform(t *testing.T) {
	text := "Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if waveform.Speed != 1 {
		t.Fatalf("speed = %d, want 1", waveform.Speed)
	}
	if waveform.RestMS != 3500 {
		t.Fatalf("rest = %d, want 3500", waveform.RestMS)
	}
	if len(waveform.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(waveform.Sections))
	}
	section := waveform.Sections[0]
	if section.StartPeriodMS != 10 || section.EndPeriodMS != 30 || section.DurationMS != 800 || section.Mode != 1 {
		t.Fatalf("unexpected section: %+v", section)
	}
	if waveform.DurationMS() != 4300 {
		t.Fatalf("duration = %d, want 4300", waveform.DurationMS())
	}
	frames := waveform.Frames(800)
	if len(frames) != 8 {
		t.Fatalf("frames = %d, want 8", len(frames))
	}
	if frames[0] != "0A0A0A0A00000000" {
		t.Fatalf("first frame = %q", frames[0])
	}
	if frames[7] != "0A0A0A0A64646464" {
		t.Fatalf("last frame = %q", frames[7])
	}
	if long := waveform.Frames(2000); len(long) != 20 {
		t.Fatalf("repeated frames = %d, want 20", len(long))
	}
}

func TestParseSectionGradient(t *testing.T) {
	text := "Dungeonlab+pulse:0,1,8=0,32,19,2,1/0-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	frames := waveform.Frames(2000)
	if len(frames) != 20 {
		t.Fatalf("frames = %d, want 20", len(frames))
	}
	if frames[0][:2] != "0A" || frames[0][8:] != "00000000" {
		t.Fatalf("first frame = %q", frames[0])
	}
	if frames[19][:2] != "2A" || frames[19][8:] != "64646464" {
		t.Fatalf("last frame = %q", frames[19])
	}
}

func TestParseSpeedPacking(t *testing.T) {
	text := "Dungeonlab+pulse:0,4,8=0,20,0,1,1/0-1,25-1,50-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	frames := waveform.Frames(100)
	if len(frames) != 1 {
		t.Fatalf("frames = %d, want 1", len(frames))
	}
	if frames[0] != "0A0A0A0A00193264" {
		t.Fatalf("frame = %q, want 0A0A0A0A00193264", frames[0])
	}
}

func TestParseFrequencyModes(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []int
	}{
		{
			name: "section gradient",
			text: "Dungeonlab+pulse:0,1,8=0,20,5,2,1/0-1,100-1",
			want: []int{10, 14, 18, 22, 26, 30},
		},
		{
			name: "within element",
			text: "Dungeonlab+pulse:0,1,8=0,20,5,3,1/0-1,100-1",
			want: []int{10, 30, 10, 30, 10, 30},
		},
		{
			name: "between elements",
			text: "Dungeonlab+pulse:0,1,8=0,20,5,4,1/0-1,100-1",
			want: []int{10, 10, 20, 20, 30, 30},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			waveform, err := ParseWaveform(test.text)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			samples := waveform.Preview().Samples
			got := make([]int, 0, len(samples)/4)
			for i := 0; i < len(samples); i += 4 {
				got = append(got, samples[i].PeriodMS)
			}
			if len(got) < len(test.want) {
				t.Fatalf("periods = %v, want at least %v", got, test.want)
			}
			for i := range test.want {
				if got[i] != test.want[i] {
					t.Fatalf("periods = %v, want %v at the start", got, test.want)
				}
			}
		})
	}
}

func TestParseRestAndPreview(t *testing.T) {
	text := "Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	preview := waveform.Preview()
	if preview.DurationMS != 3700 || preview.RenderedMS != 3700 || preview.Truncated {
		t.Fatalf("unexpected preview summary: %+v", preview)
	}
	if preview.Samples[0].Amplitude != 0 || preview.Samples[4].Amplitude != 100 {
		t.Fatalf("unexpected section samples: %+v", preview.Samples[:4])
	}
	rest := preview.Samples[200/25]
	if rest.Amplitude != 0 || rest.PeriodMS != 10 || rest.Section != 0 {
		t.Fatalf("unexpected rest sample: %+v", rest)
	}
}

func TestParseHeaderlessExport(t *testing.T) {
	text := "Dungeonlab+pulse:0,20,0,1,1/0-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if waveform.Speed != 1 || waveform.RestMS != 0 {
		t.Fatalf("unexpected defaults: speed=%d rest=%d", waveform.Speed, waveform.RestMS)
	}
	if waveform.DurationMS() != 200 {
		t.Fatalf("duration = %d, want 200", waveform.DurationMS())
	}
}

func TestParseLongWaveformRendering(t *testing.T) {
	text := "Dungeonlab+pulse:0,1,8=0,20,99,1,1/0-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if waveform.DurationMS() != 300000 {
		t.Fatalf("duration = %d, want 300000", waveform.DurationMS())
	}
	if frames := waveform.Frames(1000); len(frames) != 10 {
		t.Fatalf("frames = %d, want 10", len(frames))
	}
	preview := waveform.Preview()
	if !preview.Truncated || preview.RenderedMS != MaxRenderMS {
		t.Fatalf("unexpected preview: %+v", preview)
	}
}

func TestPeriodValueRounding(t *testing.T) {
	cases := map[int]int{
		10: 10, 50: 50, 100: 100, 233: 127, 333: 147, 600: 200, 700: 210, 1000: 240,
	}
	for period, want := range cases {
		if got := periodValue(period); got != want {
			t.Fatalf("periodValue(%d) = %d, want %d", period, got, want)
		}
	}
}

func TestPreviewKeepsCustomLength(t *testing.T) {
	text := "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1"
	waveform, err := ParseWaveform(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	preview := waveform.Preview()
	if preview.DurationMS != 800 || preview.RenderedMS != 800 {
		t.Fatalf("custom preview must keep its file length: %+v", preview)
	}
	if preview.Frames != 8 || len(preview.Samples) != 32 || preview.Truncated {
		t.Fatalf("unexpected custom preview: %+v", preview)
	}
}

func TestPreviewFrames(t *testing.T) {
	frames := []string{"0A0A0A0A00000000", "7F7F7F7F64646464"}
	preview := PreviewFrames(frames)
	if preview.Sections != 1 || preview.Frames != 20 || preview.DurationMS != 200 {
		t.Fatalf("unexpected preview summary: %+v", preview)
	}
	if len(preview.Samples) != 80 || preview.RenderedMS != 2000 || preview.Truncated {
		t.Fatalf("unexpected preview samples: %+v", preview)
	}
	if preview.Samples[0].PeriodMS != 10 || preview.Samples[0].Amplitude != 0 {
		t.Fatalf("unexpected first sample: %+v", preview.Samples[0])
	}
	if preview.Samples[4].PeriodMS != 235 || preview.Samples[4].Amplitude != 100 {
		t.Fatalf("unexpected second frame sample: %+v", preview.Samples[4])
	}
}

func TestPeriodFromValue(t *testing.T) {
	cases := map[int]int{0: 10, 10: 10, 100: 100, 127: 235, 160: 400, 200: 600, 240: 1000}
	for value, want := range cases {
		if got := periodFromValue(value); got != want {
			t.Fatalf("periodFromValue(%d) = %d, want %d", value, got, want)
		}
	}
}

func TestParseRejectsUnsupportedInput(t *testing.T) {
	valid := "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,100-1"
	cases := []struct {
		name string
		text string
	}{
		{"empty", "   "},
		{"prefix", "0,1,8=0,20,0,1,1/0-1,100-1"},
		{"metadata", "Dungeonlab+pulse:0,1=0,20,0,1,1/0-1,100-1"},
		{"speed", "Dungeonlab+pulse:0,3,8=0,20,0,1,1/0-1,100-1"},
		{"rest", "Dungeonlab+pulse:7000,1,8=0,20,0,1,1/0-1,100-1"},
		{"index", "Dungeonlab+pulse:0,1,8=0,84,0,1,1/0-1,100-1"},
		{"duration", "Dungeonlab+pulse:0,1,8=0,20,100,1,1/0-1,100-1"},
		{"points", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1"},
		{"strength", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,101-1"},
		{"point", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,nope-1"},
		{"type", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,100-2"},
		{"disabled", "Dungeonlab+pulse:0,1,8=0,20,0,1,0/0-1,100-1"},
		{"too many points", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/" + strings.TrimSuffix(strings.Repeat("0-1,", MaxPoints+1), ",")},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := ParseWaveform(test.text); err == nil {
				t.Fatalf("ParseWaveform(%q) succeeded, want error", test.text)
			}
		})
	}

	tooMany := valid
	for i := 0; i < MaxSections; i++ {
		tooMany += "+section+0,20,0,1,1/0-1,100-1"
	}
	if _, err := ParseWaveform(tooMany); err == nil {
		t.Fatal("more than ten sections must fail")
	}
}

func TestSlotHelpers(t *testing.T) {
	for index := 0; index < SlotCount; index++ {
		id := SlotID(index)
		got, ok := SlotIndex(id)
		if !ok || got != index {
			t.Fatalf("SlotIndex(%q) = %d, %v", id, got, ok)
		}
	}
	for _, id := range []string{"custom", "custom0", "custom4", "steady"} {
		if _, ok := SlotIndex(id); ok {
			t.Fatalf("SlotIndex(%q) accepted", id)
		}
	}
}
