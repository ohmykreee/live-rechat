package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/pipeline"
	"github.com/ohmykreee/live-rechat/internal/store"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// prepareDB builds the persistent mapping work set before the measured process
// starts. Engine.Start then preloads these rows through production HotMappings.
func prepareDB(path string, targetMappings int) (total int, active int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	repo, err := store.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if closeErr := repo.Close(); err == nil {
			err = closeErr
		}
	}()
	if err := pipeline.SeedBuiltins(ctx, repo, discardLogger(), "zh-Hans"); err != nil {
		return 0, 0, err
	}
	platforms := []string{
		domain.PlatformBilibili,
		domain.PlatformKuaishou,
		domain.PlatformAcFun,
		domain.PlatformYouTube,
		domain.PlatformTwitch,
	}
	ensure := func(platform string, kind domain.Kind, sourceID, descriptor, item, action string) error {
		_, _, ensureErr := repo.EnsureMapping(ctx, store.MappingInput{
			Platform: platform, Kind: kind, SourceKey: sourceID,
			Descriptor: descriptor, Item: item, Action: action, Language: "zh-Hans",
		}, nil)
		return ensureErr
	}
	for _, platform := range platforms {
		for _, key := range coreSourceKeys(platform) {
			if err := ensure(platform, key.kind, key.sourceID, key.label, key.item, key.action); err != nil {
				return 0, 0, fmt.Errorf("ensure active mapping: %w", err)
			}
		}
	}
	_, active, err = repo.Stats(ctx)
	if err != nil {
		return 0, 0, err
	}
	if targetMappings > 0 {
		for filler := 0; ; filler++ {
			_, current, countErr := repo.Stats(ctx)
			if countErr != nil {
				return 0, 0, countErr
			}
			if current >= targetMappings {
				break
			}
			platform := platforms[filler%len(platforms)]
			sourceID := fmt.Sprintf("bench:filler:%s:%05d", platform, filler)
			if err := ensure(platform, domain.KindGift, sourceID, fmt.Sprintf("Filler %05d", filler), fmt.Sprintf("Filler %05d", filler), ""); err != nil {
				return 0, 0, fmt.Errorf("ensure filler mapping: %w", err)
			}
		}
	}
	all := make([]domain.Mapping, 0, 4096)
	for offset := 0; ; offset += 500 {
		page, totalCount, listErr := repo.List(ctx, store.ListFilter{Limit: 500, Offset: offset})
		if listErr != nil {
			return 0, 0, listErr
		}
		total = totalCount
		all = append(all, page...)
		if len(all) >= totalCount || len(page) == 0 {
			break
		}
	}
	now := time.Now().UnixMilli()
	usage := make([]store.MappingUsage, 0, len(all))
	for index, mapping := range all {
		usage = append(usage, store.MappingUsage{
			MappingID: mapping.ID, LastUsedMS: now - int64(index), UseCount: int64(len(all) - index),
		})
	}
	if err := repo.RecordMappingUsage(ctx, usage); err != nil {
		return 0, 0, err
	}
	return total, active, nil
}
