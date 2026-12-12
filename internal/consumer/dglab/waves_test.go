package dglab

import (
	"encoding/hex"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/dglabwave"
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

func TestPeriodEncoding(t *testing.T) {
	cases := map[int]string{
		10:   "0A0A0A0A64646464",
		233:  "7F7F7F7F64646464",
		333:  "9393939364646464",
		1000: "F0F0F0F064646464",
	}
	for period, want := range cases {
		if got := dglabwave.EncodeFrame(period, 100); got != want {
			t.Fatalf("EncodeFrame(%d, 100) = %q, want %q", period, got, want)
		}
	}
}

func TestPreviewPreset(t *testing.T) {
	consumer := &Consumer{}
	preview, ok := consumer.PreviewPreset(config.DGLabWaveformTide)
	if !ok || preview.Frames != 23 || preview.Sections != 1 || preview.DurationMS != 2300 {
		t.Fatalf("unexpected tide preview: %+v, %v", preview, ok)
	}
	if _, ok := consumer.PreviewPreset("unknown"); ok {
		t.Fatal("unknown preset must not preview")
	}
}

func TestBuiltInPresetCycles(t *testing.T) {
	cases := map[string]int{
		config.DGLabWaveformSteady:    1,
		config.DGLabWaveformBreathe:   12,
		config.DGLabWaveformTide:      23,
		config.DGLabWaveformPulse:     16,
		config.DGLabWaveformTap:       84,
		config.DGLabWaveformHeartbeat: 35,
		config.DGLabWaveformBubble:    2,
		config.DGLabWaveformRhythm:    13,
		config.DGLabWaveformWave:      13,
		config.DGLabWaveformClimb:     6,
	}
	for id, want := range cases {
		if got := len(presets[id]); got != want {
			t.Fatalf("preset %q has %d frames, want %d", id, got, want)
		}
	}
}

func TestBuiltInPresetsMatchConfig(t *testing.T) {
	ids := config.DGLabWaveforms()
	if len(presets) != len(ids) {
		t.Fatalf("presets = %d, config ids = %d", len(presets), len(ids))
	}
	for _, id := range ids {
		if len(presets[id]) == 0 {
			t.Fatalf("preset %q has no frames", id)
		}
	}
}
