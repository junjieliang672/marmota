// Package agysession reads the sessions of Google's Antigravity CLI (agy)
// for Marmota: what each running one does, its conversation and the files
// it changed, and the conversations it keeps.
//
// agy has no list of its running sessions to ask. What it does offer is a
// title command (its settings' "title"): a program it runs each time the
// session's state changes, with the state as JSON on its stdin. Marmota
// starts every agy session with `y agy-state` as that command, for that
// launch only (--settings), and keeps the last state of each by the tmux
// pane it came from: which conversation the pane runs, and whether it works
// or waits.
package agysession

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// State is what agy said of a session last.
type State struct {
	// ConversationID is the session's: "" until its first turn starts.
	ConversationID string `json:"conversation_id"`
	Cwd            string `json:"cwd"`
	// AgentState is "initializing", "idle", "working", "tool_use",
	// "reviewing", "authenticating" or "error".
	AgentState string `json:"agent_state"`
	// ToolConfirmationPending is set while it asks before a tool.
	ToolConfirmationPending bool `json:"tool_confirmation_pending,omitempty"`
	Model                   *struct {
		ID     string `json:"id"`
		Effort string `json:"effort"`
	} `json:"model"`
	// Pane is the tmux pane it runs in, "%12", and At when it said so:
	// Marmota's, not agy's.
	Pane string    `json:"pane"`
	At   time.Time `json:"at"`
}

// Status is what the session does, as Marmota names it.
func (s State) Status() claudesession.Status {
	switch {
	case s.ToolConfirmationPending, s.AgentState == "authenticating":
		return claudesession.StatusWaiting
	case s.AgentState == "working", s.AgentState == "tool_use", s.AgentState == "reviewing",
		s.AgentState == "initializing":
		return claudesession.StatusWorking
	default:
		return claudesession.StatusIdle
	}
}

// ModelAndEffort are what it answers with, as agy names them.
func (s State) ModelAndEffort() (string, string) {
	if s.Model == nil {
		return "", ""
	}
	return s.Model.ID, s.Model.Effort
}

// Record keeps what agy wrote to r, its title command's stdin, as the
// state of the session in pane, in dir: a file a pane, written whole.
func Record(dir, pane string, r io.Reader) error {
	var s State
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return err
	}
	s.Pane, s.At = pane, time.Now()
	return write(dir, s)
}

// write keeps s as its pane's state, in dir.
func write(dir string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	path := filepath.Join(dir, paneFile(s.Pane))
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Moved records that the session in pane works in cwd now, as Marmota
// starts it again there: agy says so itself only once its state changes
// next, which waits for you when it asks whether to trust the folder.
func Moved(dir, pane, cwd string) error {
	data, err := os.ReadFile(filepath.Join(dir, paneFile(pane)))
	if err != nil {
		return err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	s.Cwd = cwd
	return write(dir, s)
}

// States are the sessions' last states in dir, by pane.
func States(dir string) map[string]State {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make(map[string]State, len(entries))
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var s State
		if json.Unmarshal(data, &s) == nil && s.Pane != "" {
			out[s.Pane] = s
		}
	}
	return out
}

// Forget drops the state of the session in pane, once the pane is gone.
func Forget(dir, pane string) {
	_ = os.Remove(filepath.Join(dir, paneFile(pane)))
}

// paneFile names the file of a pane's state: "%12" is "pane-12.json".
func paneFile(pane string) string {
	return "pane-" + strings.TrimPrefix(pane, "%") + ".json"
}
