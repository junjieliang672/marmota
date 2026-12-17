package internal

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	askui "github.com/junjieliang672/marmota/src/internal/ui/ask"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudeask"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// agentDriver is what the sessions of one agent do their own way: how they
// start, resume and fork, how a message reaches them, how they are renamed,
// moved and stopped, how their conversation and changes are read, and what
// a question they ask looks like on screen. Marmota asks the driver of a
// session's agent (driverOf) instead of telling agents apart itself. Each
// agent's driver is in a file of its own, agent_<name>.go; an agent more is
// one more there, in drivers, and in package agent's registry.
//
//nolint:interfacebloat // one agent's whole surface: each method is a place where agents differ
type agentDriver interface {
	// offer is what the Ask box offers a new session of the agent.
	offer(m *model) askui.AgentOffer
	// launchCommand opens the agent in a folder, beside Marmota: the command
	// prompt's command for it.
	launchCommand() string
	// notes is the project notes file nearest to dir that the agent reads.
	notes(dir string) string

	// newStartID names a session the Ask box is about to start: its own id
	// when the agent takes one up front, else one the start is known by
	// until startFound finds the session.
	newStartID() string
	// startSession starts a session in folder in the background, with
	// question as its first message, in what the Ask box chose.
	startSession(m *model, folder, id, question string) (tea.Cmd, error)
	// findStart is the session a start made, once the agent lists it:
	// under the start's id, or, for an agent that names its sessions
	// itself, under the one it chose.
	findStart(m *model, st *askStart) (claudesession.Session, bool)
	// attachPane notes the pane session id runs in, for an agent whose
	// panes Marmota can't tell from their titles.
	attachPane(m *model, id string, paneID int)
	// sendQueued sends what you sent a new session before its first reply,
	// oldest first.
	sendQueued(m *model, title string, st *askStart) tea.Cmd

	// resumeCommand resumes s as it ran, with no message.
	resumeCommand(s claudesession.Session) string
	// resumeWithCommand resumes s with prompt as its next message, in the
	// model and effort chosen.
	resumeWithCommand(s claudesession.Session, model, effort, prompt string) string
	// forkCommand continues a copy of s in a new worktree.
	forkCommand(s claudesession.Session) (string, error)
	// forked is told of a fork of s started in a pane: the agent may only
	// name its session later.
	forked(m *model, s claudesession.Session, paneID int)
	// movedCommand resumes s as it ran, as it moves into Marmota's tmux
	// from a WezTerm pane an older Marmota started it in.
	movedCommand(s claudesession.Session) string
	// promptEmpty reports that the prompt of the session in paneID holds
	// nothing typed, so closing and resuming it loses nothing.
	promptEmpty(paneID int) bool

	// show shows s beside Marmota: its pane, or a new one that attaches to
	// it or resumes it; with focus the keyboard goes there too.
	show(m *model, s claudesession.Session, focus bool) (string, error)
	// sending says what sending to the running session s does.
	sending(m *model, s claudesession.Session) askui.Sending
	// send sends question to the running session s.
	send(m *model, s claudesession.Session, question string) (tea.Cmd, error)
	// interrupt stops the turn s runs, where the agent runs it outside its
	// window, before the window closes.
	interrupt(s claudesession.Session) error
	// stopWithoutPane stops s when no pane shows it.
	stopWithoutPane(s claudesession.Session) error
	// move has the running session s work in folder from now on.
	move(m *model, s claudesession.Session, msg claudeMovedMsg) tea.Cmd
	// incremental reports a conversation read a piece at a time: the
	// transcript's tail first, then what is written after it.
	incremental() bool

	// mention is how a message to the agent names another session, by its
	// name; false when the agent has no way to.
	mention(s claudesession.Session) (string, bool)
	// rename names the listed session s; "" gives back the agent's own
	// title, where it can.
	rename(m *model, s claudesession.Session, name string) tea.Cmd
	// renameEnded names an ended session the sessions list doesn't list.
	renameEnded(s claudesession.Session, name string) error

	// editTools names the tools whose changes the agent records: a
	// session's changed files are those.
	editTools() string
	// diffView diffs a file the session ref changed, width wide.
	diffView(configDir string, ref touchedSessionRef, path string, width int) diffView

	// conversation reads the last limit turns of s.
	conversation(s claudesession.Session, limit int) ([]claudesession.Turn, error)
	// questionLines are the lines of the question the agent's screen shows,
	// and false when it shows none.
	questionLines(screen string) ([]string, bool)
}

// drivers are the agents' drivers, by agent.
//
//nolint:gochecknoglobals // the list of drivers
var drivers = map[agent.ID]agentDriver{
	agent.Claude:      claudeDriver{},
	agent.Codex:       codexDriver{},
	agent.Antigravity: agyDriver{},
}

// driverOf is the driver of an agent: Claude Code's for "", which a session
// whose agent was never set holds.
func driverOf(id agent.ID) agentDriver {
	if d, ok := drivers[id.Or()]; ok {
		return d
	}
	return drivers[agent.Claude]
}

// driverFor is the driver of the agent s runs in.
func driverFor(s claudesession.Session) agentDriver {
	return driverOf(s.AgentID())
}

// askAgent is the agent a new session the Ask box starts runs in (tab
// chooses).
func (m *model) askAgent() agent.ID {
	return m.sessions.composer.Agent()
}

// setAskOffers gives the Ask box what each agent offers its new sessions,
// as the box opens.
func (m *model) setAskOffers() {
	for _, id := range agent.IDs() {
		m.sessions.composer.SetOffer(id, driverOf(id).offer(m))
	}
}

// aOrAn is name after "a" or "an": "an Antigravity", "a Codex".
func aOrAn(name string) string {
	if name != "" && strings.ContainsRune("AEIOUaeiou", rune(name[0])) {
		return "an " + name
	}
	return "a " + name
}

// agentCommandsText names the commands that start each agent, after prefix,
// the command prompt's key: ">claude or >codex".
func agentCommandsText(prefix string) string {
	ids := agent.IDs()
	words := make([]string, len(ids))
	for i, id := range ids {
		words[i] = prefix + id.Command()
	}
	last := len(words) - 1
	if last <= 0 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:last], ", ") + " or " + words[last]
}

// remoteControlCommandsText names the command prompt's commands that start
// a session with Remote Control: "agy rc, claude rc".
func remoteControlCommandsText() string {
	var words []string
	for _, a := range agent.All() {
		if a.RemoteControl != "" {
			words = append(words, a.ID.Command()+" rc")
		}
	}
	return strings.Join(words, ", ")
}

// agentAskContext is the context a request to an agent's session goes with:
// what the focused panel shows, and the notes the agent reads.
func (m *model) agentAskContext(id agent.ID) claudeask.Context {
	c := m.askContext()
	c.Notes = driverOf(id).notes(m.getFocusedFilePanel().location)
	return c
}
