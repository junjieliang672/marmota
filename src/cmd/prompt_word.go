package cmd

import (
	"context"
	"os/exec"
	"strconv"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"github.com/urfave/cli/v3"

	"github.com/junjieliang672/marmota/src/pkg/words"
)

// Moving and deleting by word in a session's prompt (option+← →,
// option+backspace, option+delete) go by the system's words in a line of
// Chinese, Japanese or Korean, whatever the session's agent: every agent's
// own rule takes a whole Chinese sentence for one word. Marmota's tmux runs
// this on those keys (sessionhost.Config):
//
//	y prompt-word KEY PANE X Y [PROGRAM]
//
// KEY is the key as tmux names it (M-BSpace), PANE the session's pane, X
// and Y its cursor's column and row, and PROGRAM what runs in it. The row the
// cursor is on is read off the screen, and the arrow, backspace or delete is
// pressed as many times as the characters up to the word's edge. Anywhere
// else the key goes on to the session as it came, and its own rule serves:
// a row without such characters, a cursor with no word before it, or after
// it, in its row (the word may be on the row above, where the agent knows
// where its text starts), and an editor, which has its own keys.

// wordKey is what a key does by word: the way it goes, and the key that
// does it one character at a time.
type wordKey struct {
	step  int // -1 left, 1 right
	press string
}

//nolint:gochecknoglobals // a table
var wordKeys = map[string]wordKey{
	"M-BSpace": {-1, "BSpace"},
	"M-d":      {1, "DC"},
	"M-DC":     {1, "DC"},
	"M-b":      {-1, "Left"},
	"M-Left":   {-1, "Left"},
	"M-f":      {1, "Right"},
	"M-Right":  {1, "Right"},
}

// ownKeys are programs that may run in a session's window with keys of
// their own for these: the editors a session opens on ctrl+G.
//
//nolint:gochecknoglobals // a table
var ownKeys = map[string]bool{"micro": true, "vi": true, "vim": true, "nvim": true}

func promptWordCommand() *cli.Command {
	return &cli.Command{
		Name:      "prompt-word",
		Usage:     "Move or delete by the system's words in a session's prompt",
		ArgsUsage: "KEY PANE X Y [PROGRAM]",
		Hidden:    true,
		Action: func(_ context.Context, c *cli.Command) error {
			key, pane := c.Args().Get(0), c.Args().Get(1)
			x, errX := strconv.Atoi(c.Args().Get(2))
			y, errY := strconv.Atoi(c.Args().Get(3))
			if _, known := wordKeys[key]; !known || pane == "" || errX != nil || errY != nil {
				return cli.Exit("", 1)
			}
			row := ""
			if !ownKeys[c.Args().Get(4)] {
				at := strconv.Itoa(y)
				row, _ = tmuxOutput("capture-pane", "-p", "-t", pane, "-S", at, "-E", at)
			}
			args := []string{"send-keys", "-t", pane, key}
			if press, n, ok := byWord(key, row, x); ok {
				args = []string{"send-keys", "-t", pane, "-N", strconv.Itoa(n), press}
			}
			if exec.Command("tmux", args...).Run() != nil { //nolint:gosec // tmux, about the pane it named
				return cli.Exit("", 1)
			}
			return nil
		},
	}
}

// byWord is the key to press, and how many times, for key at column x of
// row: what moving or deleting by the system's words takes. It isn't ok
// where the key is to go on as it came.
func byWord(key, row string, x int) (string, int, bool) {
	k, known := wordKeys[key]
	if !known || !words.Supported() || !wideText(row) {
		return "", 0, false
	}
	text, pos, ok := cursorAt(row, x)
	if !ok {
		return "", 0, false
	}
	from, to := -1, -1
	for _, w := range words.Bounds(string(text)) {
		if k.step < 0 && w[0] < pos {
			from, to = w[0], pos
		}
		if k.step > 0 && w[1] > pos {
			from, to = pos, w[1]
			break
		}
	}
	if from < 0 || to <= from {
		return "", 0, false
	}
	return k.press, uniseg.GraphemeClusterCount(string(text[from:to])), true
}

// wideText reports whether text has Chinese, Japanese or Korean in it, as
// micro's marmota plugin tells a line it moves by such words in.
func wideText(text string) bool {
	for _, r := range text {
		if r >= 0x3000 && r < 0xE000 {
			return true
		}
	}
	return false
}

// cursorAt is the characters of row, and how many of them the cursor at
// display column x is past. A row the screen ends short of the cursor is
// filled out with spaces up to it. It isn't ok when a wide character lies
// across that column.
func cursorAt(row string, x int) ([]rune, int, bool) {
	text := []rune(row)
	for len(text) > 0 && (text[len(text)-1] == '\n' || text[len(text)-1] == '\r') {
		text = text[:len(text)-1]
	}
	width := 0
	for i, r := range text {
		if width == x {
			return text, i, true
		}
		if width > x {
			return nil, 0, false
		}
		width += ansi.StringWidth(string(r))
	}
	if width > x {
		return nil, 0, false
	}
	for ; width < x; width++ {
		text = append(text, ' ')
	}
	return text, len(text), true
}
