package internal

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
	"github.com/junjieliang672/marmota/src/pkg/sessionhost"
)

// An agy >agy opened has no id until its first message: it is listed all
// the same, by its window, waiting for that message. One the Ask box started
// is left out until then, since the box shows a row of its own for it, and
// no start is taken for a window that has no session yet.
func TestAnAgyWindowWithoutASessionYetIsListed(t *testing.T) {
	m := defaultTestModel(t.TempDir())
	opened := agyUnnamed(sessionhost.Window{Name: "ag-new-a1", Cwd: "/w", TTY: "/dev/ttys901"},
		agysession.State{AgentState: "idle"})
	started := agyUnnamed(sessionhost.Window{Name: "ag-new-b2", Cwd: "/w", TTY: "/dev/ttys902"},
		agysession.State{AgentState: "working"})
	assert.Equal(t, agent.Antigravity, opened.AgentID())
	assert.True(t, opened.Live && opened.Starting)
	assert.Equal(t, claudesession.StatusIdle, opened.Status, "it waits for its first message")
	assert.Equal(t, claudesession.StatusWorking, started.Status)

	m.claude.panes = []weztermPane{{PaneID: -901, TTYName: "/dev/ttys901"}, {PaneID: -902, TTYName: "/dev/ttys902"}}
	st := &askStart{id: "agy-start-1", paneID: -902, agent: agent.Antigravity}
	m.ask.starts = map[string]*askStart{st.id: st}
	listed := m.withoutAgyStarts([]claudesession.Session{opened, started})
	require.Len(t, listed, 1)
	assert.Equal(t, "ag-new-a1", listed[0].ID)

	m.claude.snapshot.Live = []claudesession.Session{opened, started}
	_, found := agyDriver{}.findStart(m, st)
	assert.False(t, found, "no session is named yet")
}

// firstSent is the message of a look at a start's pane that typed its first
// message in, if one did.
func firstSent(t *testing.T, cmd tea.Cmd) (askFirstSentMsg, bool) {
	t.Helper()
	for _, msg := range batchMsgs(t, cmd) {
		if sent, ok := msg.(askFirstSentMsg); ok {
			return sent, true
		}
	}
	return askFirstSentMsg{}, false
}

// An agy session the Ask box starts is typed its first message once agy
// shows its prompt, not given it with -i, which agy drops when it first asks
// whether to trust the folder (agy 1.5.31). Nothing is typed while it asks.
// A box that holds something already takes nothing, and the message goes
// back in the Ask box.
func TestAnAgyStartIsTypedItsFirstMessageOnceAgyShowsItsPrompt(t *testing.T) {
	m := newClaudeTestModel(t)
	wez := newFakeWezterm(t, marmotaTab())
	f := newFakeClaudePane(t)
	f.agy, f.question = true, true
	c := &m.sessions.composer
	c.SetValue("fix the login")
	_, err := agyDriver{}.startSession(m, "/w/web/src", "agy-start-1", "fix the login")
	require.NoError(t, err)
	st := m.ask.starts["agy-start-1"]
	require.NotNil(t, st)
	f.paneID = st.paneID
	var spawned string
	for _, command := range wez.commands {
		if strings.Contains(command, "agy ") {
			spawned = command
		}
	}
	require.NotEmpty(t, spawned)
	assert.NotContains(t, spawned, " -i ", "the message isn't given as agy starts")
	look := func() tea.Cmd { return m.applyAskStartTick(askStartTickMsg{id: st.id, screen: f.screen()}) }

	_, typed := firstSent(t, look())
	assert.False(t, typed, "agy asks whether to trust the folder: only you answer")
	assert.NotEmpty(t, st.asks, "its row says what it asks")
	assert.Empty(t, f.keys)

	require.NoError(t, weztermSendKeys(f.paneID, claudeKeyEnter)) // yes, trust it
	sent, typed := firstSent(t, look())
	require.True(t, typed)
	require.NoError(t, sent.err)
	TeaUpdate(m, sent)
	_, _, got := f.state()
	require.Len(t, got, 1, "sent once")
	require.True(t, strings.HasPrefix(f.keys[1], "paste:fix the login\n"), f.keys[1])
	assert.Nil(t, st.first, "it is the session's now")
	_, typed = firstSent(t, look())
	assert.False(t, typed, "and typed once")

	c.SetValue("explain the cache")
	_, err = agyDriver{}.startSession(m, "/w/web", "agy-start-2", "explain the cache")
	require.NoError(t, err)
	c.Sent("explain the cache")
	second := m.ask.starts["agy-start-2"]
	f.paneID = second.paneID
	f.set("mine", nil)
	sent, typed = firstSent(t, m.applyAskStartTick(askStartTickMsg{id: second.id, screen: f.screen()}))
	require.True(t, typed)
	require.ErrorIs(t, sent.err, errPromptHasText)
	TeaUpdate(m, sent)
	assert.Equal(t, "explain the cache", c.Value(), "back in the Ask box")
	assert.NotContains(t, m.ask.starts, "agy-start-2")
	input, _, _ := f.state()
	assert.Equal(t, "mine", input, "what was in its box stays")
}
