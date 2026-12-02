-- 观察分组：把观察列表按自己的方式分开。没有分组的一律算「默认分组」——
-- 那一档是虚拟的，不落库：group_id 为空就是它。
CREATE TABLE stock_watch_group (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_stock_watch_group_name ON stock_watch_group(account_id, name);

ALTER TABLE stock_watch ADD COLUMN group_id TEXT NOT NULL DEFAULT '';
