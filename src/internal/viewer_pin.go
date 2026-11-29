package internal

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/junjieliang672/marmota/src/internal/common"
)

// The preview shows what the keyboard is on: in the files the cursor's file,
// in the Sessions box or the Ask box their session, and the other sessions
// while the keyboard is away from Marmota (preview_follow.go).
//
// V pins the preview to the kind it shows as V is pressed, and V again lets
// go (the user, 2026-11-29). In the files that is the file preview: it stays
// the cursor's file when the keyboard leaves. In the Sessions box it is the
// session: the preview keeps showing the session the box is on while you
// browse files. Pinned, the preview changes kind for nothing. W, or the
// session ending, unpins a session.

// viewerPinned reports whether the preview shows the pinned session rather
// than the cursor's file.
func (m *model) viewerPinned() bool {
	return m.dock.pinned && m.fileModel.filePreview.IsOpen()
}

// filePreviewPinned reports whether the preview is pinned to the cursor's
// file.
func (m *model) filePreviewPinned() bool {
	return m.dock.filePinned && m.fileModel.filePreview.IsOpen()
}

func (m *model) togglePinViewer() tea.Cmd {
	if m.dock.pinned || m.dock.filePinned {
		m.unpinViewer()
		return m.requestFilePreviewRender(true)
	}
	if !m.fileModel.filePreview.IsOpen() {
		m.flashClaude("The preview is hidden: " + firstKey(common.Hotkeys.ToggleFilePreviewPanel) + " shows it")
		return nil
	}
	if m.focusPanel == dockSessionsFocus {
		if m.sessions.list.NewSelected() || m.sessions.list.SelectedID() == "" {
			m.flashClaude("Pick a session to pin")
			return nil
		}
		m.dock.pinned = true
		m.leaveDockSessions()
		return m.sessionsSelectionChanged()
	}
	m.dock.filePinned = true
	m.fileModel.filePreview.SetPinned(true)
	return m.requestFilePreviewRender(true)
}

// unpinViewer gives the preview back to what the keyboard is on.
func (m *model) unpinViewer() {
	m.dock.pinned, m.dock.filePinned = false, false
	m.fileModel.filePreview.SetPinned(false)
	if m.focusPanel != dockSessionsFocus && m.focusPanel != dockAskFocus {
		m.forgetClaudeQuestion()
	}
}

// keepViewerPin unpins the Viewer when its session is gone.
func (m *model) keepViewerPin() {
	if !m.dock.pinned {
		return
	}
	if s, ok := m.selectedSession(); !ok || !s.Live {
		m.unpinViewer()
	}
}
