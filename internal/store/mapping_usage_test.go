package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestOpenMigratesSchemaV1ToV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV1); err != nil {
		t.Fatal(err)
	}
	now := formatTime(time.Now().UTC())
	if _, err := raw.Exec(`INSERT INTO meta (key, value) VALUES ('schema_version', '1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`
		INSERT INTO mappings (id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at)
		VALUES ('map_v1', 'bilibili', 'gift', 'gift-v1', 'Old gift', '#7DCBFF', '{user} {item}', 0, 1, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(path)
	if err != nil {
		t.Fatalf("open and migrate schema v1: %v", err)
	}
	defer store.Close()
	meta := metaValues(t, store)
	if meta["schema_version"] != strconv.Itoa(schemaVersion) || schemaVersion != 2 {
		t.Fatalf("schema_version = %q, want %d", meta["schema_version"], schemaVersion)
	}
	old, err := store.GetByID(context.Background(), "map_v1")
	if err != nil || old.Name != "Old gift" {
		t.Fatalf("migrated mapping = %+v, %v", old, err)
	}
	if err := store.RecordMappingUsage(context.Background(), []MappingUsage{{MappingID: old.ID, LastUsedMS: 100, UseCount: 1}}); err != nil {
		t.Fatalf("usage table missing after migration: %v", err)
	}
	hot, err := store.HotMappings(context.Background(), 10)
	if err != nil || len(hot) != 1 || hot[0].ID != old.ID {
		t.Fatalf("hot mappings after migration = %+v, %v", hot, err)
	}
}

func TestOpenRollsBackMigrationOnConflictingUsageTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	// V1 allows extra tables. This one supports the hot index but lacks the
	// primary key required by the usage upsert.
	if _, err := raw.Exec(schemaV1 + `
		INSERT INTO meta (key, value) VALUES ('schema_version', '1');
		CREATE TABLE mapping_usage (mapping_id TEXT, last_used_ms INTEGER, use_count INTEGER);`); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("opened a database with an incompatible usage table")
	} else if !strings.Contains(err.Error(), "mapping_usage") {
		t.Fatalf("unexpected migration error: %v", err)
	}
	var version string
	if err := raw.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "1" {
		t.Errorf("failed migration changed schema version to %q, want 1", version)
	}
	var indexes int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_mapping_usage_hot'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 0 {
		t.Error("failed migration left the hot index behind")
	}
}

func TestOpenRejectsExplicitlyEmptySchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty-version.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(schemaV1 + `INSERT INTO meta (key, value) VALUES ('schema_version', '')`); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("an explicitly empty schema version was treated as a missing version record")
	} else if !strings.Contains(err.Error(), "schema version") {
		t.Fatalf("unexpected version error: %v", err)
	}
}

func TestHotMappingsOrdersAndAccumulatesUsage(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	first, _, err := store.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "hot-a", Descriptor: "A",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := store.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "hot-b", Descriptor: "B",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	third, _, err := store.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "hot-c", Descriptor: "C",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordMappingUsage(ctx, []MappingUsage{
		{MappingID: first.ID, LastUsedMS: 1000, UseCount: 2},
		{MappingID: second.ID, LastUsedMS: 2000, UseCount: 5},
		{MappingID: third.ID, LastUsedMS: 3000, UseCount: 1},
		{MappingID: "missing", LastUsedMS: 9000, UseCount: 99},
	}); err != nil {
		t.Fatal(err)
	}
	hot, err := store.HotMappings(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != 3 || hot[0].ID != second.ID || hot[1].ID != first.ID || hot[2].ID != third.ID {
		t.Fatalf("hot order = %+v", hot)
	}

	if err := store.RecordMappingUsage(ctx, []MappingUsage{
		{MappingID: first.ID, LastUsedMS: 4000, UseCount: 4},
		{MappingID: second.ID, LastUsedMS: 1500, UseCount: 0},
	}); err != nil {
		t.Fatal(err)
	}
	hot, err = store.HotMappings(ctx, 1)
	if err != nil || len(hot) != 1 || hot[0].ID != first.ID {
		t.Fatalf("hot limit/accumulation = %+v, %v", hot, err)
	}
	var lastUsed, useCount int64
	if err := store.db.QueryRow(`SELECT last_used_ms, use_count FROM mapping_usage WHERE mapping_id = ?`, first.ID).Scan(&lastUsed, &useCount); err != nil {
		t.Fatal(err)
	}
	if lastUsed != 4000 || useCount != 6 {
		t.Fatalf("accumulated usage = (%d, %d), want (4000, 6)", lastUsed, useCount)
	}
	if err := store.db.QueryRow(`SELECT last_used_ms FROM mapping_usage WHERE mapping_id = ?`, second.ID).Scan(&lastUsed); err != nil {
		t.Fatal(err)
	}
	if lastUsed != 2000 {
		t.Fatalf("older timestamp must not replace newer one: %d", lastUsed)
	}

	if err := store.DeleteMapping(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM mapping_usage WHERE mapping_id = ?`, first.ID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("deleted mapping left %d usage rows", remaining)
	}
}

func TestHotMappingsDoNotTransferLateUsageToReusedID(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	old, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "old", Descriptor: "Rose",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A batch taken before deletion reaches the database after the delete commits.
	batch := []MappingUsage{{MappingID: old.ID, LastUsedMS: 100, UseCount: 20}}
	if err := s.DeleteMapping(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordMappingUsage(ctx, batch); err != nil {
		t.Fatal(err)
	}
	replacement := domain.Mapping{
		ID: old.ID, Platform: old.Platform, Kind: old.Kind, SourceKey: "new",
		Name: "Star", Color: "#112233", TextTemplate: "{user} sent a star",
	}
	if created, _, err := s.ImportMappings(ctx, []domain.Mapping{replacement}); err != nil || created != 1 {
		t.Fatalf("import replacement: created %d, error %v", created, err)
	}
	hot, err := s.HotMappings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != 0 {
		t.Fatalf("unused source %q inherited usage from %q", hot[0].SourceKey, old.SourceKey)
	}
}

func TestRevertDeleteRestoresMappingUsage(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	mapping, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "hot", Descriptor: "Rose",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordMappingUsage(ctx, []MappingUsage{{MappingID: mapping.ID, LastUsedMS: 100, UseCount: 20}}); err != nil {
		t.Fatal(err)
	}
	change, err := s.DeleteMappingWithChange(ctx, mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(ctx, change); err != nil {
		t.Fatal(err)
	}
	hot, err := s.HotMappings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != 1 || hot[0].ID != mapping.ID {
		t.Fatalf("undo did not restore hot mapping %q: got %+v", mapping.ID, hot)
	}
}

func TestHotMappingsQueryUsesUsageIndex(t *testing.T) {
	store := newTestStore(t)
	rows, err := store.db.Query(`
		EXPLAIN QUERY PLAN
		SELECT m.id, m.platform, m.kind, m.source_key, m.name, m.color, m.text_template,
		       m.builtin, m.auto_generated, m.created_at, m.updated_at
		FROM mapping_usage AS u
		JOIN mappings AS m ON m.id = u.mapping_id
		ORDER BY u.use_count DESC, u.last_used_ms DESC, u.mapping_id ASC
		LIMIT ?`, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "idx_mapping_usage_hot") {
		t.Fatalf("hot mapping query does not use the usage index: %v", plan)
	}
}
