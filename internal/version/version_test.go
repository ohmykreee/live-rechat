package version

import "testing"

func TestDisplayFollowsChannel(t *testing.T) {
	original := Channel
	defer func() { Channel = original }()

	cases := []struct {
		channel string
		want    string
		nightly bool
	}{
		{ChannelRelease, "v" + Version, false},
		{ChannelNightly, "nightly v" + Version, true},
	}
	for _, c := range cases {
		Channel = c.channel
		if got := Display(); got != c.want {
			t.Errorf("channel %q: Display() = %q, want %q", c.channel, got, c.want)
		}
		if got := IsNightly(); got != c.nightly {
			t.Errorf("channel %q: IsNightly() = %v, want %v", c.channel, got, c.nightly)
		}
	}
}

func TestDefaultIsRelease(t *testing.T) {
	if Channel != ChannelRelease {
		t.Fatalf("default channel = %q, want %q", Channel, ChannelRelease)
	}
}
