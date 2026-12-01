package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"transactions/internal/domain"
)

// stockWatchColumns selects one watchlist row without its note aggregates.
const stockWatchColumns = "w.id, w.account_id, w.stock_code, w.stock_name, w.reason, " +
	"w.ref_price_milli, w.added_at"

// StockWatches returns the account's watchlist, newest first, each row carrying
// how many notes it has and the last day one was written.
func (w *Workspace) StockWatches(ctx context.Context, accountID string) ([]domain.StockWatch, error) {
	db, err := w.dbHandle()
	if err != nil {
		return nil, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx,
		"SELECT "+stockWatchColumns+", COUNT(n.id), COALESCE(MAX(n.note_date), '') "+
			"FROM stock_watch w LEFT JOIN stock_watch_note n "+
			"ON n.account_id = w.account_id AND n.stock_code = w.stock_code "+
			"WHERE w.account_id = ? GROUP BY w.id ORDER BY w.added_at DESC, w.rowid DESC", accountID)
	if err != nil {
		return nil, fmt.Errorf("读取观察列表失败：%w", err)
	}
	defer rows.Close()
	var watches []domain.StockWatch
	for rows.Next() {
		var watch domain.StockWatch
		var refPrice sql.NullInt64
		if err := rows.Scan(&watch.ID, &watch.AccountID, &watch.StockCode, &watch.StockName,
			&watch.Reason, &refPrice, &watch.AddedAt, &watch.NoteCount, &watch.LastNoteDate); err != nil {
			return nil, fmt.Errorf("读取观察列表失败：%w", err)
		}
		if refPrice.Valid {
			value := refPrice.Int64
			watch.RefPriceMilli = &value
		}
		watches = append(watches, watch)
	}
	return watches, rows.Err()
}

// StockWatchNotes returns one watched stock's notes, newest day first.
func (w *Workspace) StockWatchNotes(ctx context.Context, accountID, stockCode string) ([]domain.StockWatchNote, error) {
	db, err := w.dbHandle()
	if err != nil {
		return nil, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx,
		"SELECT id, account_id, stock_code, note_date, text, created_at, updated_at "+
			"FROM stock_watch_note WHERE account_id = ? AND stock_code = ? "+
			"ORDER BY note_date DESC, created_at DESC", accountID, stockCode)
	if err != nil {
		return nil, fmt.Errorf("读取观察笔记失败：%w", err)
	}
	defer rows.Close()
	var notes []domain.StockWatchNote
	for rows.Next() {
		var note domain.StockWatchNote
		if err := rows.Scan(&note.ID, &note.AccountID, &note.StockCode, &note.NoteDate,
			&note.Text, &note.CreatedAt, &note.UpdatedAt); err != nil {
			return nil, fmt.Errorf("读取观察笔记失败：%w", err)
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

// AddStockWatch puts a stock on the account's watchlist and records the price
// it was added at. refPriceMilli is nil when the quote feed had no price: the
// window since joining is then unknown for good, never invented later.
func (w *Workspace) AddStockWatch(ctx context.Context, accountID, stockCode, stockName, reason string, refPriceMilli *int64) (domain.StockWatch, error) {
	stockCode = strings.TrimSpace(stockCode)
	stockName = strings.TrimSpace(stockName)
	reason = strings.TrimSpace(reason)
	if !domain.IsValidStockCode(stockCode) {
		return domain.StockWatch{}, invalidf("股票代码要写成 6 位数字，例如 600519")
	}
	if utf8.RuneCountInString(reason) > domain.StockWatchReasonMaxChars {
		return domain.StockWatch{}, invalidf("关注理由最多 %d 个字", domain.StockWatchReasonMaxChars)
	}
	db, err := w.dbHandle()
	if err != nil {
		return domain.StockWatch{}, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return domain.StockWatch{}, err
	}
	var existing string
	err = db.QueryRowContext(ctx,
		"SELECT id FROM stock_watch WHERE account_id = ? AND stock_code = ?", accountID, stockCode).Scan(&existing)
	switch {
	case err == nil:
		return domain.StockWatch{}, duplicatef("这只股票已经在观察里")
	case !errors.Is(err, sql.ErrNoRows):
		return domain.StockWatch{}, fmt.Errorf("读取观察列表失败：%w", err)
	}
	var refPrice any
	if refPriceMilli != nil && *refPriceMilli > 0 {
		refPrice = *refPriceMilli
	}
	watch := domain.StockWatch{
		ID: newID(), AccountID: accountID, StockCode: stockCode, StockName: stockName,
		Reason: reason, RefPriceMilli: nil, AddedAt: nowUnix(),
	}
	if refPrice != nil {
		value := *refPriceMilli
		watch.RefPriceMilli = &value
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO stock_watch (id, account_id, stock_code, stock_name, reason, ref_price_milli, added_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		watch.ID, watch.AccountID, watch.StockCode, watch.StockName, watch.Reason,
		refPrice, watch.AddedAt); err != nil {
		return domain.StockWatch{}, fmt.Errorf("保存观察失败：%w", err)
	}
	return watch, nil
}

// UpdateStockWatchReason rewrites the one sentence that says why the stock is
// on the list.
func (w *Workspace) UpdateStockWatchReason(ctx context.Context, accountID, stockCode, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > domain.StockWatchReasonMaxChars {
		return invalidf("关注理由最多 %d 个字", domain.StockWatchReasonMaxChars)
	}
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	result, err := db.ExecContext(ctx,
		"UPDATE stock_watch SET reason = ? WHERE account_id = ? AND stock_code = ?",
		reason, accountID, stockCode)
	if err != nil {
		return fmt.Errorf("保存关注理由失败：%w", err)
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return notFoundf("这只股票不在观察里")
	}
	return nil
}

// RemoveStockWatch drops the stock and every note written about it: the list is
// a light "what I am watching", and notes for a stock nobody watches are debris.
func (w *Workspace) RemoveStockWatch(ctx context.Context, accountID, stockCode string) error {
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM stock_watch_note WHERE account_id = ? AND stock_code = ?",
			accountID, stockCode); err != nil {
			return fmt.Errorf("删除观察笔记失败：%w", err)
		}
		result, err := tx.ExecContext(ctx,
			"DELETE FROM stock_watch WHERE account_id = ? AND stock_code = ?", accountID, stockCode)
		if err != nil {
			return fmt.Errorf("移除观察失败：%w", err)
		}
		changed, _ := result.RowsAffected()
		if changed == 0 {
			return notFoundf("这只股票不在观察里")
		}
		return nil
	})
}

// SaveStockWatchNote writes one day's note; an empty text deletes that day, so
// clearing the box and saving means the day was never written.
func (w *Workspace) SaveStockWatchNote(ctx context.Context, accountID, stockCode, noteDate, text string) (domain.StockWatchNote, error) {
	if _, ok := domain.ParseDiaryDate(noteDate); !ok {
		return domain.StockWatchNote{}, invalidf("日期要写成 YYYY-MM-DD")
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > domain.StockWatchNoteMaxChars {
		return domain.StockWatchNote{}, invalidf("观察笔记最多 %d 个字", domain.StockWatchNoteMaxChars)
	}
	db, err := w.dbHandle()
	if err != nil {
		return domain.StockWatchNote{}, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return domain.StockWatchNote{}, err
	}
	addedAt, err := stockWatchAddedAt(ctx, db, accountID, stockCode)
	if err != nil {
		return domain.StockWatchNote{}, err
	}
	if !domain.StockWatchNoteDateAllowed(unixToStockDate(addedAt), noteDate, todayStockDate()) {
		return domain.StockWatchNote{}, invalidf("观察笔记只能写在加入观察之后、今天及以前")
	}
	if text == "" {
		if _, err := db.ExecContext(ctx,
			"DELETE FROM stock_watch_note WHERE account_id = ? AND stock_code = ? AND note_date = ?",
			accountID, stockCode, noteDate); err != nil {
			return domain.StockWatchNote{}, fmt.Errorf("删除观察笔记失败：%w", err)
		}
		return domain.StockWatchNote{}, nil
	}
	now := nowUnix()
	note := domain.StockWatchNote{
		ID: newID(), AccountID: accountID, StockCode: stockCode, NoteDate: noteDate,
		Text: text, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO stock_watch_note (id, account_id, stock_code, note_date, text, created_at, updated_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(account_id, stock_code, note_date) "+
			"DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at",
		note.ID, accountID, stockCode, noteDate, text, now, now); err != nil {
		return domain.StockWatchNote{}, fmt.Errorf("保存观察笔记失败：%w", err)
	}
	return note, nil
}

// DeleteStockWatchNote removes one day's note.
func (w *Workspace) DeleteStockWatchNote(ctx context.Context, accountID, stockCode, noteDate string) error {
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	result, err := db.ExecContext(ctx,
		"DELETE FROM stock_watch_note WHERE account_id = ? AND stock_code = ? AND note_date = ?",
		accountID, stockCode, noteDate)
	if err != nil {
		return fmt.Errorf("删除观察笔记失败：%w", err)
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return notFoundf("这一天的观察笔记不存在")
	}
	return nil
}

// stockWatchAddedAt is when the stock joined the list; a code outside the list
// cannot carry a note.
func stockWatchAddedAt(ctx context.Context, db *sql.DB, accountID, stockCode string) (int64, error) {
	var addedAt int64
	err := db.QueryRowContext(ctx,
		"SELECT added_at FROM stock_watch WHERE account_id = ? AND stock_code = ?",
		accountID, stockCode).Scan(&addedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, notFoundf("这只股票不在观察里")
	}
	if err != nil {
		return 0, fmt.Errorf("读取观察失败：%w", err)
	}
	return addedAt, nil
}
