package internal

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// `y session` for agy's sessions, on this computer: they run in Marmota's
// tmux, each in a window named for it, and a message reaches one typed into
// its prompt, as for Claude Code.

const (
	// agyStartWait is how long `y session start` waits for the session it
	// started to have an id: agy gives one as its first turn starts.
	agyStartWait = 45 * time.Second
)

// agyStartPoll is how often a start's state is looked at meanwhile.
var agyStartPoll = 400 * time.Millisecond //nolint:gochecknoglobals // test seam

// agySessionByID finds a running agy session by its id or the start of it,
// with the pane it runs in.
func agySessionByID(id string) (claudesession.Session, int, bool) {
	if len(id) < minSessionIDPrefix {
		return claudesession.Session{}, 0, false
	}
	c, err := localTmux()
	if err != nil || !useTmuxSessions() || !tmuxServerRunning() {
		return claudesession.Session{}, 0, false
	}
	windows, _ := c.Windows()
	for _, s := range collectAgySessions() {
		if !strings.HasPrefix(s.ID, id) {
			continue
		}
		for _, w := range windows {
			if w.TTY == s.TTY {
				return s, tmuxPaneOf("", w).PaneID, true
			}
		}
	}
	return claudesession.Session{}, 0, false
}

// sessionStartAgy starts agy in a window of Marmota's tmux with the prompt
// as its first message, and waits for the session to have an id.
func sessionStartAgy(o SessionStartOptions) (StartedSession, error) {
	if strings.TrimSpace(o.On) != "" {
		return StartedSession{}, errors.New("an Antigravity session starts on this computer only: leave --on out")
	}
	if strings.TrimSpace(o.Prompt) == "" {
		return StartedSession{}, errors.New("an Antigravity session starts with its first message: give it after --")
	}
	c, err := hostClient("")
	if err != nil {
		return StartedSession{}, err
	}
	cwd := remoteFolder(o.Cwd, "")
	args := append(agysession.StartArgs(agyStateCommand()), agysession.ChoiceArgs(o.Model, o.Effort)...)
	command := agyCommand(append(args, "-i", o.Prompt)...)
	began := time.Now()
	name := agent.Antigravity.Window(unnamedWindow + strconv.FormatInt(began.UnixNano(), 36))
	if o.Temporary {
		name = agent.Antigravity.Window(temporaryWindow + strconv.FormatInt(began.UnixNano(), 36))
		command = closesWith(o.Owner) + command
	}
	w, err := c.Start(name, cwd, command)
	if err != nil {
		return StartedSession{}, err
	}
	for deadline := time.Now().Add(agyStartWait); time.Now().Before(deadline); time.Sleep(agyStartPoll) {
		st := agysession.States(agyStatesDir())[w.PaneID]
		if st.ConversationID == "" {
			// agy asks first whether to trust a folder it hasn't been told
			// to, which only you answer, and drops the -i message after.
			if screen, err := c.Capture(w.PaneID); err == nil {
				if question, _ := agyQuestionLines(screen); len(question) > 0 {
					_ = c.CloseWindow(w.ID)
					return StartedSession{}, fmt.Errorf("agy asks whether to trust %s first, which only you answer: "+
						"open agy there once (>agy in Marmota) and answer it, then ask again", tildePath(cwd))
				}
			}
			continue
		}
		if o.Temporary {
			if err := rememberTemporarySession(st.ConversationID); err != nil {
				return StartedSession{}, fmt.Errorf("couldn't record the temporary session: %w", err)
			}
		}
		full := agent.Antigravity.Window(st.ConversationID)
		if err := c.Rename(w.ID, full); err == nil {
			w.Name = full
		}
		return StartedSession{ID: st.ConversationID, Agent: string(agent.Antigravity), Cwd: cwd, Window: w.Name}, nil
	}
	return StartedSession{}, errors.New("agy didn't start a session in time: it may ask something first, " +
		"such as whether to trust " + tildePath(cwd) + " (tmux window " + w.Name + ")")
}

// sessionAskAgy sends text to an agy session, or with sent waits for the
// message it was started with, and returns its reply once the turn ends.
func sessionAskAgy(s claudesession.Session, pane int, text string, timeout time.Duration, sent, patient bool,
) (string, error) {
	look := func() askedState {
		var st askedState
		st.turns, _ = agysession.Conversation(s.TranscriptPath, sessionAskTurns)
		state := agyStateOfPane(pane)
		if state.Status() == claudesession.StatusIdle && len(st.turns) > 0 {
			st.lastTurnEnd = st.turns[len(st.turns)-1].RepliedAt
		}
		if state.Status() == claudesession.StatusWaiting {
			st.needsYou = "a tool"
		}
		return st
	}
	if sent {
		return awaitAskedTurn(look, askKey(text), time.Time{}, timeout, patient)
	}
	before := look()
	if _, err := sendToPrompt(pane, text, agyKeys); err != nil {
		return "", err
	}
	return awaitAskedTurn(look, askKey(text), askedAt(before.turns, askKey(text)), timeout, patient)
}

// agyStateOfPane is what agy last said of the session in a pane.
func agyStateOfPane(pane int) agysession.State {
	ref, ok := tmuxPanes.ref(pane)
	if !ok {
		return agysession.State{}
	}
	return agysession.States(agyStatesDir())[ref.pane]
}
