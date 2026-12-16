package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A row without Chinese, Japanese or Korean keeps the session's own rule,
// and so does a key that isn't a move or delete by word: the key goes on
// as it came.
func TestPromptWordLeavesOtherRowsToTheSession(t *testing.T) {
	for _, c := range []struct {
		name, key, row string
		x              int
	}{
		{"English", "M-BSpace", "> fix the bug", 13},
		{"a box's border only", "M-d", "│ > hello world   │", 4},
		{"not a word key", "C-w", "> 帮我看看", 10},
		{"an empty row", "M-b", "", 0},
	} {
		_, _, ok := byWord(c.key, c.row, c.x)
		assert.False(t, ok, c.name)
	}
}

func TestCursorAtCountsWideCharactersAsTwoColumns(t *testing.T) {
	text, pos, ok := cursorAt("> 你好x", 6)
	assert.True(t, ok)
	assert.Equal(t, 4, pos, "past >, the space, 你 and 好")
	assert.Equal(t, "> 你好x", string(text))

	_, _, ok = cursorAt("> 你好", 3)
	assert.False(t, ok, "a column in the middle of 你")

	text, pos, ok = cursorAt("> 你好\n", 8)
	assert.True(t, ok)
	assert.Equal(t, 6, pos, "the spaces the screen leaves out after the text are the prompt's")
	assert.Equal(t, "> 你好  ", string(text))
}
