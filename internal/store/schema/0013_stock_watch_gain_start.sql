-- 观察卡片的涨幅起始日期与起始收盘价；起始日期为空表示从加入当天起算。
ALTER TABLE stock_watch ADD COLUMN gain_start_date TEXT NOT NULL DEFAULT '';
ALTER TABLE stock_watch ADD COLUMN gain_start_price_milli INTEGER;
