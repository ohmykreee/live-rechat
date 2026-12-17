package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

// MappingUsage is one batched usage update for the hot mapping cache.
type MappingUsage struct {
	MappingID  string
	LastUsedMS int64
	UseCount   int64
}

// RecordMappingUsage adds batched usage counts and advances the last-used time
// of each mapping in one transaction. Usage for a mapping that no longer exists
// is ignored, so a late batch cannot attach itself to a later mapping that
// reuses the same id.
func (s *Store) RecordMappingUsage(ctx context.Context, entries []MappingUsage) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("record mapping usage: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	statement, err := tx.PrepareContext(ctx, `
		INSERT INTO mapping_usage (mapping_id, last_used_ms, use_count)
		SELECT ?, ?, ? FROM mappings WHERE id = ?
		ON CONFLICT(mapping_id) DO UPDATE SET
			last_used_ms = MAX(mapping_usage.last_used_ms, excluded.last_used_ms),
			use_count = mapping_usage.use_count + excluded.use_count`)
	if err != nil {
		return fmt.Errorf("record mapping usage: %w", err)
	}
	defer func() { _ = statement.Close() }()
	for _, entry := range entries {
		if strings.TrimSpace(entry.MappingID) == "" || entry.UseCount <= 0 || entry.LastUsedMS < 0 {
			continue
		}
		if _, err := statement.ExecContext(ctx, entry.MappingID, entry.LastUsedMS, entry.UseCount, entry.MappingID); err != nil {
			return fmt.Errorf("record mapping usage: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("record mapping usage: %w", err)
	}
	return nil
}

// HotMappings returns mappings ordered by persisted use count, then last use.
// The usage index supplies the order, so a large mappings table is not sorted
// or scanned.
func (s *Store) HotMappings(ctx context.Context, limit int) ([]domain.Mapping, error) {
	if limit <= 0 {
		return []domain.Mapping{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.platform, m.kind, m.source_key, m.name, m.color, m.text_template,
		       m.builtin, m.auto_generated, m.created_at, m.updated_at
		FROM mapping_usage AS u
		JOIN mappings AS m ON m.id = u.mapping_id
		ORDER BY u.use_count DESC, u.last_used_ms DESC, u.mapping_id ASC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("read hot mappings: %w", err)
	}
	defer rows.Close()
	out := make([]domain.Mapping, 0, limit)
	for rows.Next() {
		mapping, err := scanMapping(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, mapping)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func readMappingUsageTx(ctx context.Context, tx *sql.Tx, mappingID string) (MappingUsage, bool, error) {
	var usage MappingUsage
	err := tx.QueryRowContext(ctx, `
		SELECT mapping_id, last_used_ms, use_count
		FROM mapping_usage WHERE mapping_id = ?`, mappingID).Scan(
		&usage.MappingID, &usage.LastUsedMS, &usage.UseCount)
	if errors.Is(err, sql.ErrNoRows) {
		return MappingUsage{}, false, nil
	}
	if err != nil {
		return MappingUsage{}, false, fmt.Errorf("read mapping usage: %w", err)
	}
	return usage, true, nil
}

func insertMappingUsage(ctx context.Context, tx *sql.Tx, usage MappingUsage) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO mapping_usage (mapping_id, last_used_ms, use_count)
		VALUES (?, ?, ?)`, usage.MappingID, usage.LastUsedMS, usage.UseCount)
	if err != nil {
		return fmt.Errorf("restore mapping usage: %w", err)
	}
	return nil
}
