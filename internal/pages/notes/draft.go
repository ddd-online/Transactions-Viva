package notes

import (
	"time"

	"github.com/vivaui/viva/text"

	"transactions/internal/domain"
)

// draft owns the open note's save state and its undo history: whether there are
// unsaved edits, when the last edit happened, and the snapshots undo walks. The
// page only reports that an edit happened; grouping and saving are decided here.
type draft struct {
	document document

	phase    savePhase
	dirty    bool
	editedAt time.Time

	history  []snapshot
	histAt   time.Time
	histOpen bool

	// clock is the edit clock. The page sets it to the canvas clock so events
	// carry their dispatch time; tests replace it to control the window.
	clock func() time.Time
}

func newDraft() draft {
	return draft{document: newDocument(), clock: time.Now}
}

func (d *draft) now() time.Time {
	if d.clock != nil {
		return d.clock()
	}
	return time.Now()
}

// reset empties the draft, as closing or switching a workspace does.
func (d *draft) reset() {
	d.document.clear()
	d.phase, d.dirty = saveSaved, false
	d.editedAt = time.Time{}
	d.history, d.histAt, d.histOpen = nil, time.Time{}, false
}

// open clears the history for a newly opened note, keeping its document.
func (d *draft) open() {
	d.phase, d.dirty = saveSaved, false
	d.editedAt = time.Time{}
	d.history, d.histAt, d.histOpen = nil, time.Time{}, false
}

// touch marks an edit without recording a new undo step: a resize or an undo
// itself still has to be saved.
func (d *draft) touch() {
	at := d.now()
	d.phase, d.dirty = savePending, true
	d.editedAt = at
}

// edit marks a typing edit and folds it into the open undo step while the
// previous keystroke is within historyGroup; otherwise it starts a new step.
func (d *draft) edit() {
	at := d.now()
	d.phase, d.dirty = savePending, true
	d.editedAt = at
	if d.histOpen && at.Sub(d.histAt) < historyGroup {
		d.histAt = at
		return
	}
	d.push(at)
	d.histOpen = true
}

// step starts a new undo step at the edit time, so a structural edit never
// merges into the typing before it.
func (d *draft) step() {
	at := d.now()
	d.phase, d.dirty = savePending, true
	d.editedAt = at
	d.push(at)
	d.histOpen = false
}

// push records the document's state unconditionally.
func (d *draft) push(at time.Time) {
	if len(d.history) >= historyLimit {
		d.history = d.history[1:]
	}
	blocks := make([]domain.NoteBlock, len(d.document.blocks))
	copy(blocks, d.document.blocks)
	d.history = append(d.history, snapshot{
		text: d.document.editor.String(), blocks: blocks, sel: d.document.editor.Selection(),
	})
	d.histAt = at
}

// undo restores the last snapshot and reports whether one was left.
func (d *draft) undo() bool {
	if len(d.history) == 0 {
		return false
	}
	snap := d.history[len(d.history)-1]
	d.history = d.history[:len(d.history)-1]
	d.histOpen = false
	d.document.restore(snap.text, snap.blocks, snap.sel)
	d.touch()
	return true
}

// saved takes the blocks a successful write returned.
func (d *draft) saved(blocks []domain.NoteBlock) {
	d.phase, d.dirty = saveSaved, false
	d.document.relabel(blocks)
}

// failed keeps the draft for the next attempt.
func (d *draft) failed() { d.phase = saveFailed }

// The note's read surface: painting, hit-testing and the caret read the blocks,
// their text and offsets through these, so an edit is the only thing that names
// the document itself. Writes go through the edit functions.

func (d *draft) blocks() []domain.NoteBlock { return d.document.blocks }

func (d *draft) lines() []string { return d.document.lines }

func (d *draft) starts() []int { return d.document.starts }

func (d *draft) editor() *text.Editor { return d.document.editor }

func (d *draft) blockText(index int) string { return d.document.blockText(index) }

func (d *draft) blockStart(index int) int { return d.document.blockStart(index) }

func (d *draft) position(offset int) (int, int) { return d.document.position(offset) }
