package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/config"
	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestRestartSourceAcceptsEveryDocumentedPlatform(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, id := range []string{"bilibili", "kuaishou", "acfun", "youtube", "twitch", "demo"} {
		t.Run(id, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodPost, ts.URL+"/api/sources/"+id+"/restart", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("restart %s: status=%d body=%s", id, response.StatusCode, body)
			}
			var status struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(body, &status); err != nil {
				t.Fatalf("decode restart status: %v; body=%s", err, body)
			}
			if status.ID != id {
				t.Fatalf("restart response id = %q, want %q", status.ID, id)
			}
		})
	}
}

func TestMappingListLimitOutsideRangeFallsBackToDefault(t *testing.T) {
	ts, _ := newTestServer(t)
	var page struct {
		Limit int              `json:"limit"`
		Items []domain.Mapping `json:"items"`
		Total int              `json:"total"`
	}
	getJSON(t, ts.URL+"/api/mappings?limit=501", &page)
	if page.Limit != 100 {
		t.Fatalf("out-of-range limit was reported as %d, want the default 100", page.Limit)
	}
	if len(page.Items) > 100 {
		t.Fatalf("out-of-range limit returned %d items", len(page.Items))
	}
}

func TestConfigUpdateRejectsMoreThanMaxRulesPerConsumer(t *testing.T) {
	ts, application := newTestServer(t)
	initialRules := len(application.Config().Consumers.Webhook.Rules)
	rule := config.WebhookRule{
		ID: "webhook-rule", Name: "webhook", Enabled: true,
		Platforms: []string{"bilibili"}, Kind: "gift",
		URL: "https://example.com/hook",
	}
	buildConfig := func(count int) config.Config {
		cfg := application.Config()
		rules := make([]config.WebhookRule, count)
		for i := range rules {
			rules[i] = rule
		}
		cfg.Consumers.Webhook.Rules = rules
		return cfg
	}
	appendConfig := func(extra int) config.Config {
		cfg := application.Config()
		for i := 0; i < extra; i++ {
			cfg.Consumers.Webhook.Rules = append(cfg.Consumers.Webhook.Rules, rule)
		}
		return cfg
	}
	putConfig := func(cfg config.Config) (int, string, string) {
		raw, err := json.Marshal(map[string]config.Config{"config": cfg})
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPut, ts.URL+"/api/config", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var payload struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, payload.Error.Code, payload.Error.Message
	}
	wantMessage := "at most 500 rules"

	status, code, message := putConfig(buildConfig(config.MaxRulesPerConsumer + 1))
	if status != http.StatusBadRequest || code != "invalid_config" || !strings.Contains(message, wantMessage) {
		t.Fatalf("one-shot over-limit update returned status=%d code=%q message=%q", status, code, message)
	}
	if got := len(application.Config().Consumers.Webhook.Rules); got != initialRules {
		t.Fatalf("rejected over-limit update changed saved rules to %d", got)
	}

	status, code, message = putConfig(buildConfig(400))
	if status != http.StatusOK {
		t.Fatalf("400-rule update returned status=%d code=%q message=%q", status, code, message)
	}
	if got := len(application.Config().Consumers.Webhook.Rules); got != 400 {
		t.Fatalf("saved rule count = %d, want 400", got)
	}

	status, code, message = putConfig(appendConfig(101))
	if status != http.StatusBadRequest || code != "invalid_config" || !strings.Contains(message, wantMessage) {
		t.Fatalf("400 existing plus 101 rules returned status=%d code=%q message=%q", status, code, message)
	}
	if got := len(application.Config().Consumers.Webhook.Rules); got != 400 {
		t.Fatalf("rejected 400 plus 101 update changed saved rules to %d", got)
	}

	status, code, message = putConfig(appendConfig(100))
	if status != http.StatusOK {
		t.Fatalf("400 existing plus 100 rules returned status=%d code=%q message=%q", status, code, message)
	}
	if got := len(application.Config().Consumers.Webhook.Rules); got != config.MaxRulesPerConsumer {
		t.Fatalf("saved rule count = %d, want %d", got, config.MaxRulesPerConsumer)
	}

	status, code, message = putConfig(appendConfig(1))
	if status != http.StatusBadRequest || code != "invalid_config" || !strings.Contains(message, wantMessage) {
		t.Fatalf("existing-limit update returned status=%d code=%q message=%q", status, code, message)
	}
	if got := len(application.Config().Consumers.Webhook.Rules); got != config.MaxRulesPerConsumer {
		t.Fatalf("rejected update changed saved rules to %d", got)
	}
}
