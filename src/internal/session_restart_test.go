package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	variable "github.com/junjieliang672/marmota/src/config"
	"github.com/junjieliang672/marmota/src/internal/common"
	"github.com/junjieliang672/marmota/src/internal/ui/notify"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// R restarts the selected session: it exits, and is resumed as it ran in a
// new window shown beside Marmota with the keyboard in it. agy is given
// the model the session ran with, by the id --model takes, and Remote
// Control. What its prompt holds would be lost: then R asks first.
func TestRRestartsASessionInANewWindowBesideMarmota(t *testing.T) {
	ownTmux(t)
	m := newClaudeTestModel(t)
	wez := newFakeWezterm(t, marmotaTab())
	restoreSeams(t)
	starts, _ := fakeAgy(t)
	setForTest(t, &variable.MarmotaCacheDir, t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(variable.MarmotaCacheDir, agyModelsFile),
		[]byte("gemini-4-neon-high\tGemini 4 Neon (High)\ngemini-4-carbon-medium\tGemini 4 Carbon (Medium)\n"), 0o600))
	TeaUpdate(m, nil)
	if !m.toggleFooter {
		m.toggleFooterController()
	}
	dir := t.TempDir()
	s := claudesession.Session{ID: "0123abcd", Agent: agent.Antigravity, Title: "fix the build", Named: true,
		Cwd: dir, Live: true, Status: claudesession.StatusIdle, Model: "Gemini 4 Carbon (Medium)",
		RemoteControl: true}
	first, err := m.launchParkedAgent(dir, agyDriver{}.resumeCommand(s), agent.Antigravity, s.ID)
	require.NoError(t, err)
	waitForScreen(t, first, "? for shortcuts")

	// listed is what a listing of the sessions would make of tmux now.
	listed := func() int {
		t.Helper()
		panes, err := listTmuxPanes()
		require.NoError(t, err)
		require.Len(t, panes, 1, "one window: the old one closed")
		c, err := localTmux()
		require.NoError(t, err)
		windows, err := c.Windows()
		require.NoError(t, err)
		require.Len(t, windows, 1)
		assert.Equal(t, "ag-0123abcd", windows[0].Name)
		m.claude.panes = append(tabPanes(), panes...)
		s.TTY = panes[0].TTYName
		m.claude.snapshot.Live = []claudesession.Session{s}
		m.claude.loaded = true
		m.refreshSessionsList()
		toSessions(m)
		require.True(t, m.sessions.list.Select(s.ID))
		return panes[0].PaneID
	}
	restarted := func(n int) string {
		t.Helper()
		require.Eventually(t, func() bool { return len(startsOf(t, starts)) == n }, 10*time.Second,
			50*time.Millisecond)
		return startsOf(t, starts)[n-1]
	}
	require.Equal(t, first, listed())

	pressKey(m, common.Hotkeys.SessionRestart[0])
	assert.False(t, m.notifyModel.IsOpen(), "nothing would be lost: it doesn't ask")
	assert.Equal(t, "Restarted fix the build", m.claude.flash)
	got := restarted(2)
	assert.Contains(t, got, "--conversation 0123abcd")
	assert.Contains(t, got, "--remote-control", "Remote Control stays on")
	assert.Contains(t, got, "--model gemini-4-carbon-medium", "the model it ran with, by its id")
	assert.Equal(t, m.tmux.viewer, wez.active, "beside Marmota, the keyboard in it")
	second := m.tmux.lastLaunched
	waitForScreen(t, second, "? for shortcuts")
	require.Equal(t, second, listed())
	assert.NotEqual(t, first, second, "a new window")

	require.NoError(t, weztermSendText(second, "half"))
	waitForScreen(t, second, "> half")
	pressKey(m, common.Hotkeys.SessionRestart[0])
	require.True(t, m.notifyModel.IsOpen(), "what is typed would be lost: it asks")
	assert.Equal(t, notify.RestartSessionAction, m.notifyModel.GetConfirmAction())
	assert.Contains(t, ansi.Strip(m.View()), "Restart “fix the build”?")
	assert.Len(t, startsOf(t, starts), 2, "nothing until you say")
	pressKey(m, "enter")
	assert.Equal(t, "Restarted fix the build", m.claude.flash)
	restarted(3)
	waitForScreen(t, m.tmux.lastLaunched, "? for shortcuts")
	listed()
}

// R asks first about a session that replies or asks you something, and
// esc leaves it be. A session elsewhere, or with nothing to resume yet,
// isn't restarted from here.
func TestRAsksBeforeARestartLosesAReply(t *testing.T) {
	m := dockTestModel(t)
	toSessions(m)
	require.True(t, m.sessions.list.Select("s20"))
	calls := installFakeExec(t)

	pressKey(m, common.Hotkeys.SessionRestart[0])
	require.True(t, m.notifyModel.IsOpen())
	assert.Equal(t, notify.RestartSessionAction, m.notifyModel.GetConfirmAction())
	view := ansi.Strip(m.View())
	assert.Contains(t, view, "Restart “provider registry”?")
	assert.Contains(t, strings.Join(strings.Fields(view), " "), "It is replying")
	pressKey(m, "esc")
	assert.False(t, m.notifyModel.IsOpen())
	assert.Empty(t, m.claude.pendingRestart)
	assert.Empty(t, *calls, "nothing closed, nothing started")

	for _, c := range []struct {
		s    claudesession.Session
		want string
	}{
		{claudesession.Session{ID: "r", Title: "far", Live: true, Host: "gpu-1"}, "far runs on gpu-1: restart it there"},
		{claudesession.Session{ID: "a", Agent: agent.Antigravity, Title: "new", Live: true, Starting: true},
			"new has no conversation to resume yet"},
		{claudesession.Session{ID: "e", Title: "old"}, "old has ended: enter resumes it"},
		{claudesession.Session{ID: "s20", Title: "here", Live: true}, ""},
	} {
		if c.want == "" {
			assert.Empty(t, restartRefusal(c.s))
			continue
		}
		assert.Contains(t, restartRefusal(c.s), c.want)
	}
}
