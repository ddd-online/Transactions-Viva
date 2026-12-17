package domain

// 观察列表：还没买、正在盯的股票。观察属于股票账户，与持仓互不排斥——
// 一只股票可以同时出现在观察列表和持仓里，卡片自己标「持仓中」，工具不强制搬家。

// StockWatchGroup 是观察列表里的一个自定义分组；「默认分组」不是一条记录，
// 组 id 为空就是它。
type StockWatchGroup struct {
	ID        string
	AccountID string
	Name      string
	CreatedAt int64
	UpdatedAt int64
}

// StockWatch 是观察列表里的一只股票。
type StockWatch struct {
	ID        string
	AccountID string
	StockCode string
	StockName string
	// GroupID 是所属分组的 id，空串就是默认分组。
	GroupID string
	// GroupName 是分组名，由分组现算，不落库。
	GroupName string
	// Reason 是把它放进观察的那句话，可空。
	Reason string
	// Tags 是这只股票带的观察标签，取自账户的观察标签集合；可以一个都没有。
	Tags []string
	// RefPriceMilli 是加入当天的价格快照（厘）；当天没有行情时为空，之后也不补记。
	RefPriceMilli *int64
	// GainStartDate 是涨幅起算的本地日期；空串表示从加入当天起算。
	// GainStartPriceMilli 是这一天（或之前最近一个交易日）的收盘价（厘），
	// 只有设置了 GainStartDate 才使用。
	GainStartDate       string
	GainStartPriceMilli *int64
	AddedAt             int64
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
	// StockWatchGroupNameMaxChars 是一个分组名的上限：短到能在 280px 的栏里一行放下。
	StockWatchGroupNameMaxChars = 20
	// StockWatchNoteMaxChars 与每日复盘同一个上限：一天一条的短记录。
	StockWatchNoteMaxChars = 500
	// StockWatchTagLimit 与 StockWatchTagMaxChars 跟交易标签一致；观察标签没有
	// 必须保留的那一个，集合本身也可以为空。
	StockWatchTagLimit    = 20
	StockWatchTagMaxChars = 8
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
