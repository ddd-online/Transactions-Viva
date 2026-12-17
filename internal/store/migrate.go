package store

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed schema/*.sql
var schemaFiles embed.FS

var initSchema = mustReadSchema("schema/0001_init.sql")
var notesSchema = mustReadSchema("schema/0002_notes.sql")
var noteCodeSchema = mustReadSchema("schema/0003_note_code.sql")
var noteListSchema = mustReadSchema("schema/0004_note_lists.sql")
var noteLinkSchema = mustReadSchema("schema/0005_note_links.sql")
var stockWatchSchema = mustReadSchema("schema/0006_stock_watch.sql")
var stockWatchGroupSchema = mustReadSchema("schema/0007_stock_watch_groups.sql")
var stockWatchTagSchema = mustReadSchema("schema/0008_stock_watch_tags.sql")
var dropWatchTagSchema = mustReadSchema("schema/0009_drop_stock_watch_tag_setting.sql")
var noteStrongSchema = mustReadSchema("schema/0010_note_strong.sql")
var noteMarkSchema = mustReadSchema("schema/0011_note_marks.sql")
var stockLimitCacheRepairSchema = mustReadSchema("schema/0012_stock_limit_cache_repair.sql")
var stockWatchGainStartSchema = mustReadSchema("schema/0013_stock_watch_gain_start.sql")

func mustReadSchema(name string) string {
	data, err := schemaFiles.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// migration is one schema change. Versions are contiguous from 1; version 1 is
// the complete 0.1.0 schema, and each later feature appends its own file.
type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{version: 1, name: "init", sql: initSchema},
	{version: 2, name: "notes", sql: notesSchema},
	{version: 3, name: "note code", sql: noteCodeSchema},
	{version: 4, name: "note lists", sql: noteListSchema},
	{version: 5, name: "note links", sql: noteLinkSchema},
	{version: 6, name: "stock watch", sql: stockWatchSchema},
	{version: 7, name: "stock watch groups", sql: stockWatchGroupSchema},
	{version: 8, name: "stock watch tags", sql: stockWatchTagSchema},
	{version: 9, name: "watch tags typed in place", sql: dropWatchTagSchema},
	{version: 10, name: "note strong", sql: noteStrongSchema},
	{version: 11, name: "note marks", sql: noteMarkSchema},
	{version: 12, name: "stock limit cache repair", sql: stockLimitCacheRepairSchema},
	{version: 13, name: "watch gain start", sql: stockWatchGainStartSchema},
}

func targetVersion() int { return migrations[len(migrations)-1].version }

// validateMigrations checks the contract: versions start at 1 and increase by
// one with no holes.
func validateMigrations(list []migration) error {
	if len(list) == 0 {
		return fmt.Errorf("store: migration list is empty")
	}
	for index, item := range list {
		if item.version != index+1 {
			return fmt.Errorf("store: migration versions must start at 1 and be contiguous: want %d, got %d", index+1, item.version)
		}
	}
	return nil
}

// schemaVersion reads app_meta.schema_version. exists is false when app_meta is
// absent; a missing or malformed value with the table present is version 0 and
// the caller treats that as an unknown workspace.
func schemaVersion(db *sql.DB) (version int, exists bool, err error) {
	hasTable, err := tableExists(db, "app_meta")
	if err != nil {
		return 0, false, err
	}
	if !hasTable {
		return 0, false, nil
	}
	var value string
	row := db.QueryRow("SELECT value FROM app_meta WHERE key = 'schema_version'")
	switch err := row.Scan(&value); {
	case err == sql.ErrNoRows:
		return 0, true, nil
	case err != nil:
		return 0, true, err
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 0 {
		parsed = 0
	}
	return parsed, true, nil
}

func setSchemaVersion(tx *sql.Tx, version int) error {
	_, err := tx.Exec(
		"INSERT INTO app_meta(key, value) VALUES ('schema_version', ?) "+
			"ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		fmt.Sprintf("%d", version),
	)
	return err
}

// applyMigrations upgrades db to the target list. A non-zero current version is
// backed up first; each migration and its version update commit together.
func applyMigrations(db *sql.DB, databasePath string, list []migration, current int) error {
	if err := validateMigrations(list); err != nil {
		return err
	}
	target := list[len(list)-1].version
	if current > target {
		return versionTooNewError(current, target)
	}
	if current == target {
		return nil
	}
	if current < 0 {
		current = 0
	}
	if current > 0 {
		if err := backupDatabase(db, databasePath); err != nil {
			return fmt.Errorf("迁移前备份失败：%w", err)
		}
	}
	for _, item := range list {
		if item.version <= current {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(item.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("应用迁移 %d（%s）失败：%w", item.version, item.name, err)
		}
		if err := setSchemaVersion(tx, item.version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("写入迁移版本 %d 失败：%w", item.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交迁移 %d 失败：%w", item.version, err)
		}
	}
	return nil
}

// backupDatabase writes a single rollback copy next to the database. VACUUM
// INTO needs to run outside a transaction.
func backupDatabase(db *sql.DB, databasePath string) error {
	backupPath := databasePath + backupSuffix
	if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	quoted := strings.ReplaceAll(backupPath, "'", "''")
	if _, err := db.Exec("VACUUM INTO '" + quoted + "'"); err != nil {
		return err
	}
	return nil
}

func tableExists(db *sql.DB, name string) (bool, error) {
	var found string
	err := db.QueryRow("SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return found != "", nil
}

// userTableCount counts the workspace's own tables, ignoring SQLite internals.
func userTableCount(db *sql.DB) (int, error) {
	var count int
	err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'",
	).Scan(&count)
	return count, err
}

// validateSchemaTables refuses a database that claims a schema version but is
// missing one of the 0.1.0 tables, instead of failing later in a page.
func validateSchemaTables(db *sql.DB) error {
	for _, table := range []string{
		"app_meta", "ledger", "transaction_record", "transaction_record_tag",
		"category", "tag", "transaction_template", "chart",
		"diary_book", "diary_entry", "key_event", "key_event_image",
		"stock_account", "stock_fee_setting", "stock_fund_record",
		"stock_position", "stock_trade", "stock_trade_history",
		"stock_trade_round", "stock_trade_tag_setting", "stock_review_setting",
		"stock_operation", "stock_day_review", "stock_lesson", "stock_ledger",
		"stock_limit_day", "stock_limit_pool", "stock_limit_quote",
		"todo_card", "todo_item", "todo_progress",
		"note_node", "note_block",
	} {
		exists, err := tableExists(db, table)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w：缺少表 %s", ErrCorrupt, table)
		}
	}
	return nil
}

// databasePathOf is the database inside a workspace directory.
func databasePathOf(directory string) string { return filepath.Join(directory, databaseName) }

// databaseName and backupSuffix name the two files a person may have to look
// for by hand when an older build meets a newer workspace.
const (
	databaseName = "transactions.db"
	backupSuffix = ".bak"
)

// versionTooNewError says what an older build found, what it knows, and both
// ways out: install a newer build, or fall back to the copy the upgrading build
// left next to the database. The fallback is named with its cost because it
// drops everything written after the upgrade.
func versionTooNewError(current, target int) error {
	return fmt.Errorf(
		"%w：当前库格式版本 %d，本程序支持到 %d；请换用更新版本的程序打开这个工作空间。"+
			"升级前的副本留在工作空间里的 %s，退不回去时才改用它，它会丢掉升级之后的改动",
		ErrVersionTooNew, current, target, databaseName+backupSuffix,
	)
}
