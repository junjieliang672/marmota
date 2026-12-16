package internal

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/junjieliang672/marmota/src/pkg/claudeprompt"
	"github.com/junjieliang672/marmota/src/pkg/sessionhost"
)

// Typing into a running Claude Code session as if at its prompt. Marmota
// reads the prompt box off the session's pane first, sets a half-typed
// message aside with Claude Code's stash, and presses enter only once the box
// holds exactly what it typed. Claude Code puts the stashed message back as
// it sends.

const (
	// ctrl+s stashes what is typed, or brings the stash back into an empty box.
	claudeKeyStash = "\x13"
	// ctrl+_ undoes the last edit, such as a paste.
	claudeKeyUndo  = "\x1f"
	claudeKeyEnter = "\r"
)

// promptKeys are how an agent draws its prompt box and the keys that set
// what is typed there aside and take it back.
type promptKeys struct {
	box claudeprompt.Style
	// stash sets a half-written message aside, and brings it back into an
	// empty box; "" for an agent that has no such key: then nothing is typed
	// into a box that holds something.
	stash string
	// undo takes back what was typed; for an agent without stash, a key that
	// empties the box will do, since it held nothing before.
	undo string
}

// claudeKeys are Claude Code's.
//
//nolint:gochecknoglobals // fixed keys
var claudeKeys = promptKeys{box: claudeprompt.ClaudeCode, stash: claudeKeyStash, undo: claudeKeyUndo}

var (
	errPromptHasText       = errors.New("it has a message typed in its prompt")
	errNoClaudePrompt      = errors.New("it is showing a question or a menu")
	errClaudeDraftAndStash = errors.New("it has a message typed and another stashed")
	errClaudePromptTyping  = errors.New("its prompt didn't take the text")
	errClaudePromptStuck   = errors.New("it didn't send the text; press enter there")
	errClaudePromptTimeout = errors.New("timed out waiting for the prompt")
)

// Test seams.
var (
	// weztermGetText returns what a pane's screen shows, colors included.
	weztermGetText = func(paneID int) (string, error) { //nolint:gochecknoglobals // test seam
		if isTmuxPane(paneID) {
			return tmuxGetText(paneID)
		}
		ctx, cancel := context.WithTimeout(context.Background(), claudeSendTextTimeout)
		defer cancel()
		//nolint:gosec // fixed binary and numeric pane id
		out, err := exec.CommandContext(ctx, "wezterm", "cli", "get-text", "--pane-id",
			strconv.Itoa(paneID), "--escapes").Output()
		return string(out), err
	}
	// weztermGetHistory returns a pane's screen with the rows lines that
	// scrolled off above it.
	weztermGetHistory = func(paneID, rows int) (string, error) { //nolint:gochecknoglobals // test seam
		if isTmuxPane(paneID) {
			return tmuxGetHistory(paneID, rows)
		}
		ctx, cancel := context.WithTimeout(context.Background(), claudeSendTextTimeout)
		defer cancel()
		//nolint:gosec // fixed binary and numeric arguments
		out, err := exec.CommandContext(ctx, "wezterm", "cli", "get-text", "--pane-id",
			strconv.Itoa(paneID), "--escapes", "--start-line", strconv.Itoa(-rows)).Output()
		return string(out), err
	}
	// weztermSendKeys sends keys to a pane as keystrokes, not as a paste.
	weztermSendKeys = func(paneID int, keys string) error { //nolint:gochecknoglobals // test seam
		if isTmuxPane(paneID) {
			return tmuxSendKeys(paneID, keys)
		}
		ctx, cancel := context.WithTimeout(context.Background(), claudeSendTextTimeout)
		defer cancel()
		//nolint:gosec // fixed binary and numeric pane id; keys are an argument, never run by a shell
		return exec.CommandContext(ctx, "wezterm", "cli", "send-text", "--pane-id",
			strconv.Itoa(paneID), "--no-paste", "--", keys).Run()
	}
	// claudePromptPoll and claudePromptWait pace reading a pane back while
	// it takes in what Marmota typed.
	claudePromptPoll = 30 * time.Millisecond //nolint:gochecknoglobals // test seam
	claudePromptWait = 2 * time.Second       //nolint:gochecknoglobals // test seam
)

// claudePromptMu keeps two sends from typing into a session at once.
var claudePromptMu sync.Mutex //nolint:gochecknoglobals // guards the panes typed into

// sendToClaudePrompt types text into the prompt of the Claude Code session in
// a pane and sends it, as if it were typed there. A message the person had
// typed there is stashed first, and Claude Code puts it back as the text is
// sent; a message they had stashed themselves stays stashed. Nothing is typed
// when the pane shows no prompt box, as while Claude asks a question, or when
// both a typed message and a stashed one would need keeping.
//
// It returns the box as it shows once the text is sent. The box isn't shown
// when the text opened a question, such as whether to trust a folder.
func sendToClaudePrompt(paneID int, text string) (claudeprompt.Box, error) {
	return sendToPrompt(paneID, text, claudeKeys)
}

// sendToPrompt is sendToClaudePrompt for an agent whose prompt box and keys
// are k.
func sendToPrompt(paneID int, text string, k promptKeys) (claudeprompt.Box, error) {
	claudePromptMu.Lock()
	defer claudePromptMu.Unlock()
	// And one program at a time: Marmota and each `y session` type into
	// the same panes.
	defer lockClaudePrompt(paneID)()

	before, err := readPrompt(paneID, k.box)
	if err == nil {
		err = promptTakes(before, k)
	}
	if err != nil {
		return before, err
	}
	stashed := before.Text != ""
	if stashed {
		if err := stashPrompt(paneID, k); err != nil {
			return before, err
		}
	}
	if err := weztermSendText(paneID, text); err != nil {
		takeBackPaste(paneID, text, stashed, k)
		return before, err
	}
	// A text of many rows makes a box taller than the pane, its top above
	// the screen: then it is read with the rows that scrolled off.
	tall := false
	holding := func() (claudeprompt.Box, error) {
		box, err := readPrompt(paneID, k.box)
		tall = false
		if err != nil || box.Shown {
			return box, err
		}
		rows := strings.Count(text, "\n") + len(text)/claudePromptNarrowest + claudePromptRowsAround
		if screen, err := weztermGetHistory(paneID, rows); err == nil {
			if above := k.box.Read(screen); above.Shown {
				tall = true
				return above, nil
			}
		}
		return box, nil
	}
	if _, err := waitForPrompt(holding, func(b claudeprompt.Box) bool {
		exactly, _ := claudeprompt.Holds(b.Text, text)
		return b.Shown && exactly
	}); err != nil {
		takeBackPaste(paneID, text, stashed, k)
		return before, errClaudePromptTyping
	}
	if err := weztermSendKeys(paneID, claudeKeyEnter); err != nil {
		return before, err
	}
	if tall {
		// Sent, the box is short again and back on the screen.
		after, _ := waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool {
			_, within := claudeprompt.Holds(b.Text, text)
			return b.Shown && !within
		})
		return after, nil
	}
	return settlePrompt(paneID, text, before, stashed, k)
}

const (
	// claudePromptNarrowest is the fewest characters a row of the prompt
	// box is taken to hold, and claudePromptRowsAround the rows read beyond
	// the text's own, when a box taller than the pane is read.
	claudePromptNarrowest  = 20
	claudePromptRowsAround = 100
)

// stashPrompt sets what is typed in the box aside, and waits for the box to
// be empty.
func stashPrompt(paneID int, k promptKeys) error {
	if err := weztermSendKeys(paneID, k.stash); err != nil {
		return err
	}
	if _, err := waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool {
		return b.Shown && b.Text == "" && b.Stashed
	}); err != nil {
		return errClaudePromptTyping
	}
	return nil
}

// promptTakes says why text can't be typed into a box as it shows, or nil:
// it isn't there, or it holds what couldn't be set aside.
func promptTakes(box claudeprompt.Box, k promptKeys) error {
	switch {
	case !box.Shown:
		return errNoClaudePrompt
	case box.Text != "" && box.Stashed:
		return errClaudeDraftAndStash
	case box.Text != "" && k.stash == "":
		return errPromptHasText
	}
	return nil
}

// settlePrompt waits for the session to take what was sent, then leaves
// the box as the person had it: their message back in it, and a message they
// had stashed stashed again.
func settlePrompt(paneID int, sent string, before claudeprompt.Box, stashed bool, k promptKeys,
) (claudeprompt.Box, error) {
	after, err := waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool {
		_, within := claudeprompt.Holds(b.Text, sent)
		return !b.Shown || !within
	})
	if err != nil {
		return after, errClaudePromptStuck
	}
	if !after.Shown || k.stash == "" {
		return after, nil // it asks something now, or nothing was set aside
	}
	switch {
	case stashed:
		// Claude Code puts the message back as it sends; if it didn't,
		// Marmota does.
		after, err = waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool { return !b.Shown || !b.Stashed })
		if err != nil && after.Shown && after.Text == "" && after.Stashed {
			_ = weztermSendKeys(paneID, k.stash)
		}
	case before.Stashed:
		// Sending brought the person's own stash back into the box.
		after, err = waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool {
			return !b.Shown || (!b.Stashed && b.Text != "")
		})
		if err == nil && after.Shown {
			_ = weztermSendKeys(paneID, k.stash)
		}
	}
	return after, nil
}

// takeBackPaste undoes a paste that didn't show as typed, and gives back
// the message Marmota stashed.
func takeBackPaste(paneID int, pasted string, stashed bool, k promptKeys) {
	box, err := readPrompt(paneID, k.box)
	if err != nil || !box.Shown {
		return
	}
	if _, within := claudeprompt.Holds(box.Text, pasted); within {
		_ = weztermSendKeys(paneID, k.undo)
		box, err = waitForPromptIn(paneID, k.box, func(b claudeprompt.Box) bool {
			_, within := claudeprompt.Holds(b.Text, pasted)
			return !b.Shown || !within
		})
		if err != nil || !box.Shown {
			return
		}
	}
	if stashed && box.Text == "" && box.Stashed {
		_ = weztermSendKeys(paneID, k.stash)
	}
}

// waitForPromptIn reads the pane until done holds for its prompt box, drawn
// in style, for up to claudePromptWait, and returns the box it read last.
func waitForPromptIn(paneID int, style claudeprompt.Style, done func(claudeprompt.Box) bool,
) (claudeprompt.Box, error) {
	return waitForPrompt(func() (claudeprompt.Box, error) { return readPrompt(paneID, style) }, done)
}

// waitForPrompt is waitForClaudePrompt with the box read by read.
func waitForPrompt(read func() (claudeprompt.Box, error), done func(claudeprompt.Box) bool,
) (claudeprompt.Box, error) {
	deadline := time.Now().Add(claudePromptWait)
	for {
		box, err := read()
		if err != nil {
			return box, err
		}
		if done(box) {
			return box, nil
		}
		if time.Now().After(deadline) {
			return box, errClaudePromptTimeout
		}
		time.Sleep(claudePromptPoll)
	}
}

func readClaudePrompt(paneID int) (claudeprompt.Box, error) {
	return readPrompt(paneID, claudeprompt.ClaudeCode)
}

// readPrompt reads the prompt box drawn in style off a pane.
func readPrompt(paneID int, style claudeprompt.Style) (claudeprompt.Box, error) {
	screen, err := weztermGetText(paneID)
	if err != nil {
		return claudeprompt.Box{}, err
	}
	return style.Read(screen), nil
}

// lockClaudePrompt keeps other programs from typing into a pane's prompt
// until the function it returns is called: a lock on a file named after the
// pane, which the system lets go if this program ends first. Without the
// file there is no lock, and typing goes on as it did.
func lockClaudePrompt(paneID int) func() {
	key := "wezterm-" + strconv.Itoa(paneID)
	if ref, ok := tmuxPanes.ref(paneID); ok && isTmuxPane(paneID) {
		key = sessionhost.Socket + "-" + ref.host + "-" + ref.pane
	}
	key = strings.Map(func(r rune) rune {
		if r == '-' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, key)
	return lockFile(filepath.Join(os.TempDir(), "marmota-prompt-"+key+".lock"))
}
