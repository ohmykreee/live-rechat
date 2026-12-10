package acfun

import "testing"

func TestParseAuthorID(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "plain number", input: "40740702", want: "40740702"},
		{name: "room link", input: "https://live.acfun.cn/live/40740702", want: "40740702"},
		{name: "bare host", input: "live.acfun.cn/live/40740702?from=share", want: "40740702"},
		{name: "trailing slash", input: "https://live.acfun.cn/live/40740702/", want: "40740702"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "zero", input: "0", wantErr: true},
		{name: "other site", input: "https://live.bilibili.com/123", wantErr: true},
		{name: "no number", input: "https://live.acfun.cn/live/", wantErr: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseAuthorID(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("expected an error for %q, got %q", test.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", test.input, err)
			}
			if got != test.want {
				t.Fatalf("parseAuthorID(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}
