package settings

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"

	"transactions/internal/components/typography"
	"transactions/internal/icons"
)

// UpdateRelease is one GitHub release, as the page shows it.
type UpdateRelease struct {
	HasUpdate   bool
	Version     string
	DownloadURL string
	Digest      string
	Body        string
}

// UpdateProgress is one download sample from the shell.
type UpdateProgress struct {
	Percent int
	Speed   string
}

type updateTaskKind int

const (
	updateCheckKind updateTaskKind = iota
	updateDownloadKind
)

// updateResult is finished work handed from the task goroutine to the UI
// thread; the next settings paint applies it.
type updateResult struct {
	kind    updateTaskKind
	taskID  int
	release UpdateRelease
	path    string
	err     error
}

const (
	updateIdle        = "idle"
	updateChecking    = "checking"
	updateAvailable   = "available"
	updateNoUpdate    = "no-update"
	updateDownloading = "downloading"
	updateDownloaded  = "downloaded"
	updateFailed      = "failed"
)

// update is the 更新 group: one action at a time, release notes behind a
// button, and the download's own progress bar.
func (m *Model) update(c ui.C, spec Spec) {
	theme := c.Theme()
	metrics := theme.Metrics
	m.drainUpdateResults()
	if m.updateStatus == "" {
		m.updateStatus = updateIdle
	}

	percent, speed := m.updateProgress()
	ui.Column(c).FillWidth().Shrink(0).PadX(metrics.PadSurface).
		PadY(metrics.GapItem * 2).Gap(metrics.GapItem).Children(func() {
		switch m.updateStatus {
		case updateChecking:
			ui.Row(c).FillWidth().Items(ui.Center).Gap(metrics.GapItem).Children(func() {
				ui.Spinner(c)
				typography.Body(c, "正在检查更新…")
			})
		case updateNoUpdate:
			m.updateResultRow(c, true, "已是最新版本", m.checkedNote(spec), func() {
				if ui.Button(c, "重新检查").Outline().Clicked() {
					m.startUpdateCheck(spec.UpdateCheck, spec.UpdateInvalidate)
				}
			})
		case updateAvailable:
			m.updateResultRow(c, false, "发现新版本 v"+m.updateRelease.Version,
				"下载后直接安装，工作空间里的数据不受影响。", func() {
					if ui.Button(c, "查看更新内容").Outline().Clicked() {
						m.updateNotesOpen = true
					}
					if ui.Button(c, "下载更新").Clicked() {
						m.startUpdateDownload(spec.UpdateDownload, spec.UpdateInvalidate)
					}
				})
		case updateDownloading:
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Items(ui.Center).Gap(metrics.GapItem).Children(func() {
					typography.Body(c, "正在下载 v"+m.updateRelease.Version)
					ui.Spacer(c)
					typography.Caption(c, fmt.Sprintf("%d%%  %s", percent, speed)).Mono()
					if ui.Button(c, "取消下载").Ghost().Small().Clicked() {
						m.cancelUpdateDownload()
					}
				})
				ui.Progress(c, float32(percent)/100).FillWidth().Height(6)
			})
		case updateDownloaded:
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				m.updateResultRow(c, true, "下载完成", "安装程序已就绪，开始更新后应用会退出。", func() {
					if ui.Button(c, "查看更新内容").Outline().Clicked() {
						m.updateNotesOpen = true
					}
					if ui.Button(c, "开始更新").Clicked() {
						m.installUpdate(spec.UpdateInstall)
					}
				})
				ui.Row(c).FillWidth().Height(6).Radius(3).Background(theme.Success)
			})
		case updateFailed:
			m.updateResultRow(c, false, "更新失败", m.updateError, func() {
				// The retry is the only thing to do on a failed check, so it wears the
				// filled secondary the card's actions wear; the quiet outline stays for
				// the retry beside a finished check that has nothing to offer.
				if ui.Button(c, "重新检查").Secondary().Clicked() {
					m.startUpdateCheck(spec.UpdateCheck, spec.UpdateInvalidate)
				}
			})
		default:
			ui.Row(c).FillWidth().Items(ui.Center).Gap(metrics.GapItem).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					typography.Body(c, "检查更新")
					typography.Caption(c, "从 GitHub 的发布页获取最新版本。")
				})
				if ui.Button(c, "检查更新").Secondary().Clicked() {
					m.startUpdateCheck(spec.UpdateCheck, spec.UpdateInvalidate)
				}
			})
		}
	})
}

// checkedNote is the quiet line under 已是最新版本: the version this copy is, and
// when the answer was fetched. A re-check that finds nothing new changes no word of
// the title, so the time is what says it ran.
func (m *Model) checkedNote(spec Spec) string {
	note := "当前版本 " + spec.UpdateVersion
	if m.updateCheckedAt.IsZero() {
		return note
	}
	return note + " · 最后检查 " + m.updateCheckedAt.Format("2006-01-02 15:04")
}

// updateResultRow lays out a state with a leading success mark and its actions.
// Green means finished; it is not a second accent colour.
func (m *Model) updateResultRow(c ui.C, success bool, title, note string, actions func()) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Items(ui.Center).Gap(theme.Metrics.GapItem).Children(func() {
		if success {
			ui.Icon(c, icons.CircleCheck).Size(18, 18).Shrink(0).Color(theme.Success)
		}
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			text := typography.Body(c, title)
			if success {
				text.Color(theme.Success)
			} else if title == "更新失败" {
				text.Color(theme.Danger)
			}
			typography.Caption(c, note).MaxLines(2)
		})
		ui.Row(c).Shrink(0).Items(ui.Center).Gap(8).Children(actions)
	})
}

// beginUpdateTask cancels the previous task and returns the new task's context
// and id.
func (m *Model) beginUpdateTask() (context.Context, int) {
	m.cancelUpdateTask()
	m.updateTaskID++
	id := m.updateTaskID
	ctx, cancel := context.WithCancel(m.updateCtx)
	m.updateTaskCancel = cancel
	return ctx, id
}

func (m *Model) startUpdateCheck(check func(context.Context) (UpdateRelease, error), invalidate func()) {
	if check == nil {
		return
	}
	ctx, id := m.beginUpdateTask()
	m.updateStatus = updateChecking
	m.updateError = ""
	go func() {
		release, err := check(ctx)
		m.finishUpdate(updateResult{kind: updateCheckKind, taskID: id, release: release, err: err}, invalidate)
	}()
}

func (m *Model) startUpdateDownload(download func(context.Context, string, string, func(UpdateProgress)) (string, error), invalidate func()) {
	if download == nil || m.updateRelease.DownloadURL == "" {
		return
	}
	ctx, id := m.beginUpdateTask()
	m.updateStatus = updateDownloading
	m.updateError = ""
	m.setUpdateProgress(0, "")
	url, digest := m.updateRelease.DownloadURL, m.updateRelease.Digest
	go func() {
		path, err := download(ctx, url, digest, func(progress UpdateProgress) {
			m.reportUpdateProgress(progress, invalidate)
		})
		m.finishUpdate(updateResult{kind: updateDownloadKind, taskID: id, path: path, err: err}, invalidate)
	}()
}

// cancelUpdateTask cancels the running check or download; its late result is
// ignored by the task id.
func (m *Model) cancelUpdateTask() {
	if m.updateTaskCancel != nil {
		m.updateTaskCancel()
		m.updateTaskCancel = nil
	}
}

func (m *Model) cancelUpdateDownload() {
	m.cancelUpdateTask()
	m.updateTaskID++
	m.updateStatus = updateAvailable
	m.setUpdateProgress(0, "")
}

func (m *Model) installUpdate(install func(string) error) {
	if install == nil || m.updatePath == "" {
		return
	}
	if err := install(m.updatePath); err != nil {
		m.updateError = err.Error()
		m.toaster.Show(err.Error(), "", ui.ToastError)
		return
	}
	m.toaster.Show("正在启动安装程序", "", ui.ToastSuccess)
}

// finishUpdate hands finished work to the paint and wakes the window; it runs
// on the task goroutine, so it touches only the channel and the invalidator.
func (m *Model) finishUpdate(result updateResult, invalidate func()) {
	// Wait for the next settings paint; at app exit the lifetime context ends
	// and the result is dropped with the process.
	select {
	case m.updateResults <- result:
	case <-m.updateCtx.Done():
	}
	if invalidate != nil {
		invalidate()
	}
}

// drainUpdateResults applies work that finished since the last paint.
func (m *Model) drainUpdateResults() {
	for {
		select {
		case result := <-m.updateResults:
			m.applyUpdateResult(result)
		default:
			return
		}
	}
}

func (m *Model) applyUpdateResult(result updateResult) {
	if result.taskID != m.updateTaskID {
		return
	}
	switch result.kind {
	case updateCheckKind:
		m.updateCheckedAt = time.Now()
		if result.err != nil {
			m.updateStatus = updateFailed
			m.updateError = result.err.Error()
			return
		}
		m.updateRelease = result.release
		m.updateError = ""
		if result.release.HasUpdate {
			m.updateStatus = updateAvailable
		} else {
			m.updateStatus = updateNoUpdate
		}
	case updateDownloadKind:
		if result.err != nil {
			m.updateStatus = updateFailed
			m.updateError = result.err.Error()
			m.setUpdateProgress(0, "")
			return
		}
		m.updateStatus = updateDownloaded
		m.updatePath = result.path
		m.updateError = ""
		m.setUpdateProgress(100, "")
	}
}

// CancelUpdate stops any update work; the shell calls it when the app exits.
// Leaving 设置 does not call it, so a download keeps running.
func (m *Model) CancelUpdate() {
	m.cancelUpdateTask()
	if m.updateCancel != nil {
		m.updateCancel()
	}
	m.updateTaskID++
}

func (m *Model) reportUpdateProgress(progress UpdateProgress, invalidate func()) {
	percent := progress.Percent
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	m.updateMu.Lock()
	m.updatePercent = percent
	if progress.Speed != "" {
		m.updateSpeed = progress.Speed
	}
	m.updateMu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

func (m *Model) setUpdateProgress(percent int, speed string) {
	m.updateMu.Lock()
	m.updatePercent = percent
	m.updateSpeed = speed
	m.updateMu.Unlock()
}

func (m *Model) updateProgress() (int, string) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()
	return m.updatePercent, m.updateSpeed
}

// updateNotesModal shows the release body. It is a separate modal so the
// download state stays readable behind it.
func (m *Model) updateNotesModal(c ui.C) {
	title := "更新内容"
	if m.updateRelease.Version != "" {
		title += " · v" + m.updateRelease.Version
	}
	ui.Modal(c, &m.updateNotesOpen, title, ui.ModalSpec{Width: 640}, func() {
		blocks := releaseBlocks(m.updateRelease.Body)
		if len(blocks) == 0 {
			typography.Body(c, "这次发布没有填写更新内容。").Muted()
			return
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, block := range blocks {
				if block.heading {
					typography.BodyStrong(c, block.text)
				} else {
					ui.Wrap(c, block.text)
				}
			}
		})
	}, func() {
		if ui.Button(c, "关闭").Outline().Clicked() {
			m.updateNotesOpen = false
		}
	})
}

type releaseBlock struct {
	text    string
	heading bool
}

var markdownLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)

// releaseBlocks turns GitHub-flavoured Markdown into readable plain blocks:
// headings keep their emphasis, links keep their address, and the markers that
// a TextView cannot honour are dropped rather than shown raw.
func releaseBlocks(body string) []releaseBlock {
	var blocks []releaseBlock
	var current strings.Builder
	flush := func() {
		text := strings.TrimSpace(current.String())
		if text != "" {
			blocks = append(blocks, releaseBlock{text: text})
		}
		current.Reset()
	}
	for _, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "#") {
			flush()
			text := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if text != "" {
				blocks = append(blocks, releaseBlock{text: cleanReleaseText(text), heading: true})
			}
			continue
		}
		line = strings.TrimPrefix(line, "- ")
		line = strings.TrimPrefix(line, "* ")
		line = markdownLink.ReplaceAllString(line, "$1（$2）")
		line = cleanReleaseText(line)
		if line == "" {
			continue
		}
		if current.Len() > 0 {
			current.WriteString("\n")
		}
		current.WriteString(line)
	}
	flush()
	return blocks
}

func cleanReleaseText(text string) string {
	replacer := strings.NewReplacer("**", "", "__", "", "`", "", "~~", "")
	return strings.TrimSpace(replacer.Replace(text))
}
