package source

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

type demoRun func(context.Context, Runtime) error

func (demoRun) ID() string       { return domain.PlatformDemo }
func (demoRun) Platform() string { return domain.PlatformDemo }
func (demoRun) Method() string   { return "demo" }
func (run demoRun) Run(ctx context.Context, rt Runtime) error {
	return run(ctx, rt)
}

func TestSourceReplacementIgnoresOldCallbacks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Replace a source while its last event is being handed to the engine.
		resume := make(chan struct{})
		var saved string
		m := NewManager(func(domain.Event) {
			select {
			case <-resume:
			case <-time.After(time.Second): // Allow a replacement that waits for the old run to exit.
			}
		}, CatalogHooks{}, func(_ string, values map[string]string) {
			saved = values["account"]
		}, slog.Default(), nil)
		defer m.StopAll()
		apply := func(version string, run demoRun) {
			m.Apply([]Spec{{ID: run.ID(), Fingerprint: version, Build: func() (Source, error) { return run, nil }}})
			synctest.Wait()
		}
		apply("old", func(ctx context.Context, rt Runtime) error {
			rt.Emit(domain.Event{Platform: domain.PlatformDemo, Kind: domain.KindMessage})
			rt.Warn("old warning")
			rt.(CredentialWriter).SaveCredentials(domain.PlatformDemo, map[string]string{"account": "old"})
			return ctx.Err()
		})
		apply("new", func(ctx context.Context, rt Runtime) error {
			rt.(CredentialWriter).SaveCredentials(domain.PlatformDemo, map[string]string{"account": "new"})
			<-ctx.Done()
			return ctx.Err()
		})
		close(resume)
		synctest.Wait()
		if got, ok := m.Get(domain.PlatformDemo); !ok || got.State != "connecting" || !got.LastEventAt.IsZero() || len(got.Warnings) != 0 {
			t.Errorf("old source affected replacement status: %+v", got)
		}
		if saved != "new" {
			t.Errorf("expected only the current account to be saved, got %q", saved)
		}
	})
}
