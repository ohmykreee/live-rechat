package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validVTSBase() Config {
	cfg := Default()
	cfg.Consumers.VTS.Parameters = []VTSParameter{{
		Name: "GiftMood", Explanation: "Reaction to a gift", Min: 0, Max: 1, DefaultValue: 0.5,
	}}
	cfg.Consumers.VTS.Rules = []VTSRule{{
		ID: "vts-1", Name: "Gift hotkey", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
		Action: "hotkey", HotkeyID: "hk-1",
	}}
	return cfg
}

func TestVTSConfigDefaultsAndRedaction(t *testing.T) {
	cfg := Default()
	normalize(&cfg)
	vts := cfg.Consumers.VTS
	if vts.Host != "127.0.0.1" || vts.Port != VTSDefaultPort {
		t.Fatalf("unexpected VTS defaults: %+v", vts)
	}
	if vts.Parameters == nil || vts.Rules == nil {
		t.Fatalf("VTS collections should default to empty arrays: %+v", vts)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default VTS configuration should be valid: %v", err)
	}

	cfg.Consumers.VTS.AuthenticationToken = "secret-token"
	redacted := cfg.Redacted()
	if redacted.Consumers.VTS.AuthenticationToken != "configured" {
		t.Fatalf("diagnostics did not redact the VTS token: %q", redacted.Consumers.VTS.AuthenticationToken)
	}
	if cfg.Consumers.VTS.AuthenticationToken != "secret-token" {
		t.Fatal("redaction mutated the original token")
	}
}

func TestVTSConfigValidationLimits(t *testing.T) {
	if err := validVTSBase().Validate(); err != nil {
		t.Fatalf("valid VTS configuration was rejected: %v", err)
	}

	manyParameters := make([]VTSParameter, VTSMaxParameters+1)
	for i := range manyParameters {
		manyParameters[i] = VTSParameter{Name: vtsTestParamName(i), Min: 0, Max: 1, DefaultValue: 0}
	}
	tests := []struct {
		name    string
		mutate  func(*VTSConfig)
		message string
	}{
		{name: "empty host", mutate: func(v *VTSConfig) { v.Host = "" }, message: "host must be"},
		{name: "host scheme", mutate: func(v *VTSConfig) { v.Host = "http://127.0.0.1" }, message: "host must be"},
		{name: "host underscore", mutate: func(v *VTSConfig) { v.Host = "bad_host" }, message: "host must be"},
		{name: "port zero", mutate: func(v *VTSConfig) { v.Port = 0 }, message: "port must be between 1 and 65535"},
		{name: "port too high", mutate: func(v *VTSConfig) { v.Port = 65536 }, message: "port must be between 1 and 65535"},
		{name: "token too long", mutate: func(v *VTSConfig) { v.AuthenticationToken = strings.Repeat("a", 65) }, message: "authentication token is invalid"},
		{name: "token has space", mutate: func(v *VTSConfig) { v.AuthenticationToken = "bad token" }, message: "authentication token is invalid"},
		{name: "too many parameters", mutate: func(v *VTSConfig) { v.Parameters = manyParameters }, message: "at most 100 custom parameters"},
		{name: "short parameter name", mutate: func(v *VTSConfig) { v.Parameters[0].Name = "Abc" }, message: "4-32 ASCII"},
		{name: "parameter name punctuation", mutate: func(v *VTSConfig) { v.Parameters[0].Name = "Gift_Mood" }, message: "4-32 ASCII"},
		{name: "parameter name non ascii", mutate: func(v *VTSConfig) { v.Parameters[0].Name = "Gift表情参数" }, message: "4-32 ASCII"},
		{name: "duplicate parameter", mutate: func(v *VTSConfig) { v.Parameters = append(v.Parameters, v.Parameters[0]) }, message: "defined more than once"},
		{name: "parameter explanation too long", mutate: func(v *VTSConfig) { v.Parameters[0].Explanation = strings.Repeat("a", VTSExplanationMaxRunes+1) }, message: "explanation must be at most 255"},
		{name: "parameter min exceeds max", mutate: func(v *VTSConfig) { v.Parameters[0].Min = 2 }, message: "minimum must not exceed maximum"},
		{name: "parameter default outside range", mutate: func(v *VTSConfig) { v.Parameters[0].DefaultValue = 2 }, message: "default value must be between minimum and maximum"},
		{name: "parameter value too high", mutate: func(v *VTSConfig) { v.Parameters[0].Max = VTSValueLimit + 1 }, message: "values must be finite numbers"},
		{name: "parameter value not finite", mutate: func(v *VTSConfig) { v.Parameters[0].Min = math.NaN() }, message: "values must be finite numbers"},
		{name: "invalid action", mutate: func(v *VTSConfig) { v.Rules[0].Action = "dance" }, message: "action must be hotkey or parameter"},
		{name: "hotkey missing", mutate: func(v *VTSConfig) { v.Rules[0].HotkeyID = "" }, message: "must select an available hotkey"},
		{name: "hotkey too long", mutate: func(v *VTSConfig) { v.Rules[0].HotkeyID = strings.Repeat("h", VTSHotkeyIDMaxBytes+1) }, message: "must select an available hotkey"},
		{name: "parameter rule name invalid", mutate: func(v *VTSConfig) {
			v.Rules[0].Action = "parameter"
			v.Rules[0].ParameterName = "bad name"
		}, message: "must select a valid parameter name"},
		{name: "parameter rule value out of range", mutate: func(v *VTSConfig) {
			v.Rules[0].Action = "parameter"
			v.Rules[0].ParameterName = "FaceAngleX"
			v.Rules[0].Value = VTSValueLimit + 1
		}, message: "value must be a finite number"},
		{name: "reset timeout negative", mutate: func(v *VTSConfig) { v.Rules[0].ResetAfterMS = -1 }, message: "reset timeout must be between 0 and 3600000 ms"},
		{name: "reset timeout too long", mutate: func(v *VTSConfig) { v.Rules[0].ResetAfterMS = resetAfterMSMax + 1 }, message: "reset timeout must be between 0 and 3600000 ms"},
		{name: "parameter rule reset value out of range", mutate: func(v *VTSConfig) {
			v.Rules[0].Action = "parameter"
			v.Rules[0].ParameterName = "FaceAngleX"
			v.Rules[0].ResetValue = -VTSValueLimit - 1
		}, message: "reset value must be a finite number"},
		{name: "parameter rule reset value not finite", mutate: func(v *VTSConfig) {
			v.Rules[0].Action = "parameter"
			v.Rules[0].ParameterName = "FaceAngleX"
			v.Rules[0].ResetValue = math.Inf(1)
		}, message: "reset value must be a finite number"},
		{name: "negative amount", mutate: func(v *VTSConfig) { v.Rules[0].MinAmount = -1 }, message: "amount must not be negative"},
		{name: "amount order", mutate: func(v *VTSConfig) { v.Rules[0].MinAmount = 10; v.Rules[0].MaxAmount = 5 }, message: "minimum amount must not exceed maximum amount"},
		{name: "invalid platform", mutate: func(v *VTSConfig) { v.Rules[0].Platforms = []string{"invalid"} }, message: "invalid platform"},
		{name: "invalid kind", mutate: func(v *VTSConfig) { v.Rules[0].Kind = "unknown" }, message: "invalid message kind"},
		{name: "missing kind", mutate: func(v *VTSConfig) { v.Rules[0].Kind = "" }, message: "invalid message kind"},
		{name: "rule name too long", mutate: func(v *VTSConfig) {
			v.Rules[0].Name = strings.Repeat("n", RuleNameMaxRunes+1)
		}, message: "name must be at most 100 characters"},
		{name: "invalid regex", mutate: func(v *VTSConfig) { v.Rules[0].ContentRegex = "(" }, message: "invalid regular expression"},
		{name: "message without regex", mutate: func(v *VTSConfig) { v.Rules[0].Kind = "message"; v.Rules[0].ContentRegex = "" }, message: "chat messages require a regular expression"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := validVTSBase()
			test.mutate(&cfg.Consumers.VTS)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("Validate() error = %v, want it to contain %q", err, test.message)
			}
		})
	}
}

func TestVTSConfigHasNoRuleCountLimit(t *testing.T) {
	cfg := validVTSBase()
	cfg.Consumers.VTS.Rules = make([]VTSRule, 250)
	for i := range cfg.Consumers.VTS.Rules {
		cfg.Consumers.VTS.Rules[i] = VTSRule{
			ID: "rule", Name: "rule", Enabled: true, Platforms: []string{"bilibili"}, Kind: "gift",
			Action: "hotkey", HotkeyID: "hk-1",
		}
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("VTS rules should follow the other consumers without a rule count limit: %v", err)
	}
}

func TestVTSConfigParameterRuleValid(t *testing.T) {
	cfg := validVTSBase()
	cfg.Consumers.VTS.Rules[0] = VTSRule{
		ID: "vts-2", Name: "Gift value", Enabled: true, Platforms: []string{"bilibili", "kuaishou"}, Kind: "gift",
		Action: "parameter", ParameterName: "FaceAngleX", Value: -0.5,
		ResetAfterMS: resetAfterMSMax, ResetValue: 0.25,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid parameter rule was rejected: %v", err)
	}
}

func TestVTSConfigHotkeyRuleCanRetrigger(t *testing.T) {
	cfg := validVTSBase()
	cfg.Consumers.VTS.Rules[0].ResetAfterMS = resetAfterMSMax
	if err := cfg.Validate(); err != nil {
		t.Fatalf("hotkey rule with a reset delay was rejected: %v", err)
	}
}

func TestVTSHotkeyConfigRemainsJSONEncodable(t *testing.T) {
	// TOML supports non-finite numbers, but the config and diagnostics APIs do not.
	for _, field := range []string{"value = nan", "reset_value = +inf"} {
		t.Run(field, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			rule := "[[consumers.vts.rules]]\nid = 'wave'\naction = 'hotkey'\nhotkey_id = 'wave'\n" + field + "\n"
			if err := os.WriteFile(path, []byte(rule), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, _, err := Load(Overrides{ConfigPath: path})
			if err != nil {
				if !strings.Contains(err.Error(), "VTube Studio") {
					t.Fatalf("unexpected config load error: %v", err)
				}
				return
			}
			if _, err := json.Marshal(cfg); err != nil {
				t.Fatalf("accepted hotkey rule breaks the config API: %v", err)
			}
		})
	}
}

func vtsTestParamName(index int) string {
	digits := "000" + itoa(index)
	return "TestParam" + digits[len(digits)-3:]
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
