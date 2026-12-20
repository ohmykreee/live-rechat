// Package matcher implements the message-matching fields shared by consumer
// rules. VRChat OSC and the web highlight panel use the same semantics.
package matcher

import (
	"math"
	"regexp"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// Rule matches mapped messages by platform, kind, style, content and amount.
// An empty platform list matches every platform. An empty or "*" kind is
// unrestricted at this package level, while validated consumer rules must use
// a concrete kind. ContentRegex only applies to message and paid-top kinds at
// the call site, matching the configuration contract.
type Rule struct {
	Platforms    []string
	Kind         string
	MappingID    string
	MappingName  string
	ContentRegex *regexp.Regexp
	MinAmount    float64
	MaxAmount    float64
}

// Match reports whether one mapped message satisfies the rule.
func (r Rule) Match(message domain.Message) bool {
	if !scopeMatches(r.Platforms, message.Platform) {
		return false
	}
	if r.Kind != "" && r.Kind != "*" && r.Kind != string(message.Kind) {
		return false
	}
	if r.ContentRegex != nil {
		text := message.Content
		if text == "" {
			text = message.Text
		}
		if !r.ContentRegex.MatchString(text) {
			return false
		}
	}
	if name := strings.TrimSpace(r.MappingName); name != "" {
		if message.Mapping == nil || strings.TrimSpace(message.Mapping.Name) != name {
			return false
		}
	} else if r.MappingID != "" {
		if message.Mapping == nil || message.Mapping.ID != r.MappingID {
			return false
		}
	}
	if r.MinAmount > 0 || r.MaxAmount > 0 {
		amount := messageAmount(message)
		if math.IsNaN(amount) || math.IsInf(amount, 0) {
			return false
		}
		if r.MinAmount > 0 && amount < r.MinAmount {
			return false
		}
		if r.MaxAmount > 0 && amount > r.MaxAmount {
			return false
		}
	}
	return true
}

// scopeMatches reports whether value belongs to scope. An empty scope means
// any value.
func scopeMatches(scope []string, value string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, item := range scope {
		if item == value {
			return true
		}
	}
	return false
}

func messageAmount(message domain.Message) float64 {
	if message.Amount != 0 {
		return message.Amount
	}
	if found, ok := domain.MetadataFloat(message.Metadata, "amount"); ok {
		return found
	}
	return 0
}
