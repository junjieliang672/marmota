package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A session whose agent was never set is Claude Code's.
func TestNoAgentIsClaudeCode(t *testing.T) {
	assert.Equal(t, Claude, ID("").Or())
	assert.True(t, ID("").Is(Claude))
	assert.Equal(t, "Claude Code", ID("").Name())
	assert.Equal(t, "cc-", ID("").Prefix())
}

func TestAWordPicksAnAgent(t *testing.T) {
	for _, c := range []struct {
		word string
		want ID
	}{{"", Claude}, {"cc", Claude}, {"claude", Claude}, {"Claude-Code", Claude}, {"\tco\n", Codex}, {"codex", Codex}} {
		got, err := Parse(c.word)
		require.NoError(t, err, c.word)
		assert.Equal(t, c.want, got, c.word)
	}
	_, err := Parse("gemini")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cc (Claude Code)", "it says which there are")
}

func TestAWindowsNameSaysWhoseSessionItHolds(t *testing.T) {
	assert.Equal(t, "co-019abc", Codex.Window("019abc"))
	id, session, ok := OfWindow("co-019abc")
	require.True(t, ok)
	assert.Equal(t, Codex, id)
	assert.Equal(t, "019abc", session)
	_, _, ok = OfWindow("cc-")
	assert.False(t, ok, "no session in it")
	_, _, ok = OfWindow("zsh")
	assert.False(t, ok)
}

// The Ask box starts agy's sessions unless another is chosen, and tab goes
// to Codex, then Claude Code.
func TestTheOrderIsAntigravityCodexClaudeCode(t *testing.T) {
	assert.Equal(t, []ID{Antigravity, Codex, Claude}, IDs())
	assert.Equal(t, Antigravity, First())
}

// tab goes through every agent, round to the first.
func TestNextGoesRound(t *testing.T) {
	seen := make(map[ID]bool)
	id := First()
	for range IDs() {
		seen[id] = true
		id = id.Next()
	}
	assert.Len(t, seen, len(IDs()))
	assert.Equal(t, First(), id)
}

func TestTheCommandPromptsWordOpensItsAgent(t *testing.T) {
	for _, id := range IDs() {
		got, ok := ByCommand(id.Command())
		require.True(t, ok, id)
		assert.Equal(t, id, got)
	}
	_, ok := ByCommand("cd")
	assert.False(t, ok)
}
