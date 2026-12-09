package dglabwave

import (
	"strings"
	"testing"
)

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
	waveform, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if waveform.Speed != 1 {
		t.Fatalf("speed = %d, want 1", waveform.Speed)
	}
	if len(waveform.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(waveform.Sections))
	}
	section := waveform.Sections[0]
	if section.StartPeriodMS != 10 || section.EndPeriodMS != 30 || section.DurationMS != 800 || section.Mode != 1 {
		t.Fatalf("unexpected section: %+v", section)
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
	waveform, err := Parse(text)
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
	waveform, err := Parse(text)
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
		{"mode3", "Dungeonlab+pulse:0,1,8=0,20,0,3,1/0-1,100-1"},
		{"mode4", "Dungeonlab+pulse:0,1,8=0,20,0,4,1/0-1,100-1"},
		{"index", "Dungeonlab+pulse:0,1,8=0,84,0,1,1/0-1,100-1"},
		{"duration", "Dungeonlab+pulse:0,1,8=0,20,101,1,1/0-1,100-1"},
		{"points", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1"},
		{"strength", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,101-1"},
		{"point", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,nope-1"},
		{"type", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/0-1,100-2"},
		{"disabled", "Dungeonlab+pulse:0,1,8=0,20,0,1,0/0-1,100-1"},
		{"too long", "Dungeonlab+pulse:0,1,8=0,20,0,1,1/" + strings.TrimSuffix(strings.Repeat("0-1,", 500), ",")},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Parse(test.text); err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", test.text)
			}
		})
	}

	tooMany := valid
	for i := 0; i < MaxSections; i++ {
		tooMany += "+section+0,20,0,1,1/0-1,100-1"
	}
	if _, err := Parse(tooMany); err == nil {
		t.Fatal("more than ten sections must fail")
	}

	tooManyPoints := "Dungeonlab+pulse:0,1,8=0,20,0,1,1/" + strings.TrimSuffix(strings.Repeat("0-1,", MaxPoints+1), ",")
	if _, err := Parse(tooManyPoints); err == nil {
		t.Fatal("more than 500 points must fail")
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
