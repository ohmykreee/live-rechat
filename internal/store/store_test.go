package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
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
		SourceKey: "gift-1", Descriptor: "辣条", Item: "辣条",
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

func TestEnsureMappingUnknownIsPersisted(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	in := MappingInput{Platform: domain.PlatformKuaishou, Kind: domain.KindMembership, SourceKey: "fans-3"}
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
	if total != 1 || len(list) != 1 {
		t.Fatalf("unexpected list result total=%d len=%d", total, len(list))
	}
	if err := s.DeleteMapping(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMapping(ctx, m.ID); err == nil {
		t.Fatal("second delete should fail")
	}
	_ = errors.Is(sqlErrNoRowsForTest(), errors.New("x"))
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

func sqlErrNoRowsForTest() error { return nil }

func TestGiftCatalogPersistence(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	items := []domain.GiftItem{
		{Platform: domain.PlatformBilibili, SourceID: "gift:1", Name: "辣条", Price: 0.1, Currency: "CNY", IconURL: "https://example.test/latiao.png"},
		{Platform: domain.PlatformBilibili, SourceID: "gift:2", Name: "火箭", Price: 100, Currency: "CNY"},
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
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "gift:1", Descriptor: "辣条",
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
		{Platform: domain.PlatformBilibili, SourceID: "gift:1", Name: "常驻礼物"},
		{Platform: domain.PlatformBilibili, SourceID: "gift:2", Name: "限时礼物"},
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

func TestOldUniqueNameSchemaIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE mappings (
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
	_ = db.Close()
	_, err = Open(path)
	if err == nil || !strings.Contains(err.Error(), "旧开发数据库") {
		t.Fatalf("expected old database rejection, got %v", err)
	}
}
