package internal

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/internal/common"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

func pinKey(m *model) { pressKey(m, common.Hotkeys.PinViewer[0]) }

// previewText is the screen without its colors.
func previewText(m *model) string {
	return ansi.Strip(m.View())
}

// V pins the preview to the kind it shows: in the files, the cursor's file.
// It then stays the file preview when the keyboard leaves Marmota, where it
// would show the sessions, and in the Sessions box.
func TestVInTheFilesPinsTheFilePreview(t *testing.T) {
	m := followTestModel(t)
	pressKey(m, "esc")
	require.Equal(t, nonePanelFocus, m.focusPanel)
	setStatus(m, "s60", claudesession.StatusWorking)

	TeaUpdate(m, tea.BlurMsg{})
	cells, _ := m.previewCells()
	require.Len(t, cells, 1, "unpinned, the preview shows the sessions while the keyboard is away")
	TeaUpdate(m, tea.FocusMsg{})

	pinKey(m)
	assert.Equal(t, nonePanelFocus, m.focusPanel, "the keyboard stays in the files")
	assert.True(t, m.filePreviewPinned())
	assert.False(t, m.viewerPinned(), "no session is pinned")
	frame := m.fileModel.filePreview.RenderText("a file")
	assert.Contains(t, ansi.Strip(frame), "pinned")
	assert.Contains(t, ansi.Strip(frame), "V unpin", "its key at the foot, as the dock's boxes have")
	assert.Contains(t, frame, sgrFG(common.ClaudeAgentColor), "the pinned preview's frame is Claude's orange")

	TeaUpdate(m, tea.BlurMsg{})
	cells, _ = m.previewCells()
	assert.Empty(t, cells, "pinned, it stays the file preview")
	TeaUpdate(m, tea.FocusMsg{})
	toSessions(m)
	assert.False(t, m.previewShowsASession(), "in the Sessions box too")

	pressKey(m, "esc")
	pinKey(m)
	assert.False(t, m.filePreviewPinned(), "V again unpins")
	assert.NotContains(t, ansi.Strip(m.fileModel.filePreview.RenderText("a file")), "V unpin")
	toSessions(m)
	assert.True(t, m.previewShowsASession())
}

// With the keyboard in the files as it leaves Marmota, the preview shows
// the sessions in cells, were it one alone, and the cursor's file again
// when the keyboard is back: nothing in the files or the Sessions box moved.
func TestThePreviewShowsTheSessionsWhenTheKeyboardLeavesTheFiles(t *testing.T) {
	m := followTestModel(t)
	selected := m.sessions.list.SelectedID()
	pressKey(m, "esc")
	require.Equal(t, nonePanelFocus, m.focusPanel)
	require.False(t, m.previewShowsASession())

	TeaUpdate(m, tea.BlurMsg{})
	cells, _ := m.previewCells()
	require.Len(t, cells, 1, "the latest to do something, when none stands out")
	assert.Equal(t, "s50", cells[0].ID)
	rows := previewRows(t, m)
	assert.Contains(t, rows[len(rows)-1], "ime hold tests", "drawn where the file preview was")

	setStatus(m, "s60", claudesession.StatusWorking)
	setStatus(m, "s70", claudesession.StatusWaiting)
	cells, _ = m.previewCells()
	assert.Len(t, cells, 2, "a cell each for those that work or need you")

	TeaUpdate(m, tea.FocusMsg{})
	cells, _ = m.previewCells()
	assert.Empty(t, cells)
	assert.Equal(t, nonePanelFocus, m.focusPanel, "the keyboard is in the files, as it was")
	assert.False(t, m.previewShowsASession(), "and the preview is the cursor's file again")
	assert.Equal(t, selected, m.sessions.list.SelectedID(), "the Sessions box went nowhere")
}

func TestVInTheSessionsBoxPinsTheSelectedOneAndGoesBackToTheFiles(t *testing.T) {
	m := dockTestModel(t)
	m.fileModel.filePreview.SetOpen(true)
	m.setFilePreviewPanelSize()
	toSessions(m)
	pressKey(m, "j")
	picked := m.sessions.list.SelectedID()

	pinKey(m)

	assert.Equal(t, nonePanelFocus, m.focusPanel)
	assert.True(t, m.viewerPinned())
	s, _ := m.claude.snapshot.Find(picked)
	screen := previewText(m)
	assert.Contains(t, screen, s.DisplayTitle())
	assert.Contains(t, screen, "pinned")
	assert.Contains(t, screen, "V unpin", "its key at the foot, as the dock's boxes have")
	assert.True(t, m.sessionsShown(), "its conversation and questions are read while it shows")
	pinned := m.dockSessionPreview(m.fileModel.filePreview.GetWidth(), m.fileModel.filePreview.GetHeight())
	assert.Contains(t, pinned, sgrFG(common.ClaudeAgentColor), "the pinned preview's frame is Claude's orange")

	pinKey(m)
	assert.False(t, m.viewerPinned(), "V again unpins")
	assert.NotContains(t, previewText(m), "V unpin")
}

func TestWAndTheSessionEndingUnpin(t *testing.T) {
	m, _ := sessionFilesModel(t)
	toSessions(m)
	pinKey(m)
	require.True(t, m.viewerPinned())
	pressKey(m, common.Hotkeys.ShowSessionFiles[0])
	assert.False(t, m.viewerPinned(), "W: the preview shows the diffs")

	pressKey(m, common.Hotkeys.ShowSessionFiles[0])
	toSessions(m)
	pinKey(m)
	require.True(t, m.viewerPinned())
	id := m.sessions.list.SelectedID()
	for i := range m.claude.snapshot.Live {
		if m.claude.snapshot.Live[i].ID == id {
			m.claude.snapshot.Live[i].Live = false
		}
	}
	m.keepViewerPin()
	assert.False(t, m.viewerPinned(), "its session ended")
}

// sgrFG is how lipgloss starts text in color, to find it in a render.
func sgrFG(color string) string {
	out := lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render("x")
	return out[:strings.Index(out, "x")]
}
