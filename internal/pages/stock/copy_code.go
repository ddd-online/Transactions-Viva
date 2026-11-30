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
func copyableCode(c ui.C, code string, toaster *ui.Toaster) {
	if strings.TrimSpace(code) == "" {
		typography.Caption(c, code).Mono()
		return
	}
	label := typography.Caption(c, code).Mono().Shrink(0)
	label.HitWith(ui.ID(c), "复制股票代码 "+code, gfx.HitOptions{
		Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
		Description: "把股票代码复制到剪贴板",
	})
	label.Hover(ui.Look{}.Color(c.Theme().Primary))
	if !label.Clicked() {
		return
	}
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
