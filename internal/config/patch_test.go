package config

import (
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestPatchConfigMergesSelectedFieldsAndPreservesSecrets(t *testing.T) {
	current := Default()
	current.Middleware.HistorySize = 100
	current.Sources.Bilibili.Cookie = "bilibili-cookie"
	current.Sources.AcFun.Cookie = "acfun-cookie"
	current.Consumers.Webhook.Rules = []WebhookRule{{
		ID: "hook", Name: "hook", Kind: "gift", URL: "https://example.com/hook",
	}}

	patch := []byte(`{
		"middleware": {"history_size": 321},
		"sources": {
			"bilibili": {"cookie": "configured"},
			"acfun": {"cookie": ""},
			"youtube": {"target": "video-id", "api_key": "replacement-key"}
		},
		"consumers": {"webhook": {"rules": []}, "web": {"filters": {"bilibili": null}}}
	}`)
	next, err := PatchConfig(current, patch)
	if err != nil {
		t.Fatal(err)
	}
	if next.Middleware.HistorySize != 321 || next.Sources.YouTube.Target != "video-id" || next.Sources.YouTube.APIKey != "replacement-key" {
		t.Fatalf("patched fields were not applied: %+v", next)
	}
	if next.Sources.Bilibili.Cookie != "bilibili-cookie" {
		t.Fatalf("configured marker replaced the stored cookie: %q", next.Sources.Bilibili.Cookie)
	}
	if next.Sources.AcFun.Cookie != "" {
		t.Fatalf("empty cookie patch did not clear the credential: %q", next.Sources.AcFun.Cookie)
	}
	if len(next.Consumers.Webhook.Rules) != 0 {
		t.Fatalf("array patch did not replace the rule list: %+v", next.Consumers.Webhook.Rules)
	}
	if _, ok := next.Consumers.Web.Filters["bilibili"]; ok {
		t.Fatal("null object member did not remove the map entry")
	}
	if current.Middleware.HistorySize != 100 || current.Sources.AcFun.Cookie != "acfun-cookie" {
		t.Fatal("PatchConfig changed the current configuration")
	}
}

func TestPatchConfigDeletionsSurviveRestart(t *testing.T) {
	path := isolatedConfigPath(t)
	current := Default()
	current.App.Language = "en"
	current.Consumers.Web.Filters[domain.PlatformBilibili][string(domain.KindInteraction)] = true
	next, err := PatchConfig(current, []byte(`{"consumers":{
		"web":{"filters":{"bilibili":{"interaction":null}}},
		"webhook":{"rules":null}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, next); err != nil {
		t.Fatal(err)
	}
	reloaded, _, err := Load(Overrides{ConfigPath: path})
	if err != nil {
		t.Fatal(err)
	}
	allowsInteractions := next.FiltersFor(domain.PlatformBilibili, domain.KindInteraction)
	if got := reloaded.FiltersFor(domain.PlatformBilibili, domain.KindInteraction); got != allowsInteractions {
		t.Errorf("deleting the interaction filter allowed interactions before restart: %t, after restart: %t", allowsInteractions, got)
	}
	if got, want := len(reloaded.Consumers.Webhook.Rules), len(next.Consumers.Webhook.Rules); got != want {
		t.Errorf("deleting webhook rules left %d rules before restart, %d after restart", want, got)
	}
}

func TestPatchConfigRejectsTrailingData(t *testing.T) {
	if _, err := PatchConfig(Default(), []byte(`{"middleware":{"history_size":321}} {}`)); err == nil {
		t.Fatal("PatchConfig accepted a second JSON document")
	}
}

func TestPatchConfigRejectsUnknownFieldsAndWrongTypes(t *testing.T) {
	current := Default()
	for _, test := range []struct {
		name  string
		patch string
		want  string
	}{
		{"unknown null field", `{"middleware":{"unknown":null}}`, "unknown field \"unknown\""},
		{"wrong type", `{"sources":{"youtube":{"api_key":42}}}`, "api_key"},
		{"root is not object", `null`, "must be a JSON object"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := PatchConfig(current, []byte(test.patch))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("PatchConfig error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}
