package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"transactions/internal/domain"
)

// rowQuerier is the one-row read *sql.DB and *sql.Tx share.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// StockWatchTags returns the account's watch-tag names. Unlike 交易标签 there is
// no default set: an account that never named one has none.
func (w *Workspace) StockWatchTags(ctx context.Context, accountID string) ([]string, error) {
	db, err := w.dbHandle()
	if err != nil {
		return nil, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return nil, err
	}
	return watchTagCatalog(ctx, db, accountID)
}

// SaveStockWatchTags writes the account's watch-tag names. The set may be empty.
// Names that the new set leaves out are also taken off the stocks that carry
// them: a watch tag is a live label, not history, unlike a trade tag on a trade.
func (w *Workspace) SaveStockWatchTags(ctx context.Context, accountID string, tags []string) ([]string, error) {
	normalized, err := normalizeWatchTags(tags)
	if err != nil {
		return nil, err
	}
	db, err := w.dbHandle()
	if err != nil {
		return nil, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return nil, err
	}
	err = inTx(ctx, db, func(tx *sql.Tx) error {
		previous, err := watchTagCatalogTx(ctx, tx, accountID)
		if err != nil {
			return err
		}
		now := nowUnix()
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO stock_watch_tag_setting (id, account_id, tags, created_at, updated_at) "+
				"VALUES (?, ?, ?, ?, ?) ON CONFLICT(account_id) DO UPDATE SET tags = excluded.tags, "+
				"updated_at = excluded.updated_at",
			newID(), accountID, encodeWatchTags(normalized), now, now); err != nil {
			return fmt.Errorf("保存观察标签失败：%w", err)
		}
		removed := make([]string, 0, len(previous))
		for _, tag := range previous {
			if !containsString(normalized, tag) {
				removed = append(removed, tag)
			}
		}
		return dropWatchTags(ctx, tx, accountID, removed)
	})
	if err != nil {
		return nil, err
	}
	return normalized, nil
}

// SetStockWatchTags rewrites one watched stock's tags. Every name must be in the
// account's set: the settings page is where a tag is named.
func (w *Workspace) SetStockWatchTags(ctx context.Context, accountID, stockCode string, tags []string) error {
	normalized, err := normalizeWatchTags(tags)
	if err != nil {
		return err
	}
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	catalog, err := watchTagCatalog(ctx, db, accountID)
	if err != nil {
		return err
	}
	if err := watchTagsInCatalog(normalized, catalog); err != nil {
		return err
	}
	result, err := db.ExecContext(ctx,
		"UPDATE stock_watch SET tags = ? WHERE account_id = ? AND stock_code = ?",
		encodeWatchTags(normalized), accountID, strings.TrimSpace(stockCode))
	if err != nil {
		return fmt.Errorf("保存观察标签失败：%w", err)
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return notFoundf("这只股票不在观察里")
	}
	return nil
}

// normalizeWatchTags trims a tag set and checks it: at most
// domain.StockWatchTagLimit names of at most domain.StockWatchTagMaxChars
// characters, no repeats, and an empty set allowed.
func normalizeWatchTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > domain.StockWatchTagMaxChars {
			return nil, invalidf("单个观察标签不能超过 %d 个字", domain.StockWatchTagMaxChars)
		}
		if containsString(normalized, tag) {
			return nil, invalidf("观察标签不能重复")
		}
		if len(normalized) >= domain.StockWatchTagLimit {
			return nil, invalidf("最多 %d 个观察标签", domain.StockWatchTagLimit)
		}
		normalized = append(normalized, tag)
	}
	return normalized, nil
}

// watchTagsInCatalog reports whether every tag is one the account named.
func watchTagsInCatalog(tags, catalog []string) error {
	for _, tag := range tags {
		if !containsString(catalog, tag) {
			return invalidf("观察标签「%s」不在股票设置里", tag)
		}
	}
	return nil
}

// watchTagCatalog reads the account's tag names; a missing row is an empty set.
func watchTagCatalog(ctx context.Context, db *sql.DB, accountID string) ([]string, error) {
	return watchTagCatalogFrom(ctx, db, accountID)
}

// watchTagCatalogTx is watchTagCatalog inside a transaction.
func watchTagCatalogTx(ctx context.Context, tx *sql.Tx, accountID string) ([]string, error) {
	return watchTagCatalogFrom(ctx, tx, accountID)
}

func watchTagCatalogFrom(ctx context.Context, q rowQuerier, accountID string) ([]string, error) {
	var raw string
	err := q.QueryRowContext(ctx,
		"SELECT tags FROM stock_watch_tag_setting WHERE account_id = ?", accountID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取观察标签失败：%w", err)
	}
	return decodeWatchTags(raw), nil
}

// dropWatchTags takes the names in removed off every watch row of the account.
func dropWatchTags(ctx context.Context, tx *sql.Tx, accountID string, removed []string) error {
	if len(removed) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT id, tags FROM stock_watch WHERE account_id = ?", accountID)
	if err != nil {
		return fmt.Errorf("读取观察标签失败：%w", err)
	}
	type taggedWatch struct {
		id   string
		tags []string
	}
	var changed []taggedWatch
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return fmt.Errorf("读取观察标签失败：%w", err)
		}
		tags := decodeWatchTags(raw)
		kept := make([]string, 0, len(tags))
		for _, tag := range tags {
			if !containsString(removed, tag) {
				kept = append(kept, tag)
			}
		}
		if len(kept) != len(tags) {
			changed = append(changed, taggedWatch{id: id, tags: kept})
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("读取观察标签失败：%w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("读取观察标签失败：%w", err)
	}
	for _, watch := range changed {
		if _, err := tx.ExecContext(ctx,
			"UPDATE stock_watch SET tags = ? WHERE id = ?", encodeWatchTags(watch.tags), watch.id); err != nil {
			return fmt.Errorf("保存观察标签失败：%w", err)
		}
	}
	return nil
}

// encodeWatchTags is the stored form: a JSON array, empty rather than NULL.
func encodeWatchTags(tags []string) string {
	if len(tags) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

// decodeWatchTags reads the stored form; anything unreadable is no tags.
func decodeWatchTags(raw string) []string {
	var stored []string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return []string{}
	}
	tags := make([]string, 0, len(stored))
	for _, tag := range stored {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}
