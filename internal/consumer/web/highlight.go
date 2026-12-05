package web

import (
	"regexp"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/matcher"
)

// compiledHighlightRule holds a validated highlight rule and its regex.
// Matching mirrors the VRChat OSC rules so the settings behave predictably.
type compiledHighlightRule struct {
	rule  config.WebHighlightRule
	match matcher.Rule
}

func compileHighlightRules(rules []config.WebHighlightRule) []compiledHighlightRule {
	out := make([]compiledHighlightRule, 0, len(rules))
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		pattern := strings.TrimSpace(rule.ContentRegex)
		if rule.Kind != string(domain.KindMessage) && rule.Kind != string(domain.KindPaidTop) {
			pattern = ""
		}
		if pattern == "" && rule.Kind == string(domain.KindMessage) {
			// The settings form requires a pattern for normal chat. Ignore an
			// invalid hand-edited rule instead of highlighting every message.
			continue
		}
		var contentRegex *regexp.Regexp
		if pattern != "" {
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				continue
			}
			contentRegex = compiled
		}
		out = append(out, compiledHighlightRule{
			rule: rule,
			match: matcher.Rule{
				Platforms: rule.Platforms, Kind: rule.Kind, MappingID: rule.MappingID, MappingName: rule.MappingName,
				ContentRegex: contentRegex, MinAmount: rule.MinAmount, MaxAmount: rule.MaxAmount,
			},
		})
	}
	return out
}

func highlightActive(rules []config.WebHighlightRule) bool {
	for _, rule := range rules {
		if rule.Enabled {
			return true
		}
	}
	return false
}

func highlightMatches(rules []compiledHighlightRule, message domain.Message) bool {
	for _, rule := range rules {
		if highlightRuleMatches(rule, message) {
			return true
		}
	}
	return false
}

func highlightRuleMatches(rule compiledHighlightRule, message domain.Message) bool {
	return rule.rule.Enabled && rule.match.Match(message)
}
