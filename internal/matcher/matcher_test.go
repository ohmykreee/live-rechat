package matcher

import (
	"regexp"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestRuleMatch(t *testing.T) {
	mapping := &domain.Mapping{ID: "mapping-chat"}
	cases := []struct {
		name  string
		rule  Rule
		input domain.Message
		want  bool
	}{
		{
			name:  "platform and kind",
			rule:  Rule{Platforms: []string{"bilibili"}, Kind: "gift"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift},
			want:  true,
		},
		{
			name:  "platform mismatch",
			rule:  Rule{Platforms: []string{"bilibili"}, Kind: "gift"},
			input: domain.Message{Platform: "kuaishou", Kind: domain.KindGift},
			want:  false,
		},
		{
			name:  "empty platforms means any",
			rule:  Rule{Kind: "gift"},
			input: domain.Message{Platform: "demo", Kind: domain.KindGift},
			want:  true,
		},
		{
			name:  "wildcard kind",
			rule:  Rule{Kind: "*"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindPaidTop},
			want:  true,
		},
		{
			name:  "content fallback to text",
			rule:  Rule{Kind: "message", ContentRegex: regexp.MustCompile("board")},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Text: "I want to board"},
			want:  true,
		},
		{
			name:  "content mismatch",
			rule:  Rule{Kind: "message", ContentRegex: regexp.MustCompile("board")},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Content: "plain chat"},
			want:  false,
		},
		{
			name:  "mapping match",
			rule:  Rule{Kind: "message", MappingID: "mapping-chat"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindMessage, Mapping: mapping},
			want:  true,
		},
		{
			name:  "mapping name matches first duplicate",
			rule:  Rule{Kind: "gift", MappingName: "same gift"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Mapping: &domain.Mapping{ID: "mapping-a", Name: "same gift"}},
			want:  true,
		},
		{
			name:  "mapping name matches a duplicate even when the saved ID differs",
			rule:  Rule{Kind: "gift", MappingName: "same gift", MappingID: "mapping-a"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Mapping: &domain.Mapping{ID: "mapping-b", Name: "same gift"}},
			want:  true,
		},
		{
			name:  "a matching ID cannot override a different mapping name",
			rule:  Rule{Kind: "gift", MappingName: "same gift", MappingID: "mapping-c"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Mapping: &domain.Mapping{ID: "mapping-c", Name: "other gift"}},
			want:  false,
		},
		{
			name:  "mapping missing",
			rule:  Rule{Kind: "message", MappingID: "mapping-chat"},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindMessage},
			want:  false,
		},
		{
			name:  "amount in range",
			rule:  Rule{Kind: "gift", MinAmount: 5, MaxAmount: 10},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 10},
			want:  true,
		},
		{
			name:  "amount falls back to metadata",
			rule:  Rule{Kind: "gift", MinAmount: 5},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Metadata: map[string]any{"amount": float64(6)}},
			want:  true,
		},
		{
			name:  "amount below range",
			rule:  Rule{Kind: "gift", MinAmount: 5},
			input: domain.Message{Platform: "bilibili", Kind: domain.KindGift, Amount: 1},
			want:  false,
		},
		{
			name:  "NaN metadata cannot satisfy an amount range",
			rule:  Rule{MinAmount: 5, MaxAmount: 10},
			input: domain.Message{Kind: domain.KindGift, Metadata: map[string]any{"amount": "NaN"}},
			want:  false,
		},
		{
			name:  "top-level amount takes precedence over in-range metadata",
			rule:  Rule{MinAmount: 5, MaxAmount: 10},
			input: domain.Message{Kind: domain.KindGift, Amount: 11, Metadata: map[string]any{"amount": "7.50"}},
			want:  false,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := test.rule.Match(test.input); got != test.want {
				t.Fatalf("Match() = %v, want %v", got, test.want)
			}
		})
	}
}
