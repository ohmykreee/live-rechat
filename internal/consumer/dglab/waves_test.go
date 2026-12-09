package dglab

import (
	"encoding/hex"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
)

func TestWaveformFramesCoverDuration(t *testing.T) {
	for _, id := range config.DGLabWaveforms() {
		frames, err := waveformFrames(id, 1000, nil)
		if err != nil {
			t.Fatalf("preset %s: %v", id, err)
		}
		if len(frames) != 10 {
			t.Fatalf("preset %s produced %d frames for 1000 ms, want 10", id, len(frames))
		}
		for _, text := range frames {
			raw, err := hex.DecodeString(text)
			if err != nil {
				t.Fatalf("preset %s frame %q is not hex: %v", id, text, err)
			}
			if len(raw) != 8 {
				t.Fatalf("preset %s frame %q has %d bytes, want 8", id, text, len(raw))
			}
			for _, value := range raw[:4] {
				if value < 10 || value > 240 {
					t.Fatalf("preset %s frequency byte %d out of range", id, value)
				}
			}
			for _, value := range raw[4:] {
				if value > 100 {
					t.Fatalf("preset %s intensity byte %d out of range", id, value)
				}
			}
		}
	}
}

func TestWaveformFramesEdgeCases(t *testing.T) {
	if frames, err := waveformFrames("", 500, nil); err != nil || frames != nil {
		t.Fatalf("empty preset = %v, %v; want nil, nil", frames, err)
	}
	if _, err := waveformFrames("unknown", 500, nil); err == nil {
		t.Fatal("unknown preset must fail")
	}
	frames, err := waveformFrames(config.DGLabWaveformSteady, 50, nil)
	if err != nil {
		t.Fatalf("short duration: %v", err)
	}
	if len(frames) != 1 {
		t.Fatalf("short duration produced %d frames, want 1", len(frames))
	}
}

func TestCustomWaveformFrames(t *testing.T) {
	custom := []string{"Dungeonlab+pulse:35,1,8=0,20,0,1,1/0-1,20-0,40-0,60-0,80-0,100-1,100-1,100-1"}
	frames, err := waveformFrames("custom1", 500, custom)
	if err != nil {
		t.Fatalf("custom waveform: %v", err)
	}
	if len(frames) != 5 {
		t.Fatalf("custom waveform produced %d frames, want 5", len(frames))
	}
	if frames[0] != "0A0A0A0A00000000" {
		t.Fatalf("first custom frame = %q", frames[0])
	}
	if _, err := waveformFrames("custom2", 500, custom); err == nil {
		t.Fatal("an empty custom slot must fail")
	}
	if _, err := waveformFrames("custom1", 500, []string{"not a pulse"}); err == nil {
		t.Fatal("an invalid custom waveform must fail")
	}
}

func TestPulseFrequencyConversion(t *testing.T) {
	cases := map[int]int{10: 100, 20: 50, 50: 20, 100: 10, 5: 120, 2: 180, 1: 240}
	for hz, want := range cases {
		if got := pulseFrequency(hz); got != want {
			t.Fatalf("pulseFrequency(%d) = %d, want %d", hz, got, want)
		}
	}
}
