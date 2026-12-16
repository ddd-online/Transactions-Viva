-- 东财涨停池响应的 qdate 永远是最新交易日；旧版本把它当成数据日期，历史交易日
-- 因此只存下了空标记。删除这些空标记，升级后按请求日期重新抓取。
DELETE FROM stock_limit_day WHERE status = 'empty';
