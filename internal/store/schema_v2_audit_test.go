package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestOpenRejectsWrongHotIndexDuringMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV1 + `
		INSERT INTO meta (key, value) VALUES ('schema_version', '1');` + mappingUsageSchema + `
		DROP INDEX idx_mapping_usage_hot;
		CREATE INDEX idx_mapping_usage_hot ON mapping_usage(mapping_id);`); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("opened a database with an incompatible hot index")
	} else if !strings.Contains(err.Error(), "idx_mapping_usage_hot") {
		t.Fatalf("unexpected migration error: %v", err)
	}
	var version string
	if err := raw.QueryRow(`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != "1" {
		t.Errorf("failed migration changed schema version to %q, want 1", version)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRejectsWrongHotIndexInCurrentSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`
		DROP INDEX idx_mapping_usage_hot;
		CREATE INDEX idx_mapping_usage_hot ON mapping_usage(mapping_id);`); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("opened a database with an incompatible hot index")
	} else if !strings.Contains(err.Error(), "idx_mapping_usage_hot") {
		t.Fatalf("unexpected schema error: %v", err)
	}
}

func TestOpenRecreatesMissingHotIndexInCurrentSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`DROP INDEX idx_mapping_usage_hot`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatalf("open database with a missing hot index: %v", err)
	}
	defer s.Close()
	var indexes int
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'index' AND name = 'idx_mapping_usage_hot'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Fatalf("hot index count after reopen = %d, want 1", indexes)
	}
}

func TestOpenMigratesV1WithoutVersionEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	now := formatTime(time.Now().UTC())
	if _, err := raw.Exec(schemaV1); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`
		INSERT INTO mappings (id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at)
		VALUES ('legacy-map', 'bilibili', 'gift', 'legacy-gift', 'Legacy gift', '#7DCBFF', '{user} {item}', 0, 1, ?, ?)`,
		now, now); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	defer s.Close()
	meta := metaValues(t, s)
	if meta["schema_version"] != "2" {
		t.Fatalf("migrated legacy schema_version = %q, want 2", meta["schema_version"])
	}
	old, err := s.GetByID(t.Context(), "legacy-map")
	if err != nil || old.SourceKey != "legacy-gift" {
		t.Fatalf("legacy mapping = %+v, %v", old, err)
	}
}

func TestImportReusedIDClearsOrphanedUsage(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	old, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "old", Descriptor: "Rose",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMapping(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`
		INSERT INTO mapping_usage (mapping_id, last_used_ms, use_count)
		VALUES (?, 100, 20)`, old.ID); err != nil {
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
		t.Fatalf("reused id inherited orphaned usage: %+v", hot)
	}
}

func TestRevertBatchDeleteRestoresAllUsage(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	var ids []string
	for _, source := range []string{"batch-a", "batch-b"} {
		mapping, _, err := s.EnsureMapping(ctx, MappingInput{
			Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: source, Descriptor: source,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, mapping.ID)
		if err := s.RecordMappingUsage(ctx, []MappingUsage{
			{MappingID: mapping.ID, LastUsedMS: 100, UseCount: 20},
		}); err != nil {
			t.Fatal(err)
		}
	}
	deleted, change, err := s.DeleteMappingsWithChange(ctx, ids)
	if err != nil || deleted != len(ids) {
		t.Fatalf("delete mappings: deleted %d, error %v", deleted, err)
	}
	if err := s.Revert(ctx, change); err != nil {
		t.Fatal(err)
	}
	hot, err := s.HotMappings(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != len(ids) {
		t.Fatalf("restored hot mappings = %d, want %d", len(hot), len(ids))
	}
}
