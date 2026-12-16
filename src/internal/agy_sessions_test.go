package internal

import (
	"testing"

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
