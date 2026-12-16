//go:build darwin && cgo

package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// In a row of Chinese the keys go by the system's words, which agy, Codex
// and Claude Code each find their own way: agy takes the whole sentence for
// one word.
func TestPromptWordGoesByTheSystemsWords(t *testing.T) {
	// > 帮|我|看看|这个|函数|为什么|返回|空|值, the cursor's column counting
	// two for each Chinese character.
	const agy = "> 帮我看看这个函数为什么返回空值"
	col := func(chars int) int { return 2 + 2*chars } // after that many characters of the text
	for _, c := range []struct {
		name, key, row string
		x              int
		press          string
		n              int
	}{
		{"back to the word's start", "M-BSpace", agy, col(8), "BSpace", 2},
		{"from inside a word, back to its start", "M-BSpace", agy, col(9), "BSpace", 1},
		{"from inside a word, on to its end", "M-d", agy, col(9), "DC", 2},
		{"alt+delete as a terminal sends it", "M-DC", agy, col(9), "DC", 2},
		{"a word back", "M-b", agy, col(8), "Left", 2},
		{"a word back, by arrow", "M-Left", agy, col(8), "Left", 2},
		{"a word on", "M-f", agy, col(0), "Right", 1},
		{"a word on, by arrow", "M-Right", agy, col(4), "Right", 2},
		// ❯ fix 这个bug，然后再跑一遍测试: the comma before the cursor goes with
		// the word, as in a Mac text field.
		{"punctuation goes with the word", "M-BSpace", "❯ fix 这个bug，然后再跑一遍测试", 15, "BSpace", 4},
		{"spaces typed after the text", "M-BSpace", "> 你好", 8, "BSpace", 3},
	} {
		press, n, ok := byWord(c.key, c.row, c.x)
		if assert.True(t, ok, c.name) {
			assert.Equal(t, c.press, press, c.name)
			assert.Equal(t, c.n, n, c.name)
		}
	}
}

// Where the row holds no word before the cursor, or after it, the word is
// on another row or there is none: the session's own key, which knows
// where its text starts, and backspace at a line's start joins two lines.
func TestPromptWordLeavesTheRowsEdgeToTheSession(t *testing.T) {
	_, _, ok := byWord("M-BSpace", "> 帮我看看", 2)
	assert.False(t, ok, "the cursor at the text's start")
	_, _, ok = byWord("M-d", "> 帮我看看", 10)
	assert.False(t, ok, "the cursor at the text's end")
	_, _, ok = byWord("M-BSpace", "> 帮我看看", 3)
	assert.False(t, ok, "a column inside a wide character")
}
