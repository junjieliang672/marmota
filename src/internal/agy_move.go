package internal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// Moving an agy session to another folder (=), and naming one that has
// ended. agy has no /cd, and names a conversation only from inside a running
// session (/rename; `agy -p` refuses it, and -i sends it to the model as a
// message). So a session moves by exiting and starting again, the same
// conversation, in the new folder and in the same pane: the window, its
// name and the view beside Marmota stay. An ended one is named by resuming
// it in a window of its own, out of every list, which closes once agy has
// the name. Both were tried with agy 1.5.31.

//nolint:gochecknoglobals // test seams
var (
	// agyStepWait bounds each step: agy exiting, starting until it shows
	// its prompt or asks something (6 seconds at most in tests), and
	// keeping a new name.
	agyStepWait = 15 * time.Second
	agyStepPoll = 100 * time.Millisecond
	// agyPanes is what restarting agy does to its pane: Marmota's tmux.
	agyPanes agyPaneOps = tmuxAgyPanes{}
)

// agyEndedRows is how far back the rows of an agy that ended as it started
// are read for what it said.
const agyEndedRows = 50

// errAgySlow is an agy that hasn't shown its prompt yet.
var errAgySlow = errors.New("agy is still starting")

// agyPaneOps keeps a pane once agy exits in it, and starts agy in it again.
type agyPaneOps interface {
	keepOnExit(paneID int, keep bool) error
	ended(paneID int) (bool, error)
	restart(paneID int, cwd, command string) error
	close(paneID int) error
}

type tmuxAgyPanes struct{}

func (tmuxAgyPanes) keepOnExit(paneID int, keep bool) error {
	c, ref, err := tmuxTarget(paneID)
	if err != nil {
		return err
	}
	return c.KeepOnExit(ref.pane, keep)
}

func (tmuxAgyPanes) ended(paneID int) (bool, error) {
	c, ref, err := tmuxTarget(paneID)
	if err != nil {
		return false, err
	}
	return c.Ended(ref.pane)
}

func (tmuxAgyPanes) restart(paneID int, cwd, command string) error {
	c, ref, err := tmuxTarget(paneID)
	if err != nil {
		return err
	}
	if err := c.Restart(ref.pane, cwd, command); err != nil {
		return err
	}
	// agy says where it works only as its state next changes.
	_ = agysession.Moved(agyStatesDir(), ref.pane, cwd)
	return nil
}

func (tmuxAgyPanes) close(paneID int) error { return tmuxCloseWindow(paneID) }

// move has agy exit and start again in the folder, the same conversation,
// in the same pane. A session that is replying moves once it is done: the
// next listing that finds it idle starts it (settleAgyMoves).
func (agyDriver) move(m *model, s claudesession.Session, msg claudeMovedMsg) tea.Cmd {
	msg.restarted = true
	if msg.queued {
		if m.claude.agyMoves == nil {
			m.claude.agyMoves = make(map[int]claudeMovedMsg)
		}
		m.claude.agyMoves[msg.paneID] = msg
		return func() tea.Msg { return msg }
	}
	return restartAgyIn(msg, agyRestartCommand(s), s.Cwd)
}

// settleAgyMoves starts the moves that waited for their session to be done
// replying, and forgets those whose session ended.
func (m *model) settleAgyMoves() tea.Cmd {
	var cmds []tea.Cmd
	for paneID, msg := range m.claude.agyMoves {
		s, found := m.agySessionInPane(paneID)
		switch {
		case !found:
			delete(m.claude.agyMoves, paneID)
			m.flashClaude(msg.title + " ended before it could move to " + tildePath(msg.folder))
		case s.Status == claudesession.StatusIdle:
			delete(m.claude.agyMoves, paneID)
			msg.queued = false
			m.flashClaude("Moving " + msg.title + " to " + tildePath(msg.folder) + "…")
			cmds = append(cmds, restartAgyIn(msg, agyRestartCommand(s), s.Cwd))
		}
	}
	return tea.Batch(cmds...)
}

// agySessionInPane is the agy session listed in a pane.
func (m *model) agySessionInPane(paneID int) (claudesession.Session, bool) {
	for _, s := range m.claude.snapshot.Live {
		if s.AgentID() != agent.Antigravity {
			continue
		}
		if pane, ok := m.weztermPaneForSession(s); ok && pane.PaneID == paneID {
			return s, true
		}
	}
	return claudesession.Session{}, false
}

// agyRestartCommand starts s again as it runs: its conversation, or, when
// it has none yet, a new one, with Remote Control when it had it.
func agyRestartCommand(s claudesession.Session) string {
	if s.Starting {
		command := agyDriver{}.launchCommand()
		if s.RemoteControl {
			command += " " + agent.Get(agent.Antigravity).RemoteControl
		}
		return command
	}
	return agyDriver{}.resumeCommand(s)
}

// restartAgyIn moves the agy in msg's pane to msg's folder, off the
// screen's loop, from the folder it works in.
func restartAgyIn(msg claudeMovedMsg, command, from string) tea.Cmd {
	return func() tea.Msg {
		msg.asks, msg.err = restartAgy(msg.paneID, msg.folder, from, command)
		return msg
	}
}

// restartAgy has the agy in paneID exit, and runs command in its place in
// folder. It reports that agy asks something as it starts there, such as
// whether to trust the folder, which only you answer. An agy that can't
// start in folder starts again in from.
func restartAgy(paneID int, folder, from, command string) (bool, error) {
	if err := agyPanes.keepOnExit(paneID, true); err != nil {
		return false, err
	}
	defer func() { _ = agyPanes.keepOnExit(paneID, false) }()
	// agy keeps nothing typed aside: a message in its box stops the move.
	if _, err := sendToPrompt(paneID, "/exit", agyKeys); err != nil && !errors.Is(err, errClaudePromptStuck) {
		return false, agyMoveRefusal(err)
	}
	if !waitForAgy(func() bool { ended, err := agyPanes.ended(paneID); return err == nil && ended }) {
		_ = weztermSendKeys(paneID, agyKeys.undo) // what it didn't take of /exit
		return false, errors.New("agy didn't exit")
	}
	if err := agyPanes.restart(paneID, folder, command); err != nil {
		return false, startAgyBack(paneID, from, command, err)
	}
	asks, err := agyStarted(paneID)
	switch {
	case errors.Is(err, errAgySlow):
		return false, nil
	case err != nil:
		return false, startAgyBack(paneID, from, command, err)
	}
	return asks, nil
}

// startAgyBack starts agy in from again, after it couldn't start where it
// was moving to (why); when that fails too its window closes, the session
// resumable from the go to list.
func startAgyBack(paneID int, from, command string, why error) error {
	if ended, err := agyPanes.ended(paneID); err == nil && ended && from != "" {
		if err := agyPanes.restart(paneID, from, command); err == nil {
			return fmt.Errorf("%w; it went on in %s", why, tildePath(from))
		}
	}
	_ = agyPanes.close(paneID)
	return fmt.Errorf("%w; resume it from the go to list", why)
}

// agyMoveRefusal says why agy can't be told to exit: what is in its box.
func agyMoveRefusal(err error) error {
	switch {
	case errors.Is(err, errPromptHasText):
		return errors.New("it has a message typed in its prompt: send or clear it, then = again")
	case errors.Is(err, errNoClaudePrompt):
		return errors.New("it is showing a question or a menu: answer it, then = again")
	}
	return err
}

// waitForAgy waits up to agyStepWait for done.
func waitForAgy(done func() bool) bool {
	for deadline := time.Now().Add(agyStepWait); ; time.Sleep(agyStepPoll) {
		if done() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// agyStarted waits for the agy starting in paneID to show its prompt, and
// reports that it asks something first instead. An agy that ends meanwhile
// is an error that says the last line it wrote.
func agyStarted(paneID int) (bool, error) {
	var asks bool
	var why error
	ok := waitForAgy(func() bool {
		screen, err := weztermGetText(paneID)
		if err != nil {
			why = err
			return true
		}
		if agyKeys.box.Read(screen).Shown {
			return true
		}
		if lines, _ := agyQuestionLines(screen); len(lines) > 0 {
			asks = true
			return true
		}
		if ended, err := agyPanes.ended(paneID); err == nil && ended {
			// What it wrote as it ended came after the screen was read,
			// and tmux scrolls it off the screen as it says the pane ended.
			if last, err := weztermGetHistory(paneID, agyEndedRows); err == nil {
				screen = last
			}
			why = errors.New("agy ended as it started: " + lastAgyLine(screen))
			return true
		}
		return false
	})
	if !ok {
		return false, errAgySlow
	}
	return asks, why
}

// lastAgyLine is the last line a screen shows, but tmux's own about the
// pane that ended.
func lastAgyLine(screen string) string {
	lines := strings.Split(ansi.Strip(screen), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" && !strings.HasPrefix(line, "Pane is dead") {
			return line
		}
	}
	return "it wrote nothing"
}

// renameEnded names an ended session as agy names one, by /rename inside
// it: resumed in a window of its own in the folder it worked in, named as a
// temporary one and run without Marmota's title command, so no list shows
// it, and closed once agy's list of conversations has the name.
func (agyDriver) renameEnded(s claudesession.Session, name string) error {
	if !useTmuxSessions() {
		return errors.New("agy renames a session from inside it, in Marmota's tmux, which is off")
	}
	c, err := localTmux()
	if err != nil {
		return err
	}
	cwd := s.Cwd
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	window := agent.Antigravity.Window(temporaryWindow + "rename-" + strconv.FormatInt(time.Now().UnixNano(), 36))
	w, err := c.Start(window, cwd, agyCommand("--conversation", s.ID, "--dangerously-skip-permissions"))
	if err != nil {
		return err
	}
	defer func() { _ = c.CloseWindow(w.ID) }()
	paneID := tmuxPaneOf("", w).PaneID
	asks, err := agyStarted(paneID)
	switch {
	case asks:
		return fmt.Errorf("agy asks whether to trust %s first: resume it there, answer, then rename it",
			tildePath(cwd))
	case err != nil:
		return err
	}
	if _, err := sendToPrompt(paneID, "/rename "+name, agyKeys); err != nil {
		return err
	}
	home := agyHome()
	named := waitForAgy(func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), agyAskTimeout)
		defer cancel()
		title, err := agysession.Title(ctx, home, s.ID)
		return err == nil && title == name
	})
	agysession.ForgetConversations()
	// Exited, the window closes on its own; a moment more, and it is closed.
	_, _ = sendToPrompt(paneID, "/exit", agyKeys)
	waitForAgy(func() bool { _, err := c.Ended(w.PaneID); return err != nil })
	if !named {
		return errors.New("agy didn't keep the name")
	}
	return nil
}
