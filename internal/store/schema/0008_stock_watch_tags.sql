-- 观察标签：账户自己的一组标签，用来给正在盯的股票分类。
-- 与交易标签不同，它默认没有任何一个，也可以全部删掉。
CREATE TABLE stock_watch_tag_setting (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  tags TEXT NOT NULL DEFAULT '[]',
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_stock_watch_tag_setting_account
  ON stock_watch_tag_setting(account_id);

-- 一只观察股票可以带多个标签，存名字（与交易标签一样，不是外键）。
ALTER TABLE stock_watch ADD COLUMN tags TEXT NOT NULL DEFAULT '[]';
