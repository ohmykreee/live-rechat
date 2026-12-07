package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

func newUndoTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "undo.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func seedUndoMapping(t *testing.T, s *store.Store, key string) domain.Mapping {
	t.Helper()
	mapping, _, err := s.EnsureMapping(context.Background(), store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: key, Descriptor: "礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return mapping
}

func TestUndoLatestOnly(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "latest")
	first, token1, err := m.updateMapping(ctx, original.ID, "第一次", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if token1 == nil || token1.ExpiresInMS != int(undoWindow/time.Millisecond) {
		t.Fatalf("unexpected undotoken: %+v", token1)
	}
	second, token2, err := m.updateMapping(ctx, original.ID, "第二次", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if second.Name != "第二次" || first.Name != "第一次" {
		t.Fatalf("unexpected update results: %+v / %+v", first, second)
	}
	if _, err := m.undo(ctx, token1.Token); !errors.Is(err, ErrUndoSuperseded) {
		t.Fatalf("older token must be rejected, got %v", err)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "第二次" {
		t.Fatalf("rejected undo must not change data, got %q", got.Name)
	}
	if _, err := m.undo(ctx, token2.Token); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "第一次" {
		t.Fatalf("undo should restore the state before the newest write, got %q", got.Name)
	}
	if _, err := m.undo(ctx, token2.Token); !errors.Is(err, ErrUndoUnavailable) {
		t.Fatalf("second undo must be rejected, got %v", err)
	}
}

func TestFailedWriteKeepsPreviousUndo(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "failed")
	_, token, err := m.updateMapping(ctx, original.ID, "成功", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.updateMapping(ctx, original.ID, "坏颜色", "red", original.TextTemplate); err == nil {
		t.Fatal("expected color validation to fail")
	}
	if _, err := m.undo(ctx, token.Token); err != nil {
		t.Fatalf("failed write must not replace the previous undo: %v", err)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != original.Name {
		t.Fatalf("undo after a failed write restored %q", got.Name)
	}
}

func TestUndoExpires(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	now := time.Now()
	m.now = func() time.Time { return now }
	original := seedUndoMapping(t, s, "expired")
	_, token, err := m.updateMapping(ctx, original.ID, "新名称", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(undoWindow + time.Second)
	if _, err := m.undo(ctx, token.Token); !errors.Is(err, ErrUndoExpired) {
		t.Fatalf("expected an expired undo, got %v", err)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "新名称" {
		t.Fatalf("expired undo must keep the committed change, got %q", got.Name)
	}
}

func TestEmptyImportKeepsPreviousUndo(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "empty-import")
	_, token, err := m.updateMapping(ctx, original.ID, "新名称", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	created, updated, emptyToken, err := m.importMappings(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if created != 0 || updated != 0 || emptyToken != nil {
		t.Fatalf("empty import should not publish undo: %d/%d/%+v", created, updated, emptyToken)
	}
	if _, err := m.undo(ctx, token.Token); err != nil {
		t.Fatalf("empty import replaced the previous undo: %v", err)
	}
}

func TestConcurrentUndoRevertsExactlyOnce(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "concurrent-undo")
	_, token, err := m.updateMapping(ctx, original.ID, "新名称", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 16
	start := make(chan struct{})
	results := make(chan error, workers)
	for index := 0; index < workers; index++ {
		go func() {
			<-start
			_, err := m.undo(ctx, token.Token)
			results <- err
		}()
	}
	close(start)
	successes := 0
	unavailable := 0
	for index := 0; index < workers; index++ {
		err := <-results
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrUndoUnavailable):
			unavailable++
		default:
			t.Fatalf("unexpected undo result: %v", err)
		}
	}
	if successes != 1 || unavailable != workers-1 {
		t.Fatalf("expected one success and %d unavailable results, got %d and %d", workers-1, successes, unavailable)
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != original.Name {
		t.Fatalf("concurrent undos should restore exactly once, got %q", got.Name)
	}
}

func TestStaleUndoRacingNewerWriteCannotRevertIt(t *testing.T) {
	s, _ := newUndoTestStore(t)
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "stale-race")
	_, staleToken, err := m.updateMapping(ctx, original.ID, "第一个人", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	var newerToken *UndoToken
	var newerErr error
	go func() {
		defer wg.Done()
		_, newerToken, newerErr = m.updateMapping(ctx, original.ID, "第二个人", original.Color, original.TextTemplate)
	}()
	go func() {
		defer wg.Done()
		_, _ = m.undo(ctx, staleToken.Token)
	}()
	wg.Wait()
	if newerErr != nil {
		t.Fatal(newerErr)
	}
	if newerToken == nil {
		t.Fatal("newer write should publish an undo token")
	}
	got, err := s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "第二个人" {
		t.Fatalf("stale undo must never revert the newer write, got %q", got.Name)
	}
	if _, err := m.undo(ctx, newerToken.Token); err != nil {
		t.Fatalf("newer token should still undo its own write: %v", err)
	}
	got, err = s.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The stale undo may have run before the newer write committed, in which
	// case the newer write replaced the original row; otherwise it ran after
	// and was rejected, so its before-image was the first write. Both orders
	// are valid, but the newer undo must restore exactly one of those states.
	if got.Name != "第一个人" && got.Name != original.Name {
		t.Fatalf("newer undo restored an unexpected state: %q", got.Name)
	}
}

func TestCommittedChangeSurvivesProcessLossDuringUndoWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crash.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	m := newUndoManager(s, undoWindow, nil)
	ctx := context.Background()
	original := seedUndoMapping(t, s, "crash")
	_, token, err := m.updateMapping(ctx, original.ID, "已提交", original.Color, original.TextTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if token == nil {
		t.Fatal("write should publish an undo token")
	}
	// Simulate the process being killed inside the five-second window: the
	// undo slot is memory only and disappears, but the write was committed.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "已提交" {
		t.Fatalf("committed change was lost across restart: %q", got.Name)
	}
}
