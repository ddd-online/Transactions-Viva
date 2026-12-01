-- 观察列表：还没买、正在盯的股票。观察属于账户，与持仓互不排斥。
-- 一只股票在一个账户里只出现一次；观察笔记一天最多一条。
CREATE TABLE stock_watch (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  stock_code TEXT NOT NULL,
  stock_name TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  -- 加入当天的价格快照（厘）；当天取不到行情时为空，之后也不补记。
  ref_price_milli INTEGER,
  added_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_stock_watch_code ON stock_watch(account_id, stock_code);

CREATE TABLE stock_watch_note (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  stock_code TEXT NOT NULL,
  note_date TEXT NOT NULL,
  text TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_stock_watch_note_date
  ON stock_watch_note(account_id, stock_code, note_date);
