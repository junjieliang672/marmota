package internal

import (
	"errors"
	"os"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	askui "github.com/junjieliang672/marmota/src/internal/ui/ask"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudeask"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
	"github.com/junjieliang672/marmota/src/pkg/codexsession"
)

// codexDriver is Codex's: it names its sessions itself, so a start is found
// by its folder and time (findCodexStart); its sessions are listed, sent to,
// renamed, moved and interrupted through Codex's server (codex_sessions.go).
type codexDriver struct{}

// codexEffortsFallback are the efforts offered when Codex's list of models
// can't be read.
var codexEffortsFallback = []string{"low", "medium", "high", "xhigh"} //nolint:gochecknoglobals // fixed list

func (codexDriver) offer(m *model) askui.AgentOffer {
	models := codexsession.Models(codexHome())
	own, _ := codexsession.Defaults(codexHome())
	m.ask.codexModel = own
	return codexOffer(models, own)
}

// codexOffer is what the Ask box offers a Codex session: the models Codex's
// picker offers, the efforts each takes, and medium to start at, unless
// the model doesn't take it: then its own. own is Codex's own model.
func codexOffer(models []codexsession.Model, own string) askui.AgentOffer {
	efforts := func(model string) []string {
		if model == "" {
			model = own
		}
		efforts := codexEffortsFallback
		for _, m := range models {
			if m.ID == model && len(m.Efforts) > 0 {
				efforts = m.Efforts
			}
		}
		return append([]string{""}, efforts...)
	}
	ids := []string{""}
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	if len(models) == 0 {
		ids = nil // unknown: whatever was chosen stays
	}
	return askui.AgentOffer{
		Models:  ids,
		Efforts: efforts,
		StartEffort: func(model string) string {
			if model == "" {
				model = own
			}
			for _, m := range models {
				if m.ID == model && m.DefaultEffort != "" && !slices.Contains(m.Efforts, codexStartEffort) {
					return m.DefaultEffort
				}
			}
			return codexStartEffort
		},
		DefaultModel: own,
	}
}

func (codexDriver) launchCommand() string { return codexLaunch(codexsession.LaunchArgs()...) }

func (codexDriver) notes(dir string) string { return nearestAgentsNotes(dir) }

func (codexDriver) newStartID() string { return newCodexStartID() }

// startSession starts a Codex session in a hidden pane, in the model and
// effort the box shows. id names it until it is found (see findCodexStart).
// The question waits until then: it goes through Codex's server with the
// effort, which as a flag would keep the session off that server (see
// codexsession.PermissionArgs).
func (codexDriver) startSession(m *model, folder, id, question string) (tea.Cmd, error) {
	if m.codexStartWaiting(folder) {
		return nil, errors.New("a Codex session is still starting in " + folderName(folder) +
			": send again once it is listed")
	}
	home, _ := os.UserHomeDir()
	c := &m.sessions.composer
	model, effort := c.Choices()
	st := &askStart{id: id, folder: folder, agent: agent.Codex, title: oneLine(c.Value()),
		turn: codexsession.TurnOptions{Effort: effort}}
	st.queued = []askQueued{{
		prompt:   claudeask.Prompt(question, m.agentAskContext(agent.Codex), home),
		draft:    c.Value(),
		mentions: c.Mentions(),
	}}
	args := append(codexsession.LaunchArgs(), codexsession.ModelArgs(model)...)
	st.began = time.Now()
	paneID, err := m.launchParkedAgent(folder, codexLaunch(args...), agent.Codex, "")
	if err != nil {
		return nil, err
	}
	st.paneID = paneID
	if m.ask.starts == nil {
		m.ask.starts = make(map[string]*askStart)
	}
	m.ask.starts[id] = st
	m.flashClaude("Started a background session in " + folderName(folder))
	return m.watchAskStart(id), nil
}

func (codexDriver) findStart(m *model, st *askStart) (claudesession.Session, bool) {
	if st.resumed { // it keeps its id
		s, ok := m.claude.snapshot.Find(st.id)
		return s, ok && s.Live
	}
	return m.findCodexStart(st)
}

func (codexDriver) attachPane(m *model, id string, paneID int) { m.attachCodexPane(id, paneID) }

func (codexDriver) sendQueued(_ *model, title string, st *askStart) tea.Cmd {
	prompts := make([]string, len(st.queued))
	for i, q := range st.queued {
		prompts[i] = q.prompt
	}
	draft, mentions := joinQueued(st.queued)
	return sendToCodex(st.id, title, prompts, draft, mentions, st.turn)
}

func (codexDriver) resumeCommand(s claudesession.Session) string {
	return codexLaunch(append([]string{"resume", s.ID}, codexsession.LaunchArgs()...)...)
}

func (codexDriver) resumeWithCommand(s claudesession.Session, model, _, prompt string) string {
	args := append([]string{"resume", s.ID}, codexsession.LaunchArgs()...)
	args = append(args, codexsession.ModelArgs(model)...)
	return codexLaunch(append(args, "--", prompt)...)
}

func (codexDriver) forkCommand(s claudesession.Session) (string, error) {
	return forkCodexCommand(s), nil
}

// forked notes a fork's pane: Codex names the forked session only once it
// has started, and titles its pane as the session it forked.
func (codexDriver) forked(m *model, s claudesession.Session, paneID int) {
	m.codex.forks = append(m.codex.forks, codexFork{parent: s.ID, paneID: paneID, began: time.Now()})
}

func (codexDriver) show(m *model, s claudesession.Session, focus bool) (string, error) {
	return m.jumpToCodexSession(s, focus)
}

// movedCommand resumes a Codex session with its own settings.
func (d codexDriver) movedCommand(s claudesession.Session) string { return d.resumeCommand(s) }

// promptEmpty is always so for Codex, whose prompt isn't read: a session
// moves once it has ended its turn.
func (codexDriver) promptEmpty(int) bool { return true }

func (codexDriver) sending(m *model, s claudesession.Session) askui.Sending { return m.codexSending(s) }

func (codexDriver) send(m *model, s claudesession.Session, question string) (tea.Cmd, error) {
	return m.sendToCodexSession(s, question), nil
}

// interrupt stops a turn first: Codex's server finishes a turn its window
// has left.
func (codexDriver) interrupt(s claudesession.Session) error {
	if s.Status == claudesession.StatusIdle {
		return nil
	}
	return codexInterrupt(codexHome(), s.ID)
}

// stopWithoutPane has nothing more to do: its turn is stopped, and with no
// window there is nothing else.
func (codexDriver) stopWithoutPane(claudesession.Session) error { return nil }

// move moves a session through Codex's server, from its next turn.
func (codexDriver) move(m *model, s claudesession.Session, msg claudeMovedMsg) tea.Cmd {
	// Its pane's title names the folder it leaves until Codex sets it
	// again: the pane is known by the session from here on.
	m.recordCodexPane(s.ID, msg.paneID)
	home := codexHome()
	msg.codexID = s.ID
	return func() tea.Msg {
		msg.err = codexMove(home, msg.codexID, msg.folder)
		return msg
	}
}

func (codexDriver) incremental() bool { return false }

func (codexDriver) mention(claudesession.Session) (string, bool) { return "", false }

// rename names a session through Codex's server, as Codex's own rename does.
func (codexDriver) rename(m *model, s claudesession.Session, name string) tea.Cmd {
	if name == "" {
		m.flashClaude("Give it a name: Codex can't clear one")
		return nil
	}
	m.setClaudeSessionTitle(s.ID, name)
	home, id := codexHome(), s.ID
	return func() tea.Msg {
		return claudeRenamedMsg{id: id, name: name, err: codexRename(home, id, name), final: true}
	}
}

func (codexDriver) renameEnded(s claudesession.Session, name string) error {
	return codexsession.Rename(codexHome(), s.ID, name)
}

func (codexDriver) editTools() string { return "Codex's patch tool" }

// diffView diffs a file from the changes Codex's rollout records, with
// their diffs, instead of keeping backups.
func (codexDriver) diffView(_ string, ref touchedSessionRef, path string, width int) diffView {
	return codexDiffView(path, cachedCodexChanges(ref.transcript)[path], width)
}

func (codexDriver) conversation(s claudesession.Session, limit int) ([]claudesession.Turn, error) {
	return codexsession.Conversation(s.TranscriptPath, limit)
}

func (codexDriver) questionLines(screen string) ([]string, bool) { return codexQuestionLines(screen) }
