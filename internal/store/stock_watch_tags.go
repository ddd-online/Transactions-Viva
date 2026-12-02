package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"transactions/internal/domain"
)

// SetStockWatchTags rewrites one watched stock's tags. The names are free text:
// the watch detail is where they are entered, so there is no account-wide set to
// check them against.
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
