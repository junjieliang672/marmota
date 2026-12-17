package internal

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	variable "github.com/junjieliang672/marmota/src/config"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
	"github.com/junjieliang672/marmota/src/pkg/sessionhost"
)

// Antigravity's sessions, agy's. Marmota starts each in a tmux window of
// its own, "ag-new-…" until the session has an id, "ag-<id>" from then on,
// and with `y agy-state` as its title command, which keeps what agy says of
// it by its pane (agysession). A running session is a window and that
// state; an ended one is what agy's conversation_summaries.db keeps.

//nolint:gochecknoglobals // test seams
var (
	// agyHome is agy's folder.
	agyHome = agysession.Home
	// agyStatesDir is where `y agy-state` keeps the states, a folder for
	// each tmux server: pane ids are a server's own.
	agyStatesDir = func() string { return filepath.Join(variable.MarmotaStateDir, "agy", sessionhost.Socket) }
	// agyBinary is the agy that sessions start with.
	agyBinary = "agy"
	// agyModelsAsked is set once this run has asked agy for its models.
	agyModelsAsked atomic.Bool
	// agyStateBinary is the y that agy runs as its title command: this
	// one. Tests point it elsewhere: under go test this one is the test
	// binary, which a real agy would run, and with it every test.
	agyStateBinary = os.Executable
)

const (
	// agyModelsFile keeps what `agy models` printed last, which takes two
	// seconds; agyModelsEvery is how often it is asked again.
	agyModelsFile  = "agy_models.txt"
	agyModelsEvery = 24 * time.Hour
	// agyEndedListed is how many of agy's conversations are read for the
	// go to list's Resume section.
	agyEndedListed = 40
	// agyAskTimeout bounds reading agy's conversations, and
	// agyModelsTimeout asking agy for its models.
	agyAskTimeout    = 3 * time.Second
	agyModelsTimeout = 15 * time.Second
)

// agyStateCommand is the title command agy sessions run with: this y,
// keeping their states for Marmota.
func agyStateCommand() string {
	exe, err := agyStateBinary()
	if err != nil {
		exe = "y"
	}
	return shellQuote(exe) + " agy-state --dir " + shellQuote(agyStatesDir())
}

// agyCommand is agy with args, each quoted for sh.
func agyCommand(args ...string) string {
	parts := []string{agyBinary}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

// collectAgySessions lists the agy sessions that run in Marmota's tmux, off
// the screen's loop: each window named for agy. agy names a session only as
// its first turn starts: until then, as for one >agy opened, the window is
// listed as a session starting, by its window's name (see agyUnnamed). It
// names each window for its session once the id is known.
func collectAgySessions() []claudesession.Session {
	if !useTmuxSessions() || !tmuxServerRunning() {
		return nil
	}
	c, err := localTmux()
	if err != nil {
		return nil
	}
	windows, err := c.Windows()
	if err != nil {
		return nil
	}
	states := agysession.States(agyStatesDir())
	var out []claudesession.Session
	for _, w := range windows {
		who, id, ok := sessionhost.SessionOf(w.Name)
		if !ok || who != agent.Antigravity {
			continue
		}
		st, known := states[w.PaneID]
		if !known || st.ConversationID == "" {
			if !strings.HasPrefix(id, temporaryWindow) { // a program's own, never listed
				out = append(out, agyUnnamed(w, st))
			}
			continue
		}
		if name := agent.Antigravity.Window(st.ConversationID); w.Name != name {
			if err := c.Rename(w.ID, name); err != nil {
				slog.Debug("Could not name an agy session's window", "session", st.ConversationID, "error", err)
			}
		}
		out = append(out, agySession(w, st))
	}
	if len(out) > 0 {
		agyTitles(out)
	}
	return out
}

// agySession is the running session a window shows, as its state and its
// transcript tell it.
func agySession(w sessionhost.Window, st agysession.State) claudesession.Session {
	s := claudesession.Session{
		ID: st.ConversationID, Agent: agent.Antigravity, Cwd: firstNonEmpty(st.Cwd, w.Cwd), Live: true,
		Status: st.Status(), RawStatus: st.AgentState, TTY: w.TTY, StartedAt: st.At,
		TranscriptPath: agysession.TranscriptPath(agyHome(), st.ConversationID),
		RemoteControl:  agyRemoteControl(w),
	}
	s.Model, s.Effort = st.ModelAndEffort()
	if st.ToolConfirmationPending {
		s.PendingTool = "a tool"
	}
	summary, err := agysession.ReadKept(s.TranscriptPath)
	if err == nil {
		s.LastPrompt, s.LastActivity, s.EditedFiles = summary.LastPrompt, summary.LastActivity, summary.EditedFiles
		if n := len(summary.Turns); n > 0 && s.Status == claudesession.StatusIdle {
			s.LastTurnEnd = summary.Turns[n-1].RepliedAt
		}
	}
	return s
}

// agyUnnamed is a window whose agy session hasn't started a turn, so has no
// id: listed as starting, by its window's name, and waiting for its first
// message, unless the state agy last gave says it works. Its pane is read
// for what it asks first, such as whether to trust its folder.
func agyUnnamed(w sessionhost.Window, st agysession.State) claudesession.Session {
	s := claudesession.Session{ID: w.Name, Agent: agent.Antigravity, Cwd: firstNonEmpty(st.Cwd, w.Cwd), Live: true,
		Starting: true, Status: claudesession.StatusIdle, TTY: w.TTY, StartedAt: st.At,
		RemoteControl: agyRemoteControl(w)}
	if st.Status() == claudesession.StatusWorking {
		s.Status, s.PendingTool = claudesession.StatusWorking, "starting"
	}
	return s
}

// agyRemoteControl reports a window whose agy started with Remote Control:
// agy's state doesn't say, the command it was started with does.
func agyRemoteControl(w sessionhost.Window) bool {
	command, _, _ := strings.Cut(w.Command, " "+shellQuote("-i")+" ") // what follows is the first message
	flag := agent.Get(agent.Antigravity).RemoteControl
	return slices.ContainsFunc(strings.Fields(command), func(word string) bool {
		return strings.Trim(word, "'") == flag
	})
}

// withoutAgyStarts leaves out the unnamed agy windows that sessions the Ask
// box started run in: the box shows a row of its own for each until agy
// names it.
func (m *model) withoutAgyStarts(sessions []claudesession.Session) []claudesession.Session {
	return slices.DeleteFunc(sessions, func(s claudesession.Session) bool {
		if !s.Starting {
			return false
		}
		pane, ok := m.weztermPaneForSession(s)
		for _, st := range m.ask.starts {
			if ok && st.agent == agent.Antigravity && st.paneID == pane.PaneID {
				return true
			}
		}
		return false
	})
}

// agyTitles gives sessions the titles agy keeps for them.
func agyTitles(sessions []claudesession.Session) {
	ctx, cancel := context.WithTimeout(context.Background(), agyAskTimeout)
	defer cancel()
	kept, err := agysession.ConversationsKept(ctx, agyHome(), agyEndedListed)
	if err != nil {
		return
	}
	titles := map[string]string{}
	for _, k := range kept {
		titles[k.ID] = k.Title
	}
	for i := range sessions {
		if t := titles[sessions[i].ID]; t != "" {
			sessions[i].Title, sessions[i].Named = t, true
		}
	}
}

// endedAgySessions are the conversations agy keeps, but those running.
func endedAgySessions(running map[string]bool) []claudesession.Session {
	ctx, cancel := context.WithTimeout(context.Background(), agyAskTimeout)
	defer cancel()
	kept, err := agysession.ConversationsKept(ctx, agyHome(), agyEndedListed)
	if err != nil {
		return nil
	}
	out := kept[:0]
	for _, s := range kept {
		if !running[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// agyModelID is the id agy's --model takes for the model a session says it
// runs, from what `agy models` printed last; "" when unknown.
func agyModelID(model string) string {
	data, err := os.ReadFile(filepath.Join(variable.MarmotaCacheDir, agyModelsFile))
	if err != nil {
		return ""
	}
	return agysession.ModelID(string(data), model)
}

// agyModels are the models agy offers, as `agy models` printed them last;
// nil until it has. Asked again in the background once a day.
func agyModels() []string {
	path := filepath.Join(variable.MarmotaCacheDir, agyModelsFile)
	info, err := os.Stat(path)

	if (err != nil || time.Since(info.ModTime()) > agyModelsEvery) && agyModelsAsked.CompareAndSwap(false, true) {
		go refreshAgyModels(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return agysession.ParseModels(string(data))
}

// refreshAgyModels keeps what `agy models` prints, when it lists any.
func refreshAgyModels(path string) {
	ctx, cancel := context.WithTimeout(context.Background(), agyModelsTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, agyBinary, "models").Output()
	if err != nil || len(agysession.ParseModels(string(out))) == 0 {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o750) == nil {
		_ = os.WriteFile(path, out, 0o600)
	}
}

// nearestAgyNotes is the notes nearest to dir that agy reads: GEMINI.md, or
// AGENTS.md, which it reads too.
func nearestAgyNotes(dir string) string {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		for _, name := range []string{"GEMINI.md", "AGENTS.md"} {
			//nolint:gosec // the folders above the panel's, as nearestAgentsNotes looks
			if info, err := os.Stat(filepath.Join(d, name)); err == nil && !info.IsDir() {
				return filepath.Join(d, name)
			}
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}
