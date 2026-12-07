package pipeline

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
	"github.com/ohmykreee/live-rechat/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	repo, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

func TestBuiltinTranslationsCoverEveryLanguage(t *testing.T) {
	for _, language := range i18n.Languages {
		for _, entry := range builtinEntries {
			name, template := i18n.Builtin(language, entry.platform, string(entry.kind), entry.key)
			if strings.HasPrefix(name, "builtin.") || strings.TrimSpace(name) == "" {
				t.Errorf("missing builtin name for %s in %s", entry.id, language)
			}
			if strings.HasPrefix(template, "builtin.") || strings.TrimSpace(template) == "" {
				t.Errorf("missing builtin template for %s in %s", entry.id, language)
			}
		}
	}
}

func TestSeedBuiltinsKeepsExistingLanguage(t *testing.T) {
	repo := newTestStore(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	if err := SeedBuiltins(ctx, repo, logger, i18n.LangEnglish); err != nil {
		t.Fatal(err)
	}
	first, err := repo.GetByID(ctx, "seed_bili_message")
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "Bilibili · Chat" {
		t.Fatalf("builtin should use the language at creation, got %q", first.Name)
	}
	if err := SeedBuiltins(ctx, repo, logger, i18n.LangJapanese); err != nil {
		t.Fatal(err)
	}
	second, err := repo.GetByID(ctx, "seed_bili_message")
	if err != nil {
		t.Fatal(err)
	}
	if second.Name != first.Name || second.TextTemplate != first.TextTemplate {
		t.Fatalf("existing builtin must not change with the language: %q -> %q", first.Name, second.Name)
	}
}

func TestMappingLanguageChangesOnlyNewMappings(t *testing.T) {
	engine, _ := newTestEngine(t)
	first, ok := engine.resolveMapping(domain.Event{
		Platform: domain.PlatformBilibili,
		Kind:     domain.KindGift,
		SourceID: "gift-a",
		Item:     "Rose",
	})
	if !ok {
		t.Fatal("gift mapping should resolve")
	}
	if !strings.Contains(first.Name, "哔哩哔哩") {
		t.Fatalf("first mapping should use the startup language, got %q", first.Name)
	}
	engine.SetConfig(15*time.Millisecond, 100, i18n.LangEnglish)
	again, ok := engine.resolveMapping(domain.Event{
		Platform: domain.PlatformBilibili,
		Kind:     domain.KindGift,
		SourceID: "gift-a",
		Item:     "Rose",
	})
	if !ok {
		t.Fatal("existing gift mapping should resolve")
	}
	if again.Name != first.Name || again.TextTemplate != first.TextTemplate {
		t.Fatalf("existing mapping changed with the language: %+v -> %+v", first, again)
	}
	created, ok := engine.resolveMapping(domain.Event{
		Platform: domain.PlatformBilibili,
		Kind:     domain.KindGift,
		SourceID: "gift-b",
		Item:     "Rose",
	})
	if !ok {
		t.Fatal("new gift mapping should resolve")
	}
	if !strings.Contains(created.Name, "Bilibili") || !strings.Contains(created.Name, "Rose") {
		t.Fatalf("new mapping should use the current language, got %q", created.Name)
	}
	if created.TextTemplate != "{user} sent Rose ×{count}" {
		t.Fatalf("new mapping should use the English template, got %q", created.TextTemplate)
	}
}
