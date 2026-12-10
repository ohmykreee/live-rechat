package acfun

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// authorIDPattern matches the numeric part of a room target.
var authorIDPattern = regexp.MustCompile(`^\d+$`)

// acfunHosts are the hosts that appear in a room link the user can copy.
var acfunHosts = map[string]bool{
	"acfun.cn":      true,
	"www.acfun.cn":  true,
	"m.acfun.cn":    true,
	"live.acfun.cn": true,
}

// parseAuthorID accepts a room number or a live room link. Both forms carry the
// streamer account id that the room API expects.
func parseAuthorID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("enter an AcFun room link or room number first")
	}
	if authorIDPattern.MatchString(trimmed) {
		id, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || id <= 0 {
			return "", errors.New("the AcFun room number must be greater than zero")
		}
		return trimmed, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		// Accept a pasted address without a scheme as long as it is an AcFun host.
		if !strings.Contains(strings.ToLower(trimmed), "acfun.cn") {
			return "", errors.New("cannot read an AcFun room number from that value, enter the room number or link")
		}
		parsed, err = url.Parse("https://" + strings.TrimPrefix(trimmed, "//"))
		if err != nil || parsed.Host == "" {
			return "", errors.New("cannot read an AcFun room number from that value, enter the room number or link")
		}
	}
	if !acfunHosts[strings.ToLower(parsed.Host)] {
		return "", fmt.Errorf("%q is not an AcFun address, use a live.acfun.cn room link", parsed.Host)
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for index := 0; index+1 < len(segments); index++ {
		if !strings.EqualFold(segments[index], "live") {
			continue
		}
		if authorIDPattern.MatchString(segments[index+1]) {
			return segments[index+1], nil
		}
	}
	return "", errors.New("the AcFun link has no room number, open the room and copy its link")
}
