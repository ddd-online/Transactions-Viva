package notes

// A note edit is one change to the open note, and every part of the note that
// has to move with it — the undo step, the caret, the block offsets, the cached
// body layout, the selected picture and the save state — settles in one place.
// The page declares what changes; it never sequences the aftermath itself.

// settle is what every edit leaves behind: the caret on a text block, the block
// offsets back in step with the text, the cached body layout dropped, the
// selected picture cleared and the note marked dirty.
func (m *Model) settle() {
	m.moveCaretToText()
	m.draft.document.sync()
	m.bodyLayout = bodyLayout{}
	m.selectedImage = -1
	m.edited()
}

// edit runs one structural edit: a new undo step, the change, then settle.
func (m *Model) edit(change func()) {
	m.draft.step()
	change()
	m.settle()
}

// typeEdit runs one typing edit: it folds into the open undo step, then settles
// like any other edit.
func (m *Model) typeEdit(change func()) {
	m.draft.edit()
	change()
	m.settle()
}

// metaEdit runs an edit that changes a block's shape or a link but not the
// note's text: a new undo step, the change, the cached layout dropped and the
// note dirtied. There is no caret work, because no text moved.
func (m *Model) metaEdit(change func()) {
	m.draft.step()
	change()
	m.bodyLayout = bodyLayout{}
	m.selectedImage = -1
	m.edited()
}

// previewEdit is an input method's edit: it changes the text without an undo
// step (the composition owns its own history) and drops the layout, because a
// preedit can shrink after a longer one.
func (m *Model) previewEdit(change func()) {
	change()
	m.bodyLayout = bodyLayout{}
}
