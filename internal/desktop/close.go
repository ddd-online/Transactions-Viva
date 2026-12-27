package desktop

import (
	"fmt"
	"math"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/config"
)

// requestClose is the window's close button. It applies the configured
// behavior: quit through the one exit flow, hide to the status area, or ask. A
// workspace that is not open yet exits through the same flow: there is no
// draft or database to wait for, so that path finishes without the exit layer.
func (m *Model) requestClose(allow func()) {
	if m.exiting() {
		return
	}
	if m.development {
		// The reload worker has no way to ask its host for a frame outside the
		// host's paint requests, so a prompt raised here would wait for an
		// unrelated repaint. Development closes immediately; the release build
		// applies the configured behavior below.
		_ = m.saveWindowBounds()
		allow()
		return
	}
	if m.config.WorkspaceDir == "" {
		m.requestExit(allow)
		return
	}
	switch m.config.CloseBehavior {
	case config.CloseQuit:
		m.requestExit(allow)
	case config.CloseTray:
		// Hiding is not leaving: keep the workspace and drafts alive. The
		// frame is written now so the next launch opens where this one was.
		_ = m.saveWindowBounds()
		if !m.hideToTray() {
			m.requestExit(allow)
		}
	default:
		m.closeAsk = true
		m.closeAllow = allow
		m.invalidate()
	}
}

// hideToTray hides the window when a status item exists to bring it back.
func (m *Model) hideToTray() bool {
	if !m.trayOK || m.window == nil || m.window.Closed() {
		return false
	}
	m.window.Hide()
	return true
}

// saveWindowBounds stores the content area for the next launch. While the
// window is hidden to the tray a failed write has nowhere to be reported; the
// exit flow reports it as a failed exit step instead.
func (m *Model) saveWindowBounds() error {
	if m.window == nil || m.window.Closed() {
		return nil
	}
	frame, ok := m.window.Frame()
	if !ok || frame.Width <= 0 || frame.Height <= 0 {
		return nil
	}
	if err := m.updateConfig(func(c *config.AppConfig) error {
		c.Width = int(math.Round(float64(frame.Width)))
		c.Height = int(math.Round(float64(frame.Height)))
		x, y := int(math.Round(float64(frame.X))), int(math.Round(float64(frame.Y)))
		c.X, c.Y = &x, &y
		return nil
	}); err != nil {
		return fmt.Errorf("保存窗口位置失败：%w", err)
	}
	return nil
}

// closeModal is the 每次询问 prompt the close button raises. Escaping it or
// pressing 取消 cancels the close; the pending allow is dropped.
func (m *Model) closeModal() {
	if !m.closeAsk {
		return
	}
	ui.Modal(&m.closeAsk, "关闭窗口", ui.ModalSpec{Width: 440}, func() {
		if m.trayOK {
			typography.CaptionParagraph("可在「设置 → 通用设置 → 关闭行为」里固定这个选择。", 2)
		} else {
			typography.CaptionParagraph("当前系统没有托盘，关闭会直接退出。可在「设置 → 通用设置 → 关闭行为」里固定这个选择。", 3)
		}
	}, func() {
		if ui.Button("取消").Secondary().Clicked() {
			m.closeAsk, m.closeAllow = false, nil
		}
		if m.trayOK && ui.Button("最小化到托盘").Secondary().Clicked() {
			m.closeAsk, m.closeAllow = false, nil
			_ = m.saveWindowBounds()
			m.hideToTray()
		}
		if ui.Button("退出应用").Danger().Clicked() {
			if allow := m.closeAllow; allow != nil {
				m.closeAsk, m.closeAllow = false, nil
				m.requestExit(allow)
			}
		}
	})
	if !m.closeAsk {
		m.closeAllow = nil
	}
}
