package internal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
	"github.com/junjieliang672/marmota/src/pkg/sessionhost"
)

// fakeAgyScript stands in for agy in a real tmux: it draws agy's prompt
// box, "> " between two rules, and takes /exit and /rename as agy does. It
// writes each start, its folder and its arguments, to starts; a /rename's
// name to titles/<conversation>. In a folder holding .untrusted it asks
// first whether to trust it, as agy does, and once trusted no more; in one
// holding .broken it fails as it starts.
const fakeAgyScript = `#!/bin/sh
id=none
for a in "$@"; do [ "$prev" = --conversation ] && id=$a; prev=$a; done
echo "$(pwd) $*" >> STARTS
if [ -e .broken ]; then echo "Error: cannot start here"; exit 1; fi
if [ -e .untrusted ]; then
  printf 'Do you trust the contents of this project?\n\n> Yes, I trust this folder\n  No, exit\n\n  ↑/↓ Navigate · enter Confirm\n'
  read answer
  [ "$answer" = y ] || exit 0
  rm .untrusted
fi
rule=────────────────────────────────────────
said=""
while :; do
  printf '\033[2J\033[H%s\n%s\n> \n%s\n? for shortcuts' "$said" "$rule" "$rule"
  printf '\033[2A\033[3G'
  read line || exit 0
  case "$line" in
    /exit) exit 0 ;;
    "/rename "*) printf '%s' "${line#/rename }" > "TITLES/$id"; said="renamed" ;;
    *) said="got: $line" ;;
  esac
done
`

// fakeAgy makes agy the stand-in for the test, and returns the file of its
// starts and the folder of the names it was given.
func fakeAgy(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	starts, titles := filepath.Join(dir, "starts"), filepath.Join(dir, "titles")
	require.NoError(t, os.MkdirAll(titles, 0o750))
	script := strings.NewReplacer("STARTS", starts, "TITLES", titles).Replace(fakeAgyScript)
	path := filepath.Join(dir, "agy")
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700))
	setForTest(t, &agyBinary, path)
	setForTest(t, &agyStatesDir, func() string { return filepath.Join(dir, "states") })
	return starts, titles
}

// startsOf are the starts the stand-in wrote down, a line each.
func startsOf(t *testing.T, file string) []string {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// = has agy exit and start again in the file panel's folder, the same
// conversation, in the same pane, with Remote Control when it had it. A
// message typed in its box stops it, a folder agy asks to trust is answered
// in the pane, and a folder agy can't start in has it go on where it was.
func TestAnAgySessionMovesByStartingAgainInTheSamePane(t *testing.T) {
	ownTmux(t)
	m := newClaudeTestModel(t)
	newFakeWezterm(t, marmotaTab())
	restoreSeams(t)
	starts, _ := fakeAgy(t)
	from, to := t.TempDir(), t.TempDir()
	s := claudesession.Session{ID: "0123abcd", Agent: agent.Antigravity, Cwd: from, Live: true,
		RemoteControl: true}

	paneID, err := m.launchParkedAgent(from, agyDriver{}.resumeCommand(s), agent.Antigravity, s.ID)
	require.NoError(t, err)
	waitForScreen(t, paneID, "? for shortcuts")

	asks, err := restartAgy(paneID, to, from, agyRestartCommand(s))
	require.NoError(t, err)
	assert.False(t, asks)
	waitForScreen(t, paneID, "? for shortcuts")
	got := startsOf(t, starts)
	require.Len(t, got, 2)
	assert.True(t, strings.HasPrefix(got[1], to+" --conversation 0123abcd") ||
		strings.HasPrefix(got[1], "/private"+to+" --conversation 0123abcd"), got[1])
	assert.Contains(t, got[1], "--remote-control", "Remote Control stays on")
	c, err := localTmux()
	require.NoError(t, err)
	windows, err := c.Windows()
	require.NoError(t, err)
	require.Len(t, windows, 1, "the same window")
	assert.Equal(t, "ag-0123abcd", windows[0].Name)
	assert.True(t, agyRemoteControl(windows[0]), "its command says Remote Control")

	// A message half typed: agy keeps nothing aside, so it stays put.
	require.NoError(t, weztermSendText(paneID, "half"))
	waitForScreen(t, paneID, "> half")
	_, err = restartAgy(paneID, from, to, agyRestartCommand(s))
	require.ErrorContains(t, err, "it has a message typed in its prompt: send or clear it, then = again")
	assert.Len(t, startsOf(t, starts), 2)
	require.NoError(t, weztermSendKeys(paneID, "\x15\r"))

	untrusted := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(untrusted, ".untrusted"), nil, 0o600))
	asks, err = restartAgy(paneID, untrusted, to, agyRestartCommand(s))
	require.NoError(t, err)
	assert.True(t, asks, "only you answer whether agy may work there")
	require.NoError(t, weztermSendText(paneID, "y"))
	require.NoError(t, weztermSendKeys(paneID, "\r"))
	waitForScreen(t, paneID, "? for shortcuts")

	broken := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(broken, ".broken"), nil, 0o600))
	_, err = restartAgy(paneID, broken, untrusted, agyRestartCommand(s))
	require.ErrorContains(t, err, "agy ended as it started: Error: cannot start here")
	require.ErrorContains(t, err, "it went on in")
	waitForScreen(t, paneID, "? for shortcuts")
	got = startsOf(t, starts)
	assert.Contains(t, got[len(got)-1], filepath.Base(untrusted), "back where it was")

	// Let go, the window closes with agy, as every window of Marmota's does.
	require.NoError(t, weztermSendText(paneID, "/exit"))
	require.NoError(t, weztermSendKeys(paneID, "\r"))
	assert.Eventually(t, func() bool {
		windows, err := c.Windows()
		return err == nil && len(windows) == 0
	}, 10*time.Second, 50*time.Millisecond, "the window closes")
}

// An ended agy session is named by /rename typed into it, resumed in a
// window no list shows, which closes once agy keeps the name.
func TestAnEndedAgySessionIsRenamedInsideIt(t *testing.T) {
	ownTmux(t)
	restoreSeams(t)
	starts, titles := fakeAgy(t)
	setForTest(t, &agysession.Title, func(_ context.Context, _, id string) (string, error) {
		data, err := os.ReadFile(filepath.Join(titles, id))
		return string(data), err
	})
	folder := t.TempDir()
	s := claudesession.Session{ID: "0123abcd", Agent: agent.Antigravity, Cwd: folder,
		Status: claudesession.StatusEnded}

	require.NoError(t, agyDriver{}.renameEnded(s, "login fix"))
	data, err := os.ReadFile(filepath.Join(titles, "0123abcd"))
	require.NoError(t, err)
	assert.Equal(t, "login fix", string(data))
	got := startsOf(t, starts)
	require.Len(t, got, 1)
	assert.NotContains(t, got[0], "--settings", "no title command: agy's state never names the window")
	c, err := localTmux()
	require.NoError(t, err)
	windows, err := c.Windows()
	require.NoError(t, err)
	assert.Empty(t, windows, "its window closed")

	require.NoError(t, os.WriteFile(filepath.Join(folder, ".untrusted"), nil, 0o600))
	err = agyDriver{}.renameEnded(s, "again")
	require.ErrorContains(t, err, "agy asks whether to trust")
	windows, err = c.Windows()
	require.NoError(t, err)
	assert.Empty(t, windows, "its window closed all the same")
}

// `y session start --agent ag` in a folder agy asks to trust says so at
// once, and closes the window it opened: only you answer that, and agy
// drops the message it was started with once you have.
func TestStartingAnAgySessionFromTheCLISaysAgyAsksToTrustTheFolder(t *testing.T) {
	ownTmux(t)
	restoreSeams(t)
	fakeAgy(t)
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, ".untrusted"), nil, 0o600))
	began := time.Now()
	_, err := sessionStartAgy(SessionStartOptions{Cwd: folder, Prompt: "fix the login"})
	require.ErrorContains(t, err, "agy asks whether to trust")
	assert.Less(t, time.Since(began), 10*time.Second, "not after waiting out agyStartWait")
	c, err := localTmux()
	require.NoError(t, err)
	windows, err := c.Windows()
	require.NoError(t, err)
	assert.Empty(t, windows)
}

// = on an agy session that replies waits for the reply to end: the next
// listing that finds it idle moves it, and one that finds it gone forgets
// the move.
func TestAnAgySessionMovesOnceItIsDoneReplying(t *testing.T) {
	m := newClaudeTestModel(t)
	newFakeWezterm(t, marmotaTab())
	here := m.getFocusedFilePanel().location
	pane := weztermPane{PaneID: 31, TabID: 5, TTYName: "/dev/ttys031"}
	m.claude.panes = append(m.claude.panes, pane)
	s := claudesession.Session{ID: "0123abcd", Agent: agent.Antigravity, Title: "fix the login", Cwd: "/w/web",
		Live: true, Status: claudesession.StatusWorking, TTY: pane.TTYName}
	m.claude.snapshot.Live = []claudesession.Session{s}

	runCmd(t, m, m.moveClaudeSessionTo(s))
	assert.Equal(t, "fix the login moves to "+tildePath(here)+" once it's done replying", m.claude.flash)
	require.Contains(t, m.claude.agyMoves, 31)
	assert.Nil(t, m.settleAgyMoves(), "still replying")

	m.claude.snapshot.Live[0].Status = claudesession.StatusIdle
	assert.NotNil(t, m.settleAgyMoves(), "done: it moves")
	assert.Empty(t, m.claude.agyMoves)
	assert.Equal(t, "Moving fix the login to "+tildePath(here)+"…", m.claude.flash)

	m.claude.snapshot.Live[0].Status = claudesession.StatusWorking
	runCmd(t, m, m.moveClaudeSessionTo(m.claude.snapshot.Live[0]))
	m.claude.snapshot.Live = nil
	assert.Nil(t, m.settleAgyMoves())
	assert.Empty(t, m.claude.agyMoves)
	assert.Equal(t, "fix the login ended before it could move to "+tildePath(here), m.claude.flash)
}

// Whether an agy session runs with Remote Control is read off the command
// its window started with, before its first message.
func TestAgyRemoteControlIsReadOffItsWindowsCommand(t *testing.T) {
	launch := agyDriver{}.launchCommand()
	w := sessionhost.Window{Name: "ag-new-a1", Command: launch + " --remote-control"}
	assert.True(t, agyUnnamed(w, agysession.State{}).RemoteControl)
	w.Command = launch
	assert.False(t, agyUnnamed(w, agysession.State{}).RemoteControl)
	w.Command = agyCommand("--conversation", "x1", "-i", "explain --remote-control")
	assert.False(t, agySession(w, agysession.State{ConversationID: "x1"}).RemoteControl,
		"its first message isn't its command")
	resumed := agyDriver{}.resumeCommand(claudesession.Session{ID: "x1", RemoteControl: true})
	assert.True(t, agyRemoteControl(sessionhost.Window{Command: resumed}))
}

// A name an agent doesn't take goes back, and says why.
func TestAnEndedSessionsNameGoesBackWhenItsAgentRefusesIt(t *testing.T) {
	m := newClaudeTestModel(t)
	s := claudesession.Session{ID: "0123abcd", Agent: agent.Antigravity, Title: "old name",
		Status: claudesession.StatusEnded}
	m.resume.ended = []claudesession.Session{s}
	cmd := m.renameEndedSession(s, "new name")
	assert.Equal(t, "new name", m.resume.ended[0].Title, "shown at once")
	runCmd(t, m, cmd)
	assert.Equal(t, "old name", m.resume.ended[0].Title)
	assert.Equal(t, "Couldn't rename old name: agy renames a session from inside it, in Marmota's tmux, "+
		"which is off", m.claude.flash)
}
