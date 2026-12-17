// Package store persists mappings in a local SQLite database.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/i18n"
	"github.com/ohmykreee/live-rechat/internal/version"
)

const mappingsTableSQL = `CREATE TABLE IF NOT EXISTS mappings (
    id             TEXT PRIMARY KEY,
    platform       TEXT NOT NULL,
    kind           TEXT NOT NULL,
    source_key     TEXT NOT NULL,
    name           TEXT NOT NULL COLLATE NOCASE,
    color          TEXT NOT NULL,
    text_template  TEXT NOT NULL,
    builtin        INTEGER NOT NULL DEFAULT 0,
    auto_generated INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE(platform, kind, source_key)
);`

const schemaV1 = mappingsTableSQL + `
CREATE INDEX IF NOT EXISTS idx_mappings_platform_kind ON mappings(platform, kind);
CREATE INDEX IF NOT EXISTS idx_mappings_name ON mappings(name);
CREATE TABLE IF NOT EXISTS meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS gift_catalog (
    platform   TEXT NOT NULL,
    source_key TEXT NOT NULL,
    name       TEXT NOT NULL,
    price      REAL NOT NULL DEFAULT 0,
    currency   TEXT NOT NULL DEFAULT 'CNY',
    icon_url   TEXT NOT NULL DEFAULT '',
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (platform, source_key)
);
CREATE TABLE IF NOT EXISTS gift_catalog_sync (
    platform   TEXT PRIMARY KEY,
    fetched_at TEXT NOT NULL,
    item_count INTEGER NOT NULL DEFAULT 0
);
`

const mappingUsageSchema = `
CREATE TABLE IF NOT EXISTS mapping_usage (
    mapping_id   TEXT PRIMARY KEY,
    last_used_ms INTEGER NOT NULL,
    use_count    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_mapping_usage_hot ON mapping_usage(use_count DESC, last_used_ms DESC, mapping_id);
`

const schema = schemaV1 + mappingUsageSchema

// Store owns the mapping database.
type Store struct {
	db   *sql.DB
	path string
}

func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("database path is empty")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// A single writer connection is enough and avoids SQLITE_BUSY under bursts.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable database write-ahead log: %w", err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous = NORMAL;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set database synchronous mode: %w", err)
	}
	if err := ensureSchema(ctx, db, path); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// schemaVersion belongs to the database layout alone and starts at 1. The
// config file keeps its own schema_version with the same starting point; the
// two numbers are maintained separately and never read each other. Version 2
// added mapping_usage for the bounded hot mapping cache.
const schemaVersion = 2

// ensureSchema creates a missing database, migrates the supported previous
// layouts, and checks an existing one: unknown layouts or versions stop the
// startup instead of being half-used.
func ensureSchema(ctx context.Context, db *sql.DB, path string) error {
	existing, err := tableExists(ctx, db, "mappings")
	if err != nil {
		return fmt.Errorf("read database schema: %w", err)
	}
	if existing {
		recorded, found, err := recordedSchemaVersion(ctx, db)
		if err != nil {
			return err
		}
		if !found {
			recorded = "1"
		}
		switch recorded {
		case "1":
			if err := verifyStructure(ctx, db, path, schemaV1); err != nil {
				return err
			}
			if err := migrateSchemaV1ToV2(ctx, db, path); err != nil {
				return err
			}
		case strconv.Itoa(schemaVersion):
			if err := verifyStructure(ctx, db, path, schema); err != nil {
				return err
			}
		default:
			if recorded == "" {
				return fmt.Errorf("database %s has an empty schema version, this build requires %d; delete the file and restart", path, schemaVersion)
			}
			return fmt.Errorf("database %s has schema version %s, this build requires %d; delete the file and restart", path, recorded, schemaVersion)
		}
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("prepare mappings: %w", err)
	}
	if err := verifyStructure(ctx, db, path, schema); err != nil {
		return err
	}
	if err := verifyIndexes(ctx, db, path, schema); err != nil {
		return err
	}
	return recordSchemaMeta(ctx, db)
}

func tableExists(ctx context.Context, db *sql.DB, name string) (bool, error) {
	var found string
	err := db.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// recordedSchemaVersion reports whether the file records a version at all.
// A missing version entry predates schema tracking; an explicitly empty value
// is a malformed version rather than a missing one.
func recordedSchemaVersion(ctx context.Context, db *sql.DB) (string, bool, error) {
	known, err := tableExists(ctx, db, "meta")
	if err != nil {
		return "", false, fmt.Errorf("read database schema: %w", err)
	}
	if !known {
		return "", false, nil
	}
	var recorded string
	err = db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&recorded)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read database schema version: %w", err)
	}
	return recorded, true, nil
}

// migrateSchemaV1ToV2 adds the usage table and index in one transaction. The
// complete resulting schema and the version update share that transaction, so
// an incompatible pre-existing object cannot leave a half-migrated database.
func migrateSchemaV1ToV2(ctx context.Context, db *sql.DB, path string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migrate database schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate database %s to schema %d: %w", path, schemaVersion, err)
	}
	if err := verifyStructure(ctx, tx, path, schema); err != nil {
		return err
	}
	if err := verifyIndexes(ctx, tx, path, schema); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES ('schema_version', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, strconv.Itoa(schemaVersion)); err != nil {
		return fmt.Errorf("update database %s schema version: %w", path, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate database %s to schema %d: %w", path, schemaVersion, err)
	}
	return nil
}

// verifyStructure compares every owned table with the DDL this build declares.
// Differences win over missing tables so the message names the real problem.
// Extra tables are ignored.
func verifyStructure(ctx context.Context, q schemaQueryer, path, ddl string) error {
	expected := expectedTables(ddl)
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	sort.Strings(names)
	present := make(map[string]bool, len(names))
	for _, name := range names {
		var actual string
		err := q.QueryRowContext(ctx,
			`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&actual)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read database schema: %w", err)
		}
		present[name] = true
		if normalizeDDL(actual) != expected[name] {
			return fmt.Errorf("database %s table %s does not match this build; delete the file and restart", path, name)
		}
	}
	for _, name := range names {
		if !present[name] {
			return fmt.Errorf("database %s is missing table %s; delete the file and restart", path, name)
		}
	}
	return nil
}

type schemaQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// verifyIndexes checks the named indexes declared by the schema. SQLite
// accepts a differently shaped index with the same name under IF NOT EXISTS,
// so the DDL must be compared like table definitions.
func verifyIndexes(ctx context.Context, q schemaQueryer, path, ddl string) error {
	expected := expectedIndexes(ddl)
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var actual sql.NullString
		err := q.QueryRowContext(ctx,
			`SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`, name).Scan(&actual)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("database %s is missing index %s; delete the file and restart", path, name)
		}
		if err != nil {
			return fmt.Errorf("read database schema: %w", err)
		}
		if !actual.Valid || normalizeDDL(actual.String) != expected[name] {
			return fmt.Errorf("database %s index %s does not match this build; delete the file and restart", path, name)
		}
	}
	return nil
}

// expectedTables derives the expected CREATE TABLE text from the given DDL, so
// the check cannot drift from the statements that create or migrate a file.
func expectedTables(ddl string) map[string]string {
	out := map[string]string{}
	for _, stmt := range strings.Split(ddl, ";") {
		stmt = strings.TrimSpace(stmt)
		if !strings.HasPrefix(strings.ToUpper(stmt), "CREATE TABLE") {
			continue
		}
		if name := ddlTableName(stmt); name != "" {
			out[name] = normalizeDDL(stmt)
		}
	}
	return out
}

// expectedIndexes derives the named CREATE INDEX statements from the same DDL
// used to create or migrate a file.
func expectedIndexes(ddl string) map[string]string {
	out := map[string]string{}
	for _, stmt := range strings.Split(ddl, ";") {
		stmt = strings.TrimSpace(stmt)
		upper := strings.ToUpper(stmt)
		if !strings.HasPrefix(upper, "CREATE INDEX") && !strings.HasPrefix(upper, "CREATE UNIQUE INDEX") {
			continue
		}
		if name := ddlIndexName(stmt); name != "" {
			out[name] = normalizeDDL(stmt)
		}
	}
	return out
}

func ddlTableName(stmt string) string {
	upper := strings.ToUpper(stmt)
	idx := strings.Index(upper, "CREATE TABLE")
	if idx < 0 {
		return ""
	}
	rest := stmt[idx+len("CREATE TABLE"):]
	if at := strings.Index(strings.ToUpper(rest), "IF NOT EXISTS"); at >= 0 {
		rest = rest[at+len("IF NOT EXISTS"):]
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], "`\"[]")
}

func ddlIndexName(stmt string) string {
	upper := strings.ToUpper(stmt)
	idx := strings.Index(upper, "INDEX")
	if idx < 0 {
		return ""
	}
	rest := stmt[idx+len("INDEX"):]
	if at := strings.Index(strings.ToUpper(rest), "IF NOT EXISTS"); at >= 0 {
		rest = rest[at+len("IF NOT EXISTS"):]
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], "`\"[]")
}

func normalizeDDL(stmt string) string {
	upper := strings.ToUpper(stmt)
	upper = strings.ReplaceAll(upper, "IF NOT EXISTS", "")
	return strings.Join(strings.Fields(upper), "")
}

// recordSchemaMeta stores the facts that identify a database file. Values that
// describe its creation are written once; the open markers move forward.
func recordSchemaMeta(ctx context.Context, db *sql.DB) error {
	now := formatTime(time.Now())
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("write database metadata: %w", err)
	}
	defer tx.Rollback()
	first := [][2]string{
		{"schema_version", strconv.Itoa(schemaVersion)},
		{"created_at", now},
	}
	for _, entry := range first {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
			entry[0], entry[1]); err != nil {
			return fmt.Errorf("write database metadata: %w", err)
		}
	}
	latest := [][2]string{
		{"last_opened_at", now},
		{"last_opened_version", version.Display()},
	}
	for _, entry := range latest {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
			entry[0], entry[1]); err != nil {
			return fmt.Errorf("write database metadata: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("write database metadata: %w", err)
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Path() string { return s.path }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// MappingInput contains the platform-provided facts used to create a mapping.
type MappingInput struct {
	Platform   string
	Kind       domain.Kind
	SourceKey  string
	Descriptor string
	Item       string
	Action     string
	Role       string
	// Language is the app language at creation time. Existing rows keep the
	// language they were created with.
	Language string
}

// EnsureMapping returns the persisted mapping for a unique source key, creating
// an editable mapping on first sight. The bool reports whether a row was created.
func (s *Store) EnsureMapping(ctx context.Context, in MappingInput, seed func() (domain.Mapping, bool)) (domain.Mapping, bool, error) {
	if existing, err := s.getBySource(ctx, in.Platform, in.Kind, in.SourceKey); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return domain.Mapping{}, false, err
	}
	if seed != nil {
		if builtin, ok := seed(); ok {
			existing, created, err := s.insertBuiltin(ctx, builtin)
			if err == nil {
				return existing, created, nil
			}
			return domain.Mapping{}, false, err
		}
	}
	for attempt := 0; attempt < 8; attempt++ {
		now := time.Now().UTC()
		id := mappingID(in.Platform, in.Kind, in.SourceKey, attempt)
		name := generatedName(in)
		color := PaletteColor(in.Platform, string(in.Kind), in.SourceKey)
		template := domain.DefaultTemplate(in.Language, in.Kind, in.Descriptor, in.Item, in.Action, in.Role)
		m := domain.Mapping{
			ID:            id,
			Platform:      in.Platform,
			Kind:          in.Kind,
			SourceKey:     in.SourceKey,
			Name:          name,
			Color:         color,
			TextTemplate:  template,
			AutoGenerated: true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		result, err := s.db.ExecContext(ctx, `
			INSERT INTO mappings (id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, 1, ?, ?)
			ON CONFLICT(platform, kind, source_key) DO NOTHING`,
			m.ID, m.Platform, string(m.Kind), m.SourceKey, m.Name, m.Color, m.TextTemplate, formatTime(now), formatTime(now))
		if err == nil {
			// Another writer may have won the race; read the canonical row and
			// report whether this call actually inserted it.
			affected, affectedErr := result.RowsAffected()
			created := affectedErr == nil && affected > 0
			got, getErr := s.getBySource(ctx, in.Platform, in.Kind, in.SourceKey)
			if getErr == nil {
				return got, created, nil
			}
			if created {
				return m, true, nil
			}
			return domain.Mapping{}, false, fmt.Errorf("read created mapping: %w", getErr)
		}
		if !isUniqueSourceError(err) {
			return domain.Mapping{}, false, fmt.Errorf("create mapping: %w", err)
		}
	}
	return domain.Mapping{}, false, errors.New("create mapping; try again later")
}

func (s *Store) insertBuiltin(ctx context.Context, m domain.Mapping) (domain.Mapping, bool, error) {
	now := time.Now().UTC()
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.UpdatedAt = now
	m.Builtin = true
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO mappings (id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?)
		ON CONFLICT(platform, kind, source_key) DO NOTHING`,
		m.ID, m.Platform, string(m.Kind), m.SourceKey, m.Name, m.Color, m.TextTemplate, formatTime(m.CreatedAt), formatTime(m.UpdatedAt))
	if err != nil {
		return domain.Mapping{}, false, err
	}
	affected, affectedErr := result.RowsAffected()
	created := affectedErr == nil && affected > 0
	existing, err := s.getBySource(ctx, m.Platform, m.Kind, m.SourceKey)
	if err != nil {
		if created {
			return m, true, nil
		}
		return domain.Mapping{}, false, err
	}
	return existing, created, nil
}

func (s *Store) getBySource(ctx context.Context, platform string, kind domain.Kind, sourceKey string) (domain.Mapping, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at
		FROM mappings WHERE platform = ? AND kind = ? AND source_key = ?`,
		platform, string(kind), sourceKey)
	return scanMapping(row)
}

func (s *Store) GetByID(ctx context.Context, id string) (domain.Mapping, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at
		FROM mappings WHERE id = ?`, id)
	return scanMapping(row)
}

func getByIDTx(ctx context.Context, tx *sql.Tx, id string) (domain.Mapping, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at
		FROM mappings WHERE id = ?`, id)
	return scanMapping(row)
}

// ListFilter narrows the mapping table.
type ListFilter struct {
	Platform         string
	Kind             string
	Query            string
	ExcludePlatforms []string
	Limit            int
	Offset           int
}

func (s *Store) List(ctx context.Context, filter ListFilter) ([]domain.Mapping, int, error) {
	if filter.Limit <= 0 || filter.Limit > 500 {
		filter.Limit = 100
	}
	where := []string{"1 = 1"}
	args := []any{}
	if filter.Platform != "" {
		where = append(where, "platform = ?")
		args = append(args, filter.Platform)
	}
	if filter.Kind != "" {
		where = append(where, "kind = ?")
		args = append(args, filter.Kind)
	}
	for _, excluded := range filter.ExcludePlatforms {
		if strings.TrimSpace(excluded) != "" {
			where = append(where, "platform <> ?")
			args = append(args, excluded)
		}
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		where = append(where, "(name LIKE ? OR source_key LIKE ?)")
		like := "%" + strings.ReplaceAll(strings.ReplaceAll(q, "\\", "\\\\"), "%", "\\%") + "%"
		args = append(args, like, like)
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM mappings WHERE "+clause, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count mappings: %w", err)
	}
	queryArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at
		FROM mappings WHERE `+clause+`
		ORDER BY platform, kind, name LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("read mappings: %w", err)
	}
	defer rows.Close()
	var out []domain.Mapping
	for rows.Next() {
		m, err := scanMapping(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if out == nil {
		out = []domain.Mapping{}
	}
	return out, total, rows.Err()
}

// UpdateMapping patches the fields editable in the UI.
func (s *Store) UpdateMapping(ctx context.Context, id, name, color, template string) (domain.Mapping, error) {
	updated, _, err := s.UpdateMappingWithChange(ctx, id, name, color, template)
	return updated, err
}

// UpdateMappingWithChange patches a mapping and returns the exact before and
// after rows. Both images are read in the writing transaction so a later undo
// does not have to reconstruct them.
func (s *Store) UpdateMappingWithChange(ctx context.Context, id, name, color, template string) (domain.Mapping, Change, error) {
	name, err := normalizeMappingName(name)
	if err != nil {
		return domain.Mapping{}, Change{}, err
	}
	color, err = normalizeMappingColor(color)
	if err != nil {
		return domain.Mapping{}, Change{}, err
	}
	template = strings.TrimSpace(template)
	if template == "" {
		return domain.Mapping{}, Change{}, errors.New("display text is empty")
	}
	if len([]rune(template)) > 500 {
		return domain.Mapping{}, Change{}, errors.New("display text exceeds 500 characters")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Mapping{}, Change{}, fmt.Errorf("save mapping: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	before, err := getByIDTx(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Mapping{}, Change{}, errors.New("mapping not found, it may have been deleted")
	}
	if err != nil {
		return domain.Mapping{}, Change{}, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE mappings SET name = ?, color = ?, text_template = ?, updated_at = ?
		WHERE id = ?`, name, color, template, formatTime(time.Now().UTC()), id)
	if err != nil {
		return domain.Mapping{}, Change{}, fmt.Errorf("save mapping: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return domain.Mapping{}, Change{}, errors.New("mapping not found, it may have been deleted")
	}
	after, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return domain.Mapping{}, Change{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Mapping{}, Change{}, fmt.Errorf("save mapping: %w", err)
	}
	builder := newChangeBuilder(ChangeUpdate)
	builder.recordBefore(before)
	builder.recordAfter(after)
	return after, builder.build(), nil
}

// UpdateMappings applies the same name and/or color to every listed style in
// one transaction. Templates are left untouched.
func (s *Store) UpdateMappings(ctx context.Context, ids []string, name, color *string) (int, error) {
	updated, _, err := s.UpdateMappingsWithChange(ctx, ids, name, color)
	return updated, err
}

// UpdateMappingsWithChange behaves like UpdateMappings and returns the rows
// needed to undo the batch.
func (s *Store) UpdateMappingsWithChange(ctx context.Context, ids []string, name, color *string) (int, Change, error) {
	if len(ids) == 0 {
		return 0, Change{}, errors.New("select at least one message style")
	}
	sets := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if name != nil {
		value, err := normalizeMappingName(*name)
		if err != nil {
			return 0, Change{}, err
		}
		sets = append(sets, "name = ?")
		args = append(args, value)
	}
	if color != nil {
		value, err := normalizeMappingColor(*color)
		if err != nil {
			return 0, Change{}, err
		}
		sets = append(sets, "color = ?")
		args = append(args, value)
	}
	if len(sets) == 0 {
		return 0, Change{}, errors.New("provide a name or color to update")
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, formatTime(time.Now().UTC()))
	query := "UPDATE mappings SET " + strings.Join(sets, ", ") + " WHERE id = ?"

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, Change{}, fmt.Errorf("save mappings: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	statement, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, Change{}, fmt.Errorf("save mappings: %w", err)
	}
	defer func() { _ = statement.Close() }()
	builder := newChangeBuilder(ChangeUpdate)
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return 0, Change{}, errors.New("message style id is empty")
		}
		before, err := getByIDTx(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, Change{}, errors.New("mapping not found, it may have been deleted")
		}
		if err != nil {
			return 0, Change{}, err
		}
		execArgs := make([]any, 0, len(args)+1)
		execArgs = append(execArgs, args...)
		execArgs = append(execArgs, id)
		result, err := statement.ExecContext(ctx, execArgs...)
		if err != nil {
			return 0, Change{}, fmt.Errorf("save mapping: %w", err)
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return 0, Change{}, errors.New("mapping not found, it may have been deleted")
		}
		after, err := getByIDTx(ctx, tx, id)
		if err != nil {
			return 0, Change{}, err
		}
		builder.recordBefore(before)
		builder.recordAfter(after)
	}
	if err := tx.Commit(); err != nil {
		return 0, Change{}, fmt.Errorf("save mappings: %w", err)
	}
	return len(ids), builder.build(), nil
}

// ImportMappings updates styles with matching ids (or source keys) and inserts
// the rest. Existing rows are never deleted and keep their identity fields.
func (s *Store) ImportMappings(ctx context.Context, items []domain.Mapping) (created, updated int, err error) {
	created, updated, _, err = s.ImportMappingsWithChange(ctx, items)
	return created, updated, err
}

// ImportMappingsWithChange behaves like ImportMappings and returns the exact
// rows the import created and updated so the whole import can be undone.
func (s *Store) ImportMappingsWithChange(ctx context.Context, items []domain.Mapping) (created, updated int, change Change, err error) {
	if len(items) == 0 {
		return 0, 0, Change{Kind: ChangeImport}, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, Change{}, fmt.Errorf("import mappings: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	builder := newChangeBuilder(ChangeImport)
	now := time.Now().UTC()
	for _, raw := range items {
		item, err := normalizeImportedMapping(raw)
		if err != nil {
			return 0, 0, Change{}, err
		}
		var existingID string
		err = tx.QueryRowContext(ctx, "SELECT id FROM mappings WHERE id = ?", item.ID).Scan(&existingID)
		if err == nil {
			if err := importUpdateMapping(ctx, tx, builder, existingID, item, now); err != nil {
				return 0, 0, Change{}, err
			}
			updated++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, Change{}, fmt.Errorf("import mapping: %w", err)
		}
		err = tx.QueryRowContext(ctx, `
			SELECT id FROM mappings WHERE platform = ? AND kind = ? AND source_key = ?`,
			item.Platform, string(item.Kind), item.SourceKey).Scan(&existingID)
		if err == nil {
			if err := importUpdateMapping(ctx, tx, builder, existingID, item, now); err != nil {
				return 0, 0, Change{}, err
			}
			updated++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, Change{}, fmt.Errorf("import mapping: %w", err)
		}
		// A reused id must not inherit usage left behind by an absent mapping.
		if _, err := tx.ExecContext(ctx, "DELETE FROM mapping_usage WHERE mapping_id = ?", item.ID); err != nil {
			return 0, 0, Change{}, fmt.Errorf("clear imported mapping usage: %w", err)
		}
		createdAt := item.CreatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mappings (id, platform, kind, source_key, name, color, text_template, builtin, auto_generated, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.ID, item.Platform, string(item.Kind), item.SourceKey, item.Name, item.Color, item.TextTemplate,
			boolToInt(item.Builtin), boolToInt(item.AutoGenerated), formatTime(createdAt), formatTime(now)); err != nil {
			return 0, 0, Change{}, fmt.Errorf("import mapping: %w", err)
		}
		after, err := getByIDTx(ctx, tx, item.ID)
		if err != nil {
			return 0, 0, Change{}, err
		}
		builder.recordCreated(after)
		created++
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, Change{}, fmt.Errorf("import mappings: %w", err)
	}
	return created, updated, builder.build(), nil
}

func importUpdateMapping(ctx context.Context, tx *sql.Tx, builder *changeBuilder, id string, item domain.Mapping, now time.Time) error {
	before, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return fmt.Errorf("import mapping: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE mappings SET name = ?, color = ?, text_template = ?, updated_at = ?
		WHERE id = ?`, item.Name, item.Color, item.TextTemplate, formatTime(now), id)
	if err != nil {
		return fmt.Errorf("import mapping: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("import mapping: mapping not found, it may have been deleted")
	}
	after, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return fmt.Errorf("import mapping: %w", err)
	}
	builder.recordBefore(before)
	builder.recordAfter(after)
	return nil
}

func normalizeImportedMapping(item domain.Mapping) (domain.Mapping, error) {
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		return domain.Mapping{}, errors.New("imported message style is missing its id")
	}
	validPlatform := false
	for _, platform := range domain.AllPlatforms {
		if platform == item.Platform {
			validPlatform = true
			break
		}
	}
	if !validPlatform {
		return domain.Mapping{}, fmt.Errorf("imported message style %q has an invalid platform", item.ID)
	}
	if !item.Kind.Valid() {
		return domain.Mapping{}, fmt.Errorf("imported message style %q has an invalid message kind", item.ID)
	}
	item.SourceKey = strings.TrimSpace(item.SourceKey)
	if item.SourceKey == "" {
		return domain.Mapping{}, fmt.Errorf("imported message style %q is missing its source id", item.ID)
	}
	name, err := normalizeMappingName(item.Name)
	if err != nil {
		return domain.Mapping{}, fmt.Errorf("imported message style %q: %w", item.ID, err)
	}
	color, err := normalizeMappingColor(item.Color)
	if err != nil {
		return domain.Mapping{}, fmt.Errorf("imported message style %q: %w", item.ID, err)
	}
	item.Name = name
	item.Color = color
	item.TextTemplate = strings.TrimSpace(item.TextTemplate)
	if item.TextTemplate == "" {
		return domain.Mapping{}, fmt.Errorf("imported message style %q is missing its message template", item.ID)
	}
	if len([]rune(item.TextTemplate)) > 500 {
		return domain.Mapping{}, fmt.Errorf("imported message style %q message template exceeds 500 characters", item.ID)
	}
	return item, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// DeleteMapping removes a row. A later event creates a fresh auto mapping.
func (s *Store) DeleteMapping(ctx context.Context, id string) error {
	_, err := s.DeleteMappingWithChange(ctx, id)
	return err
}

// DeleteMappingWithChange removes a row and returns its full before image for
// a later undo.
func (s *Store) DeleteMappingWithChange(ctx context.Context, id string) (Change, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Change{}, fmt.Errorf("delete mapping: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	before, err := getByIDTx(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Change{}, errors.New("mapping not found")
	}
	if err != nil {
		return Change{}, err
	}
	var usage []MappingUsage
	if removed, ok, err := readMappingUsageTx(ctx, tx, id); err != nil {
		return Change{}, err
	} else if ok {
		usage = append(usage, removed)
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM mappings WHERE id = ?", id)
	if err != nil {
		return Change{}, fmt.Errorf("delete mapping: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return Change{}, errors.New("mapping not found")
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM mapping_usage WHERE mapping_id = ?", id); err != nil {
		return Change{}, fmt.Errorf("delete mapping usage: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Change{}, fmt.Errorf("delete mapping: %w", err)
	}
	builder := newChangeBuilder(ChangeDelete)
	builder.recordBefore(before)
	change := builder.build()
	change.Usage = usage
	return change, nil
}

// DeleteMappings removes every listed style in one transaction.
func (s *Store) DeleteMappings(ctx context.Context, ids []string) (int, error) {
	deleted, _, err := s.DeleteMappingsWithChange(ctx, ids)
	return deleted, err
}

// DeleteMappingsWithChange behaves like DeleteMappings and returns the full
// before images needed to restore the batch.
func (s *Store) DeleteMappingsWithChange(ctx context.Context, ids []string) (int, Change, error) {
	if len(ids) == 0 {
		return 0, Change{}, errors.New("select at least one message style")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, Change{}, fmt.Errorf("delete mappings: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	builder := newChangeBuilder(ChangeDelete)
	var usage []MappingUsage
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return 0, Change{}, errors.New("message style id is empty")
		}
		before, err := getByIDTx(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, Change{}, errors.New("mapping not found, it may have been deleted")
		}
		if err != nil {
			return 0, Change{}, err
		}
		if removed, ok, err := readMappingUsageTx(ctx, tx, id); err != nil {
			return 0, Change{}, err
		} else if ok {
			usage = append(usage, removed)
		}
		result, err := tx.ExecContext(ctx, "DELETE FROM mappings WHERE id = ?", id)
		if err != nil {
			return 0, Change{}, fmt.Errorf("delete mapping: %w", err)
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return 0, Change{}, errors.New("mapping not found, it may have been deleted")
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM mapping_usage WHERE mapping_id = ?", id); err != nil {
			return 0, Change{}, fmt.Errorf("delete mapping usage: %w", err)
		}
		builder.recordBefore(before)
	}
	if err := tx.Commit(); err != nil {
		return 0, Change{}, fmt.Errorf("delete mappings: %w", err)
	}
	change := builder.build()
	change.Usage = usage
	return len(ids), change, nil
}

func normalizeMappingName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("mapping name is empty")
	}
	if len([]rune(value)) > 100 {
		return "", errors.New("mapping name exceeds 100 characters")
	}
	return value, nil
}

func normalizeMappingColor(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if !validHexColor(value) {
		return "", errors.New("color must use #RRGGBB")
	}
	return value, nil
}

type Scanner interface{ Scan(dest ...any) error }

func scanMapping(scanner Scanner) (domain.Mapping, error) {
	var m domain.Mapping
	var kind, createdAt, updatedAt string
	var builtin, auto int
	err := scanner.Scan(&m.ID, &m.Platform, &kind, &m.SourceKey, &m.Name, &m.Color, &m.TextTemplate, &builtin, &auto, &createdAt, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Mapping{}, err
		}
		return domain.Mapping{}, fmt.Errorf("read mappings: %w", err)
	}
	m.Kind = domain.Kind(kind)
	m.Builtin = builtin == 1
	m.AutoGenerated = auto == 1
	m.CreatedAt, _ = parseTime(createdAt)
	m.UpdatedAt, _ = parseTime(updatedAt)
	return m, nil
}

// Stats returns totals per platform, used by diagnostics.
func (s *Store) Stats(ctx context.Context) (map[string]int, int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT platform, COUNT(*) FROM mappings GROUP BY platform")
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]int{}
	total := 0
	for rows.Next() {
		var platform string
		var count int
		if err := rows.Scan(&platform, &count); err != nil {
			return nil, 0, err
		}
		out[platform] = count
		total += count
	}
	return out, total, rows.Err()
}

// KindStats returns mapping totals per kind, excluding debug demo mappings.
func (s *Store) KindStats(ctx context.Context) (map[string]int, int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT kind, COUNT(*) FROM mappings WHERE platform <> ? GROUP BY kind", domain.PlatformDemo)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]int{}
	total := 0
	for rows.Next() {
		var kind string
		var count int
		if err := rows.Scan(&kind, &count); err != nil {
			return nil, 0, err
		}
		out[kind] = count
		total += count
	}
	return out, total, rows.Err()
}

// SeedBuiltin inserts a curated mapping only if that source key is absent.
func (s *Store) SeedBuiltin(ctx context.Context, m domain.Mapping) error {
	_, _, err := s.insertBuiltin(ctx, m)
	if err != nil && isUniqueSourceError(err) {
		return nil
	}
	return err
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(raw string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, raw)
}

func mappingID(platform string, kind domain.Kind, sourceKey string, attempt int) string {
	suffix := ""
	if attempt > 0 {
		suffix = fmt.Sprintf("%d", attempt)
	}
	return "map_" + shortHash(platform+"|"+string(kind)+"|"+sourceKey+suffix, 10)
}

func generatedName(in MappingInput) string {
	platform := i18n.PlatformLabel(in.Language, in.Platform)
	kind := i18n.KindLabel(in.Language, string(in.Kind))
	descriptor := strings.TrimSpace(in.Descriptor)
	if descriptor == "" {
		switch {
		case strings.TrimSpace(in.Item) != "":
			descriptor = in.Item
		case strings.TrimSpace(in.Action) != "":
			descriptor = in.Action
		case strings.TrimSpace(in.Role) != "":
			descriptor = in.Role
		}
	}
	if descriptor == "" {
		descriptor = i18n.UnknownDescriptor(in.Language, string(in.Kind)) + " " + randomHex(3)
	}
	return platform + " · " + kind + " · " + descriptor
}

func randomHex(bytesLen int) string {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%04x", time.Now().UnixNano()&0xffff)
	}
	return hex.EncodeToString(buf)
}

func shortHash(input string, length int) string {
	// FNV-1a keeps IDs deterministic and readable.
	var h uint32 = 2166136261
	for i := 0; i < len(input); i++ {
		h ^= uint32(input[i])
		h *= 16777619
	}
	raw := fmt.Sprintf("%08x", h)
	if length < len(raw) {
		raw = raw[:length]
	}
	return raw
}

func validHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	for _, c := range value[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// PaletteColor picks a stable, pleasant color for an auto-created mapping.
// Colors are allowed to repeat, but a stable hash makes categories readable.
func PaletteColor(parts ...string) string {
	palette := []string{
		"#FF8FA3", "#FFC857", "#7DCBFF", "#8BE28B", "#C4A7FF",
		"#FF9E64", "#5FE1D2", "#F78FB3", "#A7D8FF", "#F2D272",
		"#B8A1FF", "#86E3CE", "#FFB3C7", "#D0E37F", "#9AC9FF",
	}
	var h uint32 = 2166136261
	for _, part := range parts {
		for i := 0; i < len(part); i++ {
			h ^= uint32(part[i])
			h *= 16777619
		}
		h ^= 0x9e3779b9
	}
	return palette[int(h)%len(palette)]
}

// SaveGiftCatalog upserts the platform gift catalog and its fetch time.
// Existing rows and mapping IDs are preserved.
func (s *Store) SaveGiftCatalog(ctx context.Context, platform string, items []domain.GiftItem) error {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save gift catalog: %w", err)
	}
	defer tx.Rollback()
	for _, item := range items {
		sourceKey := strings.TrimSpace(item.SourceID)
		name := strings.TrimSpace(item.Name)
		if sourceKey == "" || name == "" {
			continue
		}
		currency := strings.TrimSpace(item.Currency)
		if currency == "" {
			currency = "CNY"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gift_catalog (platform, source_key, name, price, currency, icon_url, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(platform, source_key) DO UPDATE SET
				name = excluded.name,
				price = excluded.price,
				currency = excluded.currency,
				icon_url = excluded.icon_url,
				fetched_at = excluded.fetched_at`,
			platform, sourceKey, name, item.Price, currency, item.IconURL, formatTime(now)); err != nil {
			return fmt.Errorf("save gift catalog: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gift_catalog_sync (platform, fetched_at, item_count) VALUES (?, ?, ?)
		ON CONFLICT(platform) DO UPDATE SET fetched_at = excluded.fetched_at, item_count = excluded.item_count`,
		platform, formatTime(now), len(items)); err != nil {
		return fmt.Errorf("save gift catalog fetch time: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save gift catalog: %w", err)
	}
	return nil
}

// GiftCatalog returns the cached catalog and last successful fetch time.
func (s *Store) GiftCatalog(ctx context.Context, platform string) ([]domain.GiftItem, time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT source_key, name, price, currency, icon_url FROM gift_catalog
		WHERE platform = ? ORDER BY source_key`, platform)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read gift catalog: %w", err)
	}
	defer rows.Close()
	items := make([]domain.GiftItem, 0, 128)
	for rows.Next() {
		item := domain.GiftItem{Platform: platform}
		if err := rows.Scan(&item.SourceID, &item.Name, &item.Price, &item.Currency, &item.IconURL); err != nil {
			return nil, time.Time{}, fmt.Errorf("read gift catalog: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, err
	}
	var fetchedAt string
	err = s.db.QueryRowContext(ctx, `SELECT fetched_at FROM gift_catalog_sync WHERE platform = ?`, platform).Scan(&fetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return items, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read gift catalog fetch time: %w", err)
	}
	at, _ := parseTime(fetchedAt)
	return items, at, nil
}

// GiftCatalogNeedsRefresh reports whether the catalog is missing, too old, or
// has no persisted gift mappings.
func (s *Store) GiftCatalogNeedsRefresh(ctx context.Context, platform string, maxAge time.Duration) (bool, error) {
	var fetchedAt string
	err := s.db.QueryRowContext(ctx, `SELECT fetched_at FROM gift_catalog_sync WHERE platform = ?`, platform).Scan(&fetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read gift catalog fetch time: %w", err)
	}
	at, err := parseTime(fetchedAt)
	if err != nil || at.IsZero() || maxAge > 0 && time.Since(at) > maxAge {
		return true, nil
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mappings WHERE platform = ? AND kind = 'gift'`, platform).Scan(&count); err != nil {
		return false, fmt.Errorf("read gift mappings: %w", err)
	}
	return count == 0, nil
}

// InvalidateGiftCatalog forces the next catalog check to fetch again. Cached
// items and mapping IDs are kept.
func (s *Store) InvalidateGiftCatalog(ctx context.Context, platform string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM gift_catalog_sync WHERE platform = ?`, platform); err != nil {
		return fmt.Errorf("mark gift catalog for refresh: %w", err)
	}
	return nil
}

func isUniqueSourceError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "unique") && strings.Contains(lower, "platform")
}

// IsNotFound reports a missing mapping.
func IsNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }
