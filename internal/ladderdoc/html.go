package ladderdoc

import (
	"html"
	"strconv"
	"strings"
)

// HTML is the self-contained exported page. Writing it to disk and opening it
// belong to the shell; this function only builds the document.
func (d Document) HTML() string {
	ladder := d.Ladder
	var out strings.Builder
	out.WriteString(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>`)
	out.WriteString(html.EscapeString("连板天梯 · " + ladder.Date))
	out.WriteString(`</title>
<style>
:root{color-scheme:light dark;--paper:#fff;--card:#fafafa;--ink:#18181b;--muted:#646b76;--rule:#e4e4e7;--up:#b91c1c;--down:#0f6b34;--hot:#8a5a06;--accent:#1d4ed8}
@media (prefers-color-scheme:dark){:root{--paper:#18181b;--card:#27272a;--ink:#fafafa;--muted:#a1a1aa;--rule:rgba(250,250,250,.12);--up:#f87171;--down:#4ade80;--hot:#d9a04a;--accent:#2f5ce0}}
*{box-sizing:border-box}
html,body{margin:0;background:var(--paper);color:var(--ink)}
body{font:14px/1.6 -apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;padding:32px}
.sheet{max-width:1200px;margin:0 auto}
.masthead{display:flex;align-items:flex-start;justify-content:space-between;gap:20px;padding-bottom:16px;border-bottom:1px solid var(--rule)}
h1{margin:0;font-size:26px;line-height:1.2;letter-spacing:-.02em}
.date{margin:6px 0 0;color:var(--muted);font-variant-numeric:tabular-nums}
.print{padding:4px 10px;border:1px solid var(--rule);border-radius:8px;background:transparent;color:var(--muted);font:inherit;cursor:pointer}
.print:hover{color:var(--ink)}
.summary{display:flex;flex-wrap:wrap;gap:8px 24px;margin:16px 0 0;padding:0;list-style:none}
.stat{display:flex;align-items:baseline;gap:6px}
.stat-label{font-size:12px;color:var(--muted)}
.stat-value{font-family:ui-monospace,Consolas,monospace;font-size:16px;font-weight:600;font-variant-numeric:tabular-nums}
.stat-note{font-family:ui-monospace,Consolas,monospace;font-size:11px;color:var(--muted)}
.boards{display:flex;flex-wrap:wrap;align-items:center;gap:6px 14px;margin:12px 0 0;font-size:12px;color:var(--muted)}
.board-items{display:flex;flex-wrap:wrap;gap:6px 14px}
.board em{font-style:normal;color:var(--ink)}
.hint{margin:10px 0 0;font-size:12px;color:var(--muted)}
.ladder{margin-top:8px}
.level{display:grid;grid-template-columns:112px minmax(0,1fr);gap:20px;padding:20px 0;border-top:1px solid var(--rule)}
.level-head{display:flex;flex-direction:column;gap:2px}
.level-num{font-family:ui-monospace,Consolas,monospace;font-size:22px;font-weight:600;line-height:1.1}
.level-unit{font-size:12px;color:var(--muted)}
.level-meta{margin:0;font-family:ui-monospace,Consolas,monospace;font-size:11px;color:var(--muted)}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(190px,1fr));gap:8px;margin:0;padding:0;list-style:none}
.card{padding:10px;border:1px solid var(--rule);border-radius:10px;background:var(--card);min-width:0}
.card.limit{background:color-mix(in srgb,var(--up) 6%,var(--card))}
.card.broken{border-style:dashed}
.card-top{display:flex;gap:8px;align-items:baseline}
.name{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:600}
.card.broken .name{color:var(--muted);font-weight:400}
.price{margin-left:auto;font-family:ui-monospace,Consolas,monospace;font-size:12px;font-variant-numeric:tabular-nums;white-space:nowrap}
.card.broken .price{color:var(--muted)}
.quote{display:flex;gap:8px;margin-top:2px;font-family:ui-monospace,Consolas,monospace;font-size:11px;color:var(--muted)}
.tags{display:flex;flex-wrap:wrap;align-items:center;gap:4px;margin-top:5px}
.board{font-size:11px;color:var(--muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.tag{padding:0 5px;border-radius:4px;font-size:11px;line-height:17px;white-space:nowrap}
.tag-word{color:var(--up);background:color-mix(in srgb,var(--up) 12%,transparent)}
.tag-hot{color:var(--hot);background:color-mix(in srgb,var(--hot) 12%,transparent)}
.tag-off{color:var(--muted);background:color-mix(in srgb,var(--muted) 12%,transparent)}
.tag-up{color:var(--up);background:color-mix(in srgb,var(--up) 12%,transparent);font-family:ui-monospace,Consolas,monospace}
.tag-down{color:var(--down);background:color-mix(in srgb,var(--down) 12%,transparent);font-family:ui-monospace,Consolas,monospace}
.tag-flat{color:var(--muted);background:color-mix(in srgb,var(--muted) 12%,transparent);font-family:ui-monospace,Consolas,monospace}
footer{margin-top:26px;padding-top:12px;border-top:1px solid var(--rule);font-size:11px;color:var(--muted);display:flex;justify-content:space-between;gap:12px}
.brand{font-family:ui-monospace,Consolas,monospace;letter-spacing:.08em}
@media (max-width:720px){body{padding:20px}.level{grid-template-columns:1fr;gap:8px}.level-head{flex-direction:row;flex-wrap:wrap;align-items:baseline;gap:2px 10px}.cards{grid-template-columns:repeat(auto-fill,minmax(160px,1fr))}footer{flex-direction:column}}
@media print{body{padding:0}.print{display:none}.card{break-inside:avoid}}
</style>
</head>
<body><main class="sheet">
`)
	out.WriteString(`<header class="masthead"><div><h1>连板天梯</h1><p class="date">`)
	out.WriteString(html.EscapeString(ladder.Date))
	out.WriteString(" · ")
	out.WriteString(html.EscapeString(weekday(ladder.Date)))
	out.WriteString(" · ")
	out.WriteString(html.EscapeString(d.StatusShort))
	out.WriteString(`</p></div><button class="print" type="button" onclick="window.print()">打印 / 存为 PDF</button></header>`)
	out.WriteString(d.summaryHTML())
	out.WriteString(d.boardsHTML())
	if d.PreviousMissing {
		out.WriteString(`<p class="hint">缺少前一交易日数据，断板与晋级率未计入。</p>`)
	}
	out.WriteString(`<div class="ladder">`)
	for _, rung := range d.Rungs {
		out.WriteString(rungHTML(rung))
	}
	out.WriteString(`</div>`)
	out.WriteString(d.footerHTML())
	out.WriteString(`</main></body></html>`)
	return out.String()
}

func (d Document) summaryHTML() string {
	var out strings.Builder
	out.WriteString(`<ul class="summary">`)
	out.WriteString(summaryItem("涨停", d.Summary.Limit, d.Summary.Previous))
	out.WriteString(summaryItem("空间板", d.Summary.MaxLevel, d.Summary.TopName))
	out.WriteString(summaryItem("晋级率", d.Summary.Rate, d.Summary.Promoted))
	out.WriteString(summaryItem("断板", d.Summary.Broken, ""))
	out.WriteString(`</ul>`)
	return out.String()
}

func summaryItem(label, value, note string) string {
	var out strings.Builder
	out.WriteString(`<li class="stat"><span class="stat-label">`)
	out.WriteString(html.EscapeString(label))
	out.WriteString(`</span><span class="stat-value">`)
	out.WriteString(html.EscapeString(value))
	out.WriteString(`</span>`)
	if note != "" {
		out.WriteString(`<span class="stat-note">`)
		out.WriteString(html.EscapeString(note))
		out.WriteString(`</span>`)
	}
	out.WriteString(`</li>`)
	return out.String()
}

func (d Document) boardsHTML() string {
	if len(d.Boards) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString(`<p class="boards"><span>板块</span><span class="board-items">`)
	for _, board := range d.Boards {
		out.WriteString(`<span class="board"><em>`)
		out.WriteString(html.EscapeString(board.Name))
		out.WriteString(`</em> `)
		out.WriteString(strconv.Itoa(board.Count))
		out.WriteString(`</span>`)
	}
	out.WriteString(`</span></p>`)
	return out.String()
}

func rungHTML(rung Rung) string {
	var out strings.Builder
	out.WriteString(`<section class="level"><header class="level-head"><span class="level-num">`)
	out.WriteString(strconv.Itoa(rung.Level))
	out.WriteString(`</span><span class="level-unit">板</span><p class="level-meta">`)
	meta := make([]string, 0, 3)
	if rung.Count > 0 {
		meta = append(meta, strconv.Itoa(rung.Count)+" 家")
	}
	if rung.Level > 1 && rung.RateLabel != "" {
		meta = append(meta, rung.RateLabel)
	}
	if rung.BrokenCount > 0 {
		meta = append(meta, "断 "+strconv.Itoa(rung.BrokenCount))
	}
	out.WriteString(html.EscapeString(strings.Join(meta, " · ")))
	out.WriteString(`</p></header><ul class="cards">`)
	for _, row := range rung.Rows {
		out.WriteString(cardHTML(row))
	}
	out.WriteString(`</ul></section>`)
	return out.String()
}

func cardHTML(row Row) string {
	class := "card limit"
	if row.Broken {
		class = "card broken"
	}
	var out strings.Builder
	out.WriteString(`<li class="` + class + `"><div class="card-top"><span class="name">`)
	out.WriteString(html.EscapeString(row.Name))
	out.WriteString(`</span>`)
	if row.Price != "" {
		out.WriteString(`<span class="price">` + html.EscapeString(row.Price) + `</span>`)
	}
	out.WriteString(`</div><div class="quote"><span>`)
	out.WriteString(html.EscapeString(row.Code))
	out.WriteString(`</span><span>`)
	out.WriteString(html.EscapeString(row.Seal))
	out.WriteString(`</span></div><div class="tags">`)
	if row.Board != "" {
		out.WriteString(`<span class="board">` + html.EscapeString(row.Board) + `</span>`)
	}
	for _, tag := range row.Tags() {
		style := tag.Kind.Style()
		out.WriteString(`<span class="tag tag-` + style.Class + `">` + html.EscapeString(tag.Text) + `</span>`)
	}
	out.WriteString(`</div></li>`)
	return out.String()
}

func (d Document) footerHTML() string {
	parts := []string{"数据来源：东方财富涨停股池", fetchedText(d.Ladder.FetchedAt) + " 抓取"}
	switch d.Freshness {
	case FreshTemporary:
		parts = append(parts, "盘中快照，15:00 后定稿", "价格为抓取时的价格")
	case FreshStale:
		parts = append(parts, "刷新失败，显示本地缓存", "价格为当天收盘价")
	case FreshCache:
		parts = append(parts, "本地缓存", "价格为当天收盘价")
	default:
		parts = append(parts, "收盘后定稿", "价格为当天收盘价")
	}
	var out strings.Builder
	out.WriteString(`<footer><p>`)
	out.WriteString(html.EscapeString(strings.Join(parts, " · ")))
	out.WriteString(`</p><p class="brand">TRANSACTIONS</p></footer>`)
	return out.String()
}
