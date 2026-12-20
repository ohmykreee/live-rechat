package osc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ohmykreee/live-rechat/internal/config"
)

const (
	avatarParametersPrefix = "/avatar/parameters/"
	maxStoredParameters    = 1000
	defaultOSCQueryPort    = 9001
	oscQueryFetchTimeout   = 2 * time.Second
	oscQueryResponseLimit  = 4 << 20
)

var oscQueryClient = &http.Client{
	Timeout: oscQueryFetchTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// normalizedAddressPrefix mirrors the prefix normalization used when rules
// are compiled, so equivalent saved prefixes share the same behavior.
func normalizedAddressPrefix(raw string) string {
	prefix := strings.TrimSpace(raw)
	if prefix == "" {
		prefix = avatarParametersPrefix
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix
}

// parametersEligible decides from the saved consumer configuration, never
// from the caller's request, whether VRChat's avatar parameter list applies.
func parametersEligible(cfg config.OSCConfig) bool {
	return cfg.Enabled && normalizedAddressPrefix(cfg.AddressPrefix) == avatarParametersPrefix
}

// reconcileParameterCacheLocked drops the cached list when the saved target,
// prefix or enabled state changes. The caller must hold c.mu.
func (c *Consumer) reconcileParameterCacheLocked(old config.OSCConfig) {
	current := c.cfg
	changed := old.Enabled != current.Enabled ||
		old.Host != current.Host ||
		old.Port != current.Port ||
		normalizedAddressPrefix(old.AddressPrefix) != normalizedAddressPrefix(current.AddressPrefix)
	if !parametersEligible(current) || changed {
		c.parameterSeq++
		c.clearParametersLocked()
	}
}

type oscParameter struct {
	Name      string
	ValueType string
}

// ParameterList is one fetched VRChat parameter list. ValueTypes maps each
// readable OSCQuery parameter name to the matching rule value type; unknown
// or unsupported OSCQuery types are omitted from the map.
type ParameterList struct {
	Names      []string
	ValueTypes map[string]string
}

func emptyParameterList() ParameterList {
	return ParameterList{Names: []string{}, ValueTypes: map[string]string{}}
}

// clearParametersLocked drops both the cached names and their inferred types.
// The caller must hold c.mu.
func (c *Consumer) clearParametersLocked() {
	c.status.Parameters = []string{}
	c.status.ParameterTypes = map[string]string{}
	c.status.ParametersUpdatedAt = time.Time{}
}

// setParametersLocked replaces the in-memory list. The caller must hold c.mu.
func (c *Consumer) setParametersLocked(parameters []oscParameter, updatedAt time.Time) {
	names := make([]string, 0, len(parameters))
	valueTypes := make(map[string]string, len(parameters))
	for _, parameter := range parameters {
		names = append(names, parameter.Name)
		if parameter.ValueType != "" {
			valueTypes[parameter.Name] = parameter.ValueType
		}
	}
	c.status.Parameters = names
	c.status.ParameterTypes = valueTypes
	c.status.ParametersUpdatedAt = updatedAt
}

func (c *Consumer) parameterListLocked() ParameterList {
	valueTypes := make(map[string]string, len(c.status.ParameterTypes))
	for name, valueType := range c.status.ParameterTypes {
		valueTypes[name] = valueType
	}
	return ParameterList{
		Names:      append([]string{}, c.status.Parameters...),
		ValueTypes: valueTypes,
	}
}

// RefreshParameters is RefreshParameterList limited to the parameter names.
func (c *Consumer) RefreshParameters(ctx context.Context) []string {
	return c.RefreshParameterList(ctx).Names
}

// RefreshParameterList asks VRChat for the current avatar parameter list when
// the saved configuration permits it. The fetch is best effort: an unavailable
// OSCQuery service or an invalid response produces an empty list and never
// becomes a visible consumer error. A successful fetch replaces the cached
// list, a failed fetch clears it, and the list is capped like the VTS assets.
func (c *Consumer) RefreshParameterList(parent context.Context) ParameterList {
	c.mu.Lock()
	if !parametersEligible(c.cfg) {
		c.parameterSeq++
		c.clearParametersLocked()
		c.mu.Unlock()
		return emptyParameterList()
	}
	c.parameterSeq++
	seq := c.parameterSeq
	host, port := c.cfg.Host, c.cfg.Port
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(parent, oscQueryFetchTimeout)
	defer cancel()
	parameters, err := fetchOSCQueryParameters(ctx, host, port)

	c.mu.Lock()
	if c.parameterSeq != seq {
		current := c.parameterListLocked()
		c.mu.Unlock()
		return current
	}
	if err != nil {
		c.clearParametersLocked()
		c.mu.Unlock()
		c.logger.Debug("osc parameter fetch failed", "error", err)
		return emptyParameterList()
	}
	c.setParametersLocked(parameters, time.Now())
	current := c.parameterListLocked()
	c.mu.Unlock()
	c.logger.Debug("osc parameters fetched", "count", len(current.Names))
	return current
}

func fetchOSCQueryParameters(ctx context.Context, host string, oscPort int) ([]oscParameter, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("osc host is empty")
	}
	var lastErr error
	tried := map[string]struct{}{}
	for _, port := range oscQueryCandidatePorts(oscPort) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tried[net.JoinHostPort(host, strconv.Itoa(port))] = struct{}{}
		parameters, err := fetchOSCQueryAt(ctx, host, port)
		if err == nil {
			return parameters, nil
		}
		lastErr = err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	services, discoveryErr := discoverOSCQuery(ctx)
	if discoveryErr != nil && lastErr == nil {
		lastErr = discoveryErr
	}
	for _, service := range services {
		hosts := make([]string, 0, 1+len(service.Addresses))
		hosts = append(hosts, host)
		hosts = append(hosts, service.Addresses...)
		for _, candidateHost := range hosts {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			key := net.JoinHostPort(candidateHost, strconv.Itoa(service.Port))
			if _, ok := tried[key]; ok {
				continue
			}
			tried[key] = struct{}{}
			parameters, err := fetchOSCQueryAt(ctx, candidateHost, service.Port)
			if err == nil {
				return parameters, nil
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no VRChat OSCQuery service found")
	}
	return nil, lastErr
}

// oscQueryCandidatePorts prefers the port next to the configured OSC target
// (the default 9000 becomes 9001) and falls back to VRChat's fixed default
// OSCQuery port when a custom OSC port is configured.
func oscQueryCandidatePorts(oscPort int) []int {
	ports := make([]int, 0, 2)
	if oscPort >= 1 && oscPort < 65535 {
		next := oscPort + 1
		if next != defaultOSCQueryPort {
			ports = append(ports, next)
		}
	}
	ports = append(ports, defaultOSCQueryPort)
	return ports
}

func fetchOSCQueryAt(ctx context.Context, host string, port int) ([]oscParameter, error) {
	endpoint := url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   strings.TrimSuffix(avatarParametersPrefix, "/"),
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := oscQueryClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oscquery returned %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, oscQueryResponseLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > oscQueryResponseLimit {
		return nil, errors.New("oscquery response is too large")
	}
	return parseAvatarParameters(body)
}

type oscQueryNode struct {
	FullPath string                  `json:"FULL_PATH"`
	Type     string                  `json:"TYPE"`
	Contents map[string]oscQueryNode `json:"CONTENTS"`
}

func oscParameterValueType(raw string) string {
	switch strings.TrimSpace(raw) {
	case "T", "F":
		return "bool"
	case "i":
		return "int"
	case "f":
		return "float"
	default:
		return ""
	}
}

func parseAvatarParameters(body []byte) ([]oscParameter, error) {
	var root oscQueryNode
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("invalid oscquery response: %w", err)
	}
	target := strings.TrimSuffix(avatarParametersPrefix, "/")
	node := findOSCQueryNode(&root, target)
	// A response from the requested path normally identifies itself. Tolerate
	// a test or proxy that only returns the node's CONTENTS.
	if node == nil && root.FullPath == "" {
		node = &root
	}
	if node == nil {
		return nil, errors.New("oscquery response has no avatar parameters node")
	}

	valueTypes := make(map[string]string, min(len(node.Contents), maxStoredParameters))
	for key, child := range node.Contents {
		// Nested CONTENTS describe namespaces, not a directly addressable
		// parameter name. Names containing slashes are not valid rule params.
		if len(child.Contents) > 0 {
			continue
		}
		name := key
		if name == "" && child.FullPath != "" {
			if index := strings.LastIndex(child.FullPath, "/"); index >= 0 {
				name = child.FullPath[index+1:]
			}
		}
		name = strings.TrimSpace(decodeOSCUnicodeEscapes(name))
		if !config.ValidOSCParamName(name) {
			continue
		}
		valueType := oscParameterValueType(child.Type)
		if existing, exists := valueTypes[name]; !exists || (existing == "" && valueType != "") {
			valueTypes[name] = valueType
		}
	}
	names := make([]string, 0, len(valueTypes))
	for name := range valueTypes {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		lowerI, lowerJ := strings.ToLower(names[i]), strings.ToLower(names[j])
		if lowerI != lowerJ {
			return lowerI < lowerJ
		}
		return names[i] < names[j]
	})
	if len(names) > maxStoredParameters {
		names = names[:maxStoredParameters]
	}
	parameters := make([]oscParameter, 0, len(names))
	for _, name := range names {
		parameters = append(parameters, oscParameter{Name: name, ValueType: valueTypes[name]})
	}
	return parameters, nil
}

func findOSCQueryNode(node *oscQueryNode, target string) *oscQueryNode {
	if strings.TrimSuffix(node.FullPath, "/") == target {
		return node
	}
	for _, child := range node.Contents {
		if found := findOSCQueryNode(&child, target); found != nil {
			return found
		}
	}
	return nil
}

// decodeOSCUnicodeEscapes turns literal \uXXXX sequences, the form VRChat uses
// for non-ASCII OSC addresses, back into the UTF-8 parameter name that the
// rule editor stores. Surrogate pairs are decoded together.
func decodeOSCUnicodeEscapes(value string) string {
	if !strings.Contains(value, `\u`) {
		return value
	}
	var out strings.Builder
	out.Grow(len(value))
	units := make([]uint16, 0, 8)
	flush := func() {
		if len(units) == 0 {
			return
		}
		for _, r := range utf16.Decode(units) {
			out.WriteRune(r)
		}
		units = units[:0]
	}
	for i := 0; i < len(value); {
		if i+6 <= len(value) && value[i] == '\\' && value[i+1] == 'u' {
			if unit, ok := parseHex16(value[i+2 : i+6]); ok {
				units = append(units, unit)
				i += 6
				continue
			}
		}
		flush()
		_, size := utf8.DecodeRuneInString(value[i:])
		if size <= 0 {
			size = 1
		}
		out.WriteString(value[i : i+size])
		i += size
	}
	flush()
	return out.String()
}

func parseHex16(value string) (uint16, bool) {
	if len(value) != 4 {
		return 0, false
	}
	var out uint16
	for i := 0; i < len(value); i++ {
		out <<= 4
		switch c := value[i]; {
		case c >= '0' && c <= '9':
			out |= uint16(c - '0')
		case c >= 'a' && c <= 'f':
			out |= uint16(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			out |= uint16(c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return out, true
}
