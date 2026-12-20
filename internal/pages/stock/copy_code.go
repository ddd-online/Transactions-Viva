package stock

import (
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
)

// copyableCode is a stock's code as the quiet mono caption it already is, with
// one extra: the pointer resting on it turns it the accent colour, and a press
// puts the code on the clipboard and says so in the page's toasts. Nothing
// changes at rest, so a row reads the same whether or not its code is a target.
// The toaster may be nil, as it is for a panel a test drives on its own.
func copyableCode(code string, toaster *ui.Toaster) {
	copyable(code, toaster, func(code string) ui.Box {
		return typography.Caption(code).Mono()
	})
}

// copyableFigure is the same target at the header's size: a watched stock with
// no name yet shows its code as the 44px band's title, and that title still
// copies.
func copyableFigure(code string, toaster *ui.Toaster) {
	copyable(code, toaster, func(code string) ui.Box {
		return typography.Figure(code)
	})
}

// copyable paints one copy target: the text at rest, the accent under the
// pointer, the code on the clipboard after a press.
func copyable(code string, toaster *ui.Toaster, text func(string) ui.Box) {
	if strings.TrimSpace(code) == "" {
		text(code)
		return
	}
	label := text(code).Shrink(0)
	label.HitWith(ui.ID(), "复制股票代码 "+code, gfx.HitOptions{
		Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
		Description: "把股票代码复制到剪贴板",
	})
	label.Hover(ui.Look{}.Color(ui.PageTheme().Primary))
	if !label.Clicked() {
		return
	}
	copyStockCode(code, toaster)
}

// copyStockCode puts a stock's code on the clipboard and reports the result in
// the page's toasts. Every way to copy a code ends here, whether the press
// landed on the code itself or on a row's context menu. The toaster may be nil,
// as it is for a panel a test drives on its own: the copy still happens.
func copyStockCode(code string, toaster *ui.Toaster) {
	err := ui.SetClipboardText(code)
	if toaster == nil {
		return
	}
	if err != nil {
		toaster.Show("复制股票代码失败："+err.Error(), "", ui.ToastError)
		return
	}
	toaster.Show("已复制股票代码 "+code, "", ui.ToastSuccess)
}
