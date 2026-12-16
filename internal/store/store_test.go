package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestEnsureMappingCreatesAndReuses(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	in := MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift,
		SourceKey: "gift-1", Descriptor: "辣条", Item: "辣条", Language: "zh-Hans",
	}
	a, created, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("first mapping should be created")
	}
	if !strings.Contains(a.Name, "哔哩哔哩") || !strings.Contains(a.Name, "辣条") {
		t.Fatalf("unexpected generated name %q", a.Name)
	}
	if !validHexColor(a.Color) {
		t.Fatalf("invalid generated color %q", a.Color)
	}
	b, created, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if created || a.ID != b.ID {
		t.Fatalf("mapping should be reused: created=%v a=%s b=%s", created, a.ID, b.ID)
	}
}

func TestEnsureMappingReportsOnlyOneCreator(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	in := MappingInput{Platform: domain.PlatformDemo, Kind: domain.KindGift, SourceKey: "rose", Descriptor: "Rose"}
	// Pause the event's initial lookup at the optional seed callback. A catalog
	// refresh creates the same style before the event proceeds with its insert.
	lookup := make(chan struct{})
	resume := make(chan struct{})
	type result struct {
		style   domain.Mapping
		created bool
		err     error
	}
	event := make(chan result, 1)
	go func() {
		style, created, err := s.EnsureMapping(ctx, in, func() (domain.Mapping, bool) {
			close(lookup)
			select {
			case <-resume:
			case <-time.After(2 * time.Second): // Also allow a serialized implementation.
			}
			return domain.Mapping{}, false
		})
		event <- result{style, created, err}
	}()
	select {
	case <-lookup:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("event did not reach the initial lookup")
	}
	catalog, inserted, err := s.EnsureMapping(ctx, in, nil)
	close(resume)
	got := <-event
	if err != nil || got.err != nil || catalog.ID != got.style.ID {
		t.Fatalf("expected one shared style: catalog=%q (%v), event=%q (%v)", catalog.ID, err, got.style.ID, got.err)
	}
	if inserted == got.created {
		t.Fatalf("expected exactly one creator: catalog created=%v, event created=%v", inserted, got.created)
	}
}

func TestEnsureMappingUnknownIsPersisted(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	in := MappingInput{Platform: domain.PlatformKuaishou, Kind: domain.KindMembership, SourceKey: "fans-3", Language: "zh-Hans"}
	a, _, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.Name, "未知") {
		t.Fatalf("expected unknown fallback, got %q", a.Name)
	}
	b, _, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || a.Name != b.Name {
		t.Fatal("unknown mapping should remain stable")
	}
}

func TestUpdateAndList(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	m, _, err := s.EnsureMapping(ctx, MappingInput{Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "x", Descriptor: "小心心"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateMapping(ctx, m.ID, "我的礼物", "#FF00AA", "{user} 送出了 {item} ×{count}")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "我的礼物" || updated.Color != "#FF00AA" {
		t.Fatalf("unexpected updated row: %+v", updated)
	}
	if _, err := s.UpdateMapping(ctx, m.ID, "x", "red", "hello"); err == nil {
		t.Fatal("expected color validation error")
	}
	list, total, err := s.List(ctx, ListFilter{Platform: domain.PlatformBilibili})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != m.ID || list[0].Name != updated.Name || list[0].Color != updated.Color {
		t.Fatalf("expected the last valid update in the list, got total=%d rows=%+v", total, list)
	}
	if err := s.DeleteMapping(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMapping(ctx, m.ID); err == nil {
		t.Fatal("second delete should fail")
	}
}

func TestBatchUpdateAndDeleteMappings(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "batch-a", Descriptor: "礼物 A",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "batch-b", Descriptor: "礼物 B",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	name := "批量名称"
	updated, err := s.UpdateMappings(ctx, []string{first.ID, second.ID}, &name, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated != 2 {
		t.Fatalf("expected 2 updated rows, got %d", updated)
	}
	got, err := s.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != name || got.Color != first.Color || got.TextTemplate != first.TextTemplate {
		t.Fatalf("batch rename changed the wrong fields: %+v", got)
	}

	color := "#123456"
	if _, err := s.UpdateMappings(ctx, []string{first.ID, second.ID}, nil, &color); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetByID(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Color != color || got.Name != name {
		t.Fatalf("batch color update changed the wrong fields: %+v", got)
	}

	rollback := "回滚名称"
	if _, err := s.UpdateMappings(ctx, []string{first.ID, "missing"}, &rollback, nil); err == nil {
		t.Fatal("expected a missing id to fail the batch")
	}
	got, err = s.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != name {
		t.Fatalf("failed batch should roll back, name is %q", got.Name)
	}
	if _, err := s.UpdateMappings(ctx, []string{first.ID}, nil, nil); err == nil {
		t.Fatal("expected an empty update to fail")
	}
	if _, err := s.DeleteMappings(ctx, []string{first.ID, "missing"}); err == nil {
		t.Fatal("expected a missing id to fail the delete batch")
	}
	if _, err := s.GetByID(ctx, first.ID); err != nil {
		t.Fatalf("failed delete batch should roll back: %v", err)
	}

	deleted, err := s.DeleteMappings(ctx, []string{first.ID, second.ID})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 deleted rows, got %d", deleted)
	}
	if _, err := s.GetByID(ctx, first.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted mapping should be gone, got %v", err)
	}
}

func TestImportMappingsUpserts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	existing, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "import-a", Descriptor: "礼物 A",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "import-b", Descriptor: "礼物 B",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	kept, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformKuaishou, Kind: domain.KindGift, SourceKey: "import-kept", Descriptor: "保留",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, updated, err := s.ImportMappings(ctx, []domain.Mapping{
		{
			ID: existing.ID, Platform: existing.Platform, Kind: existing.Kind, SourceKey: existing.SourceKey,
			Name: "导入名称", Color: "#112233", TextTemplate: "导入模板",
		},
		{
			ID: "map_import_new", Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "import-new",
			Name: "新增样式", Color: "#445566", TextTemplate: "新增模板", AutoGenerated: true,
		},
		{
			ID: "map_import_other", Platform: other.Platform, Kind: other.Kind, SourceKey: other.SourceKey,
			Name: "同来源样式", Color: "#778899", TextTemplate: "同来源模板",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 || updated != 2 {
		t.Fatalf("expected 1 created and 2 updated, got %d and %d", created, updated)
	}
	got, err := s.GetByID(ctx, existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "导入名称" || got.Color != "#112233" || got.TextTemplate != "导入模板" || !got.AutoGenerated {
		t.Fatalf("existing style was not updated correctly: %+v", got)
	}
	got, err = s.GetByID(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "同来源样式" || got.TextTemplate != "同来源模板" {
		t.Fatalf("source-key match was not updated: %+v", got)
	}
	if _, err := s.GetByID(ctx, "map_import_other"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("source-key match should keep the existing id, got %v", err)
	}
	got, err = s.GetByID(ctx, "map_import_new")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "新增样式" || !got.AutoGenerated {
		t.Fatalf("new style was not inserted correctly: %+v", got)
	}
	got, err = s.GetByID(ctx, kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != kept.Name {
		t.Fatalf("style missing from the import should stay unchanged: %+v", got)
	}

	if _, _, err := s.ImportMappings(ctx, []domain.Mapping{
		{
			ID: existing.ID, Platform: existing.Platform, Kind: existing.Kind, SourceKey: existing.SourceKey,
			Name: "回滚名称", Color: "#000000", TextTemplate: "回滚模板",
		},
		{ID: "bad", Platform: "unknown", Kind: domain.KindGift, SourceKey: "bad", Name: "坏数据", Color: "#000000", TextTemplate: "坏数据"},
	}); err == nil {
		t.Fatal("expected an invalid imported style to fail the batch")
	}
	got, err = s.GetByID(ctx, existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "导入名称" {
		t.Fatalf("failed import should roll back, name is %q", got.Name)
	}
}

func TestSeedBuiltinIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	m := domain.Mapping{ID: "map_seed", Platform: "bilibili", Kind: domain.KindMembership, SourceKey: "guard:3", Name: "哔哩哔哩 · 身份 · 舰长", Color: "#FFC857", TextTemplate: "{user} 开通了舰长"}
	if err := s.SeedBuiltin(ctx, m); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedBuiltin(ctx, m); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByID(ctx, "map_seed")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Builtin {
		t.Fatal("seeded mapping should be marked builtin")
	}
}

func TestGiftCatalogPersistence(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	items := []domain.GiftItem{
		{Platform: domain.PlatformBilibili, SourceID: "1", Name: "辣条", Price: 0.1, Currency: "CNY", IconURL: "https://example.test/latiao.png"},
		{Platform: domain.PlatformBilibili, SourceID: "2", Name: "火箭", Price: 100, Currency: "CNY"},
	}
	if err := s.SaveGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	got, fetchedAt, err := s.GiftCatalog(ctx, domain.PlatformBilibili)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || fetchedAt.IsZero() {
		t.Fatalf("unexpected catalog: %#v at %v", got, fetchedAt)
	}
	needs, err := s.GiftCatalogNeedsRefresh(ctx, domain.PlatformBilibili, 24*time.Hour)
	if err != nil || !needs {
		t.Fatalf("catalog without gift mappings should need refresh: needs=%v err=%v", needs, err)
	}
	if _, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "1", Descriptor: "辣条",
	}, nil); err != nil {
		t.Fatal(err)
	}
	needs, err = s.GiftCatalogNeedsRefresh(ctx, domain.PlatformBilibili, 24*time.Hour)
	if err != nil || needs {
		t.Fatalf("fresh catalog with a gift mapping should not refresh: needs=%v err=%v", needs, err)
	}
	if err := s.InvalidateGiftCatalog(ctx, domain.PlatformBilibili); err != nil {
		t.Fatal(err)
	}
	needs, err = s.GiftCatalogNeedsRefresh(ctx, domain.PlatformBilibili, 24*time.Hour)
	if err != nil || !needs {
		t.Fatalf("invalidated catalog should need refresh: needs=%v err=%v", needs, err)
	}
}

func TestGiftCatalogKeepsRemovedGifts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	items := []domain.GiftItem{
		{Platform: domain.PlatformBilibili, SourceID: "1", Name: "常驻礼物"},
		{Platform: domain.PlatformBilibili, SourceID: "2", Name: "限时礼物"},
	}
	if err := s.SaveGiftCatalog(ctx, domain.PlatformBilibili, items); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveGiftCatalog(ctx, domain.PlatformBilibili, items[:1]); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.GiftCatalog(ctx, domain.PlatformBilibili)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("removed gift should be retained: %#v", got)
	}
}

func TestMappingsAllowDuplicateNames(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift,
		SourceKey: "gift-1", Descriptor: "相同礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift,
		SourceKey: "gift-2", Descriptor: "相同礼物",
	}, nil)
	if err != nil {
		t.Fatalf("duplicate display name should be allowed: %v", err)
	}
	if first.ID == second.ID || first.Name != second.Name {
		t.Fatalf("unexpected duplicate mappings: first=%+v second=%+v", first, second)
	}
}

func TestSchemaMetaRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first := metaValues(t, s)
	if got := first["schema_version"]; got != strconv.Itoa(schemaVersion) {
		t.Fatalf("unexpected schema_version %q", got)
	}
	for _, key := range []string{"created_at", "last_opened_at", "last_opened_version"} {
		if first[key] == "" {
			t.Fatalf("missing meta value %q: %#v", key, first)
		}
	}
	const previousOpen = "2000-01-01T00:00:00Z"
	if _, err := s.db.Exec(`UPDATE meta SET value = ? WHERE key = 'last_opened_at'`, previousOpen); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	second := metaValues(t, reopened)
	if second["schema_version"] != first["schema_version"] {
		t.Fatalf("schema_version changed: %q -> %q", first["schema_version"], second["schema_version"])
	}
	if second["created_at"] != first["created_at"] {
		t.Fatalf("created_at was rewritten: %q -> %q", first["created_at"], second["created_at"])
	}
	if second["last_opened_at"] == "" || second["last_opened_at"] == previousOpen {
		t.Fatal("last_opened_at was not refreshed")
	}
}

func metaValues(t *testing.T, s *Store) map[string]string {
	t.Helper()
	rows, err := s.db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			t.Fatal(err)
		}
		out[key] = value
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestOpenRejectsUnexpectedSchema checks that a table layout differing from the
// current build stops the startup.
func TestOpenRejectsUnexpectedSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = seed.Exec(`CREATE TABLE mappings (
		id TEXT PRIMARY KEY,
		platform TEXT NOT NULL,
		kind TEXT NOT NULL,
		source_key TEXT NOT NULL,
		name TEXT NOT NULL UNIQUE,
		color TEXT NOT NULL,
		text_template TEXT NOT NULL,
		builtin INTEGER NOT NULL DEFAULT 0,
		auto_generated INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "does not match this build") {
		t.Fatalf("expected the old layout to be refused, got %v", err)
	}
}

func TestOpenRejectsOtherSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE meta SET value = ? WHERE key = 'schema_version'`, strconv.Itoa(schemaVersion+1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "has schema version") {
		t.Fatalf("expected a version mismatch to be refused, got %v", err)
	}
}

func TestEnsureMappingUsesLanguageAtCreation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	in := MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift,
		SourceKey: "gift-language", Descriptor: "Rose", Item: "Rose", Language: "en",
	}
	m, created, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("first mapping should be created")
	}
	if m.Name != "Bilibili · Gift · Rose" {
		t.Fatalf("name should follow the creation language, got %q", m.Name)
	}
	if m.TextTemplate != "{user} sent Rose ×{count}" {
		t.Fatalf("template should follow the creation language, got %q", m.TextTemplate)
	}
	in.Language = "ja"
	again, created, err := s.EnsureMapping(ctx, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if created || again.Name != m.Name || again.TextTemplate != m.TextTemplate {
		t.Fatalf("existing mapping must keep its language: %+v -> %+v", m, again)
	}
}
