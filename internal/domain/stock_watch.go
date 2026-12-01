package domain

// 观察列表：还没买、正在盯的股票。观察属于股票账户，与持仓互不排斥——
// 一只股票可以同时出现在观察列表和持仓里，卡片自己标「持仓中」，工具不强制搬家。

// StockWatch 是观察列表里的一只股票。
type StockWatch struct {
	ID        string
	AccountID string
	StockCode string
	StockName string
	// Reason 是把它放进观察的那句话，可空。
	Reason string
	// RefPriceMilli 是加入当天的价格快照（厘）；当天没有行情时为空，之后也不补记。
	RefPriceMilli *int64
	AddedAt       int64
	// NoteCount 与 LastNoteDate 由观察笔记现算，不落库。
	NoteCount    int
	LastNoteDate string
}

// StockWatchNote 是一只观察股票某一天的观察笔记；一天最多一条。
type StockWatchNote struct {
	ID        string
	AccountID string
	StockCode string
	NoteDate  string
	Text      string
	CreatedAt int64
	UpdatedAt int64
}

const (
	// StockWatchReasonMaxChars 是一句关注理由的上限。
	StockWatchReasonMaxChars = 100
	// StockWatchNoteMaxChars 与每日复盘同一个上限：一天一条的短记录。
	StockWatchNoteMaxChars = 500
)

// StockWatchNoteDateAllowed 报告 noteDate 能不能作为一条观察笔记的日期：
// 只能是真实的一天、不晚于今天，也不早于这只股票进入观察的那一天。
func StockWatchNoteDateAllowed(addedDate, noteDate, today string) bool {
	parsed, ok := ParseDiaryDate(noteDate)
	if !ok {
		return false
	}
	if noteDate > today {
		return false
	}
	added, ok := ParseDiaryDate(addedDate)
	if !ok {
		return false
	}
	return !parsed.Before(added)
}
