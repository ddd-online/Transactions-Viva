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
	"w.ref_price_milli, w.added_at, w.group_id, w.tags, w.gain_start_date, w.gain_start_price_milli"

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
		"SELECT "+stockWatchColumns+", COALESCE(g.name, ''), COUNT(n.id), COALESCE(MAX(n.note_date), '') "+
			"FROM stock_watch w LEFT JOIN stock_watch_note n "+
			"ON n.account_id = w.account_id AND n.stock_code = w.stock_code "+
			"LEFT JOIN stock_watch_group g "+
			"ON g.id = w.group_id AND g.account_id = w.account_id "+
			"WHERE w.account_id = ? GROUP BY w.id ORDER BY w.added_at DESC, w.rowid DESC", accountID)
	if err != nil {
		return nil, fmt.Errorf("读取观察列表失败：%w", err)
	}
	defer rows.Close()
	var watches []domain.StockWatch
	for rows.Next() {
		var watch domain.StockWatch
		var refPrice sql.NullInt64
		var gainStartPrice sql.NullInt64
		var tags string
		if err := rows.Scan(&watch.ID, &watch.AccountID, &watch.StockCode, &watch.StockName,
			&watch.Reason, &refPrice, &watch.AddedAt, &watch.GroupID, &tags,
			&watch.GainStartDate, &gainStartPrice, &watch.GroupName,
			&watch.NoteCount, &watch.LastNoteDate); err != nil {
			return nil, fmt.Errorf("读取观察列表失败：%w", err)
		}
		watch.Tags = decodeWatchTags(tags)
		if refPrice.Valid {
			value := refPrice.Int64
			watch.RefPriceMilli = &value
		}
		if gainStartPrice.Valid {
			value := gainStartPrice.Int64
			watch.GainStartPriceMilli = &value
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
// it was added at. groupName is what the dialog's group field holds: an empty
// name is the default group, and a name the account does not have yet creates
// the group — the way 待办's themes are created by naming them. Tags are added
// later, in the watch detail. refPriceMilli is nil when the quote feed had no
// price: the joined day's price is then unknown, never invented later. A gain
// start the person sets later carries its own close.
func (w *Workspace) AddStockWatch(ctx context.Context, accountID, stockCode, stockName, reason, groupName string, refPriceMilli *int64) (domain.StockWatch, error) {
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
	groupID, err := stockWatchGroupID(ctx, db, accountID, groupName)
	if err != nil {
		return domain.StockWatch{}, err
	}
	watch := domain.StockWatch{
		ID: newID(), AccountID: accountID, StockCode: stockCode, StockName: stockName,
		Reason: reason, GroupID: groupID, GroupName: strings.TrimSpace(groupName),
		RefPriceMilli: nil, AddedAt: nowUnix(),
	}
	if refPrice != nil {
		value := *refPriceMilli
		watch.RefPriceMilli = &value
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO stock_watch (id, account_id, stock_code, stock_name, reason, ref_price_milli, added_at, group_id, tags) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, '[]')",
		watch.ID, watch.AccountID, watch.StockCode, watch.StockName, watch.Reason,
		refPrice, watch.AddedAt, watch.GroupID); err != nil {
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

// UpdateStockWatchGainStart sets the day the card's gain starts and the close
// that anchors it. The day may be before the joined day; it cannot be in the
// future, and the anchor must be a real price.
func (w *Workspace) UpdateStockWatchGainStart(ctx context.Context, accountID, stockCode, date string, priceMilli int64) error {
	if _, ok := domain.ParseDiaryDate(date); !ok {
		return invalidf("起始日期要写成 YYYY-MM-DD")
	}
	if date > todayStockDate() {
		return invalidf("起始日期不能晚于今天")
	}
	if priceMilli <= 0 {
		return invalidf("起始日的收盘价要大于 0")
	}
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	result, err := db.ExecContext(ctx,
		"UPDATE stock_watch SET gain_start_date = ?, gain_start_price_milli = ? "+
			"WHERE account_id = ? AND stock_code = ?",
		date, priceMilli, accountID, stockCode)
	if err != nil {
		return fmt.Errorf("保存涨幅起始日期失败：%w", err)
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

// MoveStockWatchNote re-dates one day's note: the text moves to another day and
// the day it came from is left empty, so a note written on the wrong day is
// fixed instead of retyped. text is what the editor held when the move was
// asked for, which keeps an edit made just before changing the day. The target
// must be a day a save would accept and must not carry a note yet — one note per
// day, so moving onto a written day would fold two entries into one without
// saying so.
func (w *Workspace) MoveStockWatchNote(ctx context.Context, accountID, stockCode, fromDate, toDate, text string) error {
	if _, ok := domain.ParseDiaryDate(fromDate); !ok {
		return invalidf("日期要写成 YYYY-MM-DD")
	}
	if _, ok := domain.ParseDiaryDate(toDate); !ok {
		return invalidf("日期要写成 YYYY-MM-DD")
	}
	if fromDate == toDate {
		return invalidf("观察笔记已经在 %s 这一天", toDate)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return invalidf("观察笔记是空的，没有可改的日期")
	}
	if utf8.RuneCountInString(text) > domain.StockWatchNoteMaxChars {
		return invalidf("观察笔记最多 %d 个字", domain.StockWatchNoteMaxChars)
	}
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	addedAt, err := stockWatchAddedAt(ctx, db, accountID, stockCode)
	if err != nil {
		return err
	}
	if !domain.StockWatchNoteDateAllowed(unixToStockDate(addedAt), toDate, todayStockDate()) {
		return invalidf("观察笔记只能写在加入观察之后、今天及以前")
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		// The note has to be there before it can leave: the day being moved is
		// what names the row.
		var id string
		err := tx.QueryRowContext(ctx,
			"SELECT id FROM stock_watch_note WHERE account_id = ? AND stock_code = ? AND note_date = ?",
			accountID, stockCode, fromDate).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return notFoundf("这一天的观察笔记不存在")
		}
		if err != nil {
			return fmt.Errorf("读取观察笔记失败：%w", err)
		}
		var taken string
		err = tx.QueryRowContext(ctx,
			"SELECT id FROM stock_watch_note WHERE account_id = ? AND stock_code = ? AND note_date = ?",
			accountID, stockCode, toDate).Scan(&taken)
		switch {
		case err == nil:
			return invalidf("那天已经有观察笔记了，换一天再改")
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("读取观察笔记失败：%w", err)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE stock_watch_note SET note_date = ?, text = ?, updated_at = ? WHERE id = ?",
			toDate, text, nowUnix(), id); err != nil {
			return fmt.Errorf("改观察笔记日期失败：%w", err)
		}
		return nil
	})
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

// StockWatchGroups returns the account's custom groups in the order they were
// created. The default group is not one of them: it is where an empty group id
// points.
func (w *Workspace) StockWatchGroups(ctx context.Context, accountID string) ([]domain.StockWatchGroup, error) {
	db, err := w.dbHandle()
	if err != nil {
		return nil, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx,
		"SELECT id, account_id, name, created_at, updated_at FROM stock_watch_group "+
			"WHERE account_id = ? ORDER BY created_at ASC, rowid ASC", accountID)
	if err != nil {
		return nil, fmt.Errorf("读取观察分组失败：%w", err)
	}
	defer rows.Close()
	var groups []domain.StockWatchGroup
	for rows.Next() {
		var group domain.StockWatchGroup
		if err := rows.Scan(&group.ID, &group.AccountID, &group.Name,
			&group.CreatedAt, &group.UpdatedAt); err != nil {
			return nil, fmt.Errorf("读取观察分组失败：%w", err)
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

// MoveStockWatch puts a watched stock into another group; an empty group id is
// the default group.
func (w *Workspace) MoveStockWatch(ctx context.Context, accountID, stockCode, groupID string) error {
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	if groupID != "" {
		var exists string
		err := db.QueryRowContext(ctx,
			"SELECT id FROM stock_watch_group WHERE id = ? AND account_id = ?",
			groupID, accountID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return notFoundf("分组不存在")
		}
		if err != nil {
			return fmt.Errorf("读取观察分组失败：%w", err)
		}
	}
	result, err := db.ExecContext(ctx,
		"UPDATE stock_watch SET group_id = ? WHERE account_id = ? AND stock_code = ?",
		groupID, accountID, stockCode)
	if err != nil {
		return fmt.Errorf("移动观察股票失败：%w", err)
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return notFoundf("这只股票不在观察里")
	}
	return nil
}

// RenameStockWatchGroup rewrites a custom group's name.
func (w *Workspace) RenameStockWatchGroup(ctx context.Context, accountID, groupID, name string) (domain.StockWatchGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.StockWatchGroup{}, invalidf("写一个分组名")
	}
	if utf8.RuneCountInString(name) > domain.StockWatchGroupNameMaxChars {
		return domain.StockWatchGroup{}, invalidf("分组名最多 %d 个字", domain.StockWatchGroupNameMaxChars)
	}
	db, err := w.dbHandle()
	if err != nil {
		return domain.StockWatchGroup{}, err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return domain.StockWatchGroup{}, err
	}
	var taken string
	err = db.QueryRowContext(ctx,
		"SELECT id FROM stock_watch_group WHERE account_id = ? AND name = ? AND id <> ?",
		accountID, name, groupID).Scan(&taken)
	switch {
	case err == nil:
		return domain.StockWatchGroup{}, duplicatef("已经有同名分组")
	case !errors.Is(err, sql.ErrNoRows):
		return domain.StockWatchGroup{}, fmt.Errorf("读取观察分组失败：%w", err)
	}
	var group domain.StockWatchGroup
	err = db.QueryRowContext(ctx,
		"SELECT id, account_id, name, created_at, updated_at FROM stock_watch_group WHERE id = ? AND account_id = ?",
		groupID, accountID).
		Scan(&group.ID, &group.AccountID, &group.Name, &group.CreatedAt, &group.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.StockWatchGroup{}, notFoundf("分组不存在")
	}
	if err != nil {
		return domain.StockWatchGroup{}, fmt.Errorf("读取观察分组失败：%w", err)
	}
	if _, err := db.ExecContext(ctx,
		"UPDATE stock_watch_group SET name = ?, updated_at = ? WHERE id = ? AND account_id = ?",
		name, nowUnix(), groupID, accountID); err != nil {
		return domain.StockWatchGroup{}, fmt.Errorf("保存观察分组失败：%w", err)
	}
	group.Name = name
	group.UpdatedAt = nowUnix()
	return group, nil
}

// DeleteStockWatchGroup removes a custom group; its stocks fall back to the
// default group rather than going with it.
func (w *Workspace) DeleteStockWatchGroup(ctx context.Context, accountID, groupID string) error {
	db, err := w.dbHandle()
	if err != nil {
		return err
	}
	if _, err := stockAccountByID(ctx, db, accountID); err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE stock_watch SET group_id = '' WHERE account_id = ? AND group_id = ?",
			accountID, groupID); err != nil {
			return fmt.Errorf("移出观察分组失败：%w", err)
		}
		result, err := tx.ExecContext(ctx,
			"DELETE FROM stock_watch_group WHERE id = ? AND account_id = ?", groupID, accountID)
		if err != nil {
			return fmt.Errorf("删除观察分组失败：%w", err)
		}
		changed, _ := result.RowsAffected()
		if changed == 0 {
			return notFoundf("分组不存在")
		}
		return nil
	})
}

// stockWatchGroupID resolves a typed group name to its id, creating the group
// when the account does not have it yet. An empty name is the default group.
func stockWatchGroupID(ctx context.Context, db *sql.DB, accountID, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	if utf8.RuneCountInString(name) > domain.StockWatchGroupNameMaxChars {
		return "", invalidf("分组名最多 %d 个字", domain.StockWatchGroupNameMaxChars)
	}
	var id string
	err := db.QueryRowContext(ctx,
		"SELECT id FROM stock_watch_group WHERE account_id = ? AND name = ?", accountID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("读取观察分组失败：%w", err)
	}
	id = newID()
	now := nowUnix()
	if _, err := db.ExecContext(ctx,
		"INSERT INTO stock_watch_group (id, account_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		id, accountID, name, now, now); err != nil {
		return "", fmt.Errorf("保存观察分组失败：%w", err)
	}
	return id, nil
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
