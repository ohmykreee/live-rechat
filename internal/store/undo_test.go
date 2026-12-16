package store

import (
	"context"
	"errors"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestRevertUpdateRestoresPreviousRow(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	original, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-update", Descriptor: "礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	updated, change, err := s.UpdateMappingWithChange(ctx, original.ID, "新名称", "#112233", "新模板")
	if err != nil {
		t.Fatal(err)
	}
	if change.Kind != ChangeUpdate || len(change.Before) != 1 || len(change.After) != 1 {
		t.Fatalf("unexpected change: %+v", change)
	}
	if err := s.Revert(ctx, change); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != original.Name || got.Color != original.Color || got.TextTemplate != original.TextTemplate {
		t.Fatalf("update was not reverted: %+v", got)
	}
	if !got.UpdatedAt.Equal(original.UpdatedAt) {
		t.Fatalf("updated_at was not restored: before %s after %s", original.UpdatedAt, got.UpdatedAt)
	}
	if updated.Name == got.Name {
		t.Fatal("test did not change the name")
	}
}

func TestRevertDeleteRestoresRow(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	original, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformKuaishou, Kind: domain.KindGift, SourceKey: "undo-delete", Descriptor: "礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	change, err := s.DeleteMappingWithChange(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetByID(ctx, original.ID); !IsNotFound(err) {
		t.Fatalf("deleted row should be missing, got %v", err)
	}
	if err := s.Revert(ctx, change); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != original.Name || got.SourceKey != original.SourceKey || !got.UpdatedAt.Equal(original.UpdatedAt) {
		t.Fatalf("delete was not reverted: %+v", got)
	}
}

func TestRevertImportRestoresUpdatesAndRemovesCreatedRows(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	existing, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-import-a", Descriptor: "礼物 A",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, change, err := s.ImportMappingsWithChange(ctx, []domain.Mapping{
		{
			ID: existing.ID, Platform: existing.Platform, Kind: existing.Kind, SourceKey: existing.SourceKey,
			Name: "导入名称", Color: "#123456", TextTemplate: "导入模板",
		},
		{
			ID: "map_undo_import_new", Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-import-b",
			Name: "新增样式", Color: "#654321", TextTemplate: "新增模板",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if change.Kind != ChangeImport || len(change.Before) != 1 || len(change.Created) != 1 {
		t.Fatalf("unexpected change: %+v", change)
	}
	if err := s.Revert(ctx, change); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByID(ctx, existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != existing.Name || got.TextTemplate != existing.TextTemplate {
		t.Fatalf("imported update was not reverted: %+v", got)
	}
	if _, err := s.GetByID(ctx, "map_undo_import_new"); !IsNotFound(err) {
		t.Fatalf("imported row should be removed, got %v", err)
	}
}

func TestRevertImportKeepsWholeBatchWhenNewStyleWasEdited(t *testing.T) {
	s := newTestStore(t)
	ctx := t.Context()
	existing, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "existing", Descriptor: "Rose",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	existing.Name = "Imported rose"
	added := domain.Mapping{
		ID: "new", Platform: existing.Platform, Kind: existing.Kind, SourceKey: "new",
		Name: "Star", Color: "#112233", TextTemplate: "{user} sent a star",
	}
	_, _, change, err := s.ImportMappingsWithChange(ctx, []domain.Mapping{existing, added})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := s.UpdateMapping(ctx, added.ID, "Edited star", added.Color, added.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(ctx, change); !errors.Is(err, ErrUndoConflict) {
		t.Fatalf("expected an import conflict, got %v", err)
	}
	for _, want := range []domain.Mapping{existing, edited} {
		if got, err := s.GetByID(ctx, want.ID); err != nil || got.Name != want.Name {
			t.Errorf("style %q after conflict = %q, %v; want %q", want.ID, got.Name, err, want.Name)
		}
	}
}

func TestRevertAbortsWhenRowChangedAfterWrite(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-conflict-a", Descriptor: "礼物 A",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-conflict-b", Descriptor: "礼物 B",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	name := "批量名称"
	_, change, err := s.UpdateMappingsWithChange(ctx, []string{first.ID, second.ID}, &name, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an out-of-band write after the batch. Undo must abort as a
	// whole, not restore the first row and overwrite the second.
	if _, err := s.db.ExecContext(ctx, "UPDATE mappings SET name = '外部修改' WHERE id = ?", second.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(ctx, change); !errors.Is(err, ErrUndoConflict) {
		t.Fatalf("expected undo conflict, got %v", err)
	}
	got, err := s.GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != name {
		t.Fatalf("failed undo must roll back earlier rows, got %q", got.Name)
	}
	got, err = s.GetByID(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "外部修改" {
		t.Fatalf("failed undo must keep newer data, got %q", got.Name)
	}
}

func TestRevertDeleteRefusesToOverwriteRecreatedMapping(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	original, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-recreated", Descriptor: "礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	change, err := s.DeleteMappingWithChange(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	recreated, _, err := s.EnsureMapping(ctx, MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: "undo-recreated", Descriptor: "Renamed gift",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(ctx, change); !errors.Is(err, ErrUndoConflict) {
		t.Fatalf("expected undo conflict, got %v", err)
	}
	got, err := s.GetByID(ctx, recreated.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != recreated.Name {
		t.Fatalf("recreated mapping was overwritten: %+v", got)
	}
}
