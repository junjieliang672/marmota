package internal

import (
	"errors"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/junjieliang672/marmota/src/internal/common"
	askui "github.com/junjieliang672/marmota/src/internal/ui/ask"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudeask"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// claudeDriver is Claude Code's: it takes a session's id up front
// (--session-id), lists its sessions with `claude agents --json`, and a
// message reaches one typed into its prompt.
type claudeDriver struct{}

// skipPermissions starts every session the Ask box starts or resumes: none
// stops to ask before a tool.
const skipPermissions = "--dangerously-skip-permissions"

func (claudeDriver) offer(m *model) askui.AgentOffer {
	return askui.AgentOffer{
		Models:      claudeask.Models,
		Efforts:     func(string) []string { return claudeask.Efforts },
		ResetEffort: "medium",
		// What a session gets with Claude Code's own: its settings'.
		DefaultModel: m.ask.defaultModel, DefaultEffort: m.ask.defaultEffort,
	}
}

func (claudeDriver) launchCommand() string { return "claude " + skipPermissions }

func (claudeDriver) notes(dir string) string { return nearestClaudeNotes(dir) }

func (claudeDriver) newStartID() string { return newAskSessionID() }

func (claudeDriver) startSession(m *model, folder, id, question string) (tea.Cmd, error) {
	home, _ := os.UserHomeDir()
	prompt := claudeask.Prompt(question, m.agentAskContext(agent.Claude), home)
	c := &m.sessions.composer
	model, effort := c.Choices()
	parts := []string{"claude", "--session-id", shellQuote(id), skipPermissions}
	for _, arg := range claudeask.ChoiceArgs(model, effort) {
		parts = append(parts, shellQuote(arg))
	}
	command := strings.Join(append(parts, "--", shellQuote(prompt)), " ")
	paneID, err := m.launchParkedAgent(folder, command, agent.Claude, id)
	if err != nil {
		return nil, err
	}
	if m.ask.starts == nil {
		m.ask.starts = make(map[string]*askStart)
	}
	m.ask.starts[id] = &askStart{id: id, paneID: paneID, folder: folder, title: oneLine(c.Value()),
		began: time.Now(), agent: agent.Claude}
	m.flashClaude("Started a background session in " + folderName(folder))
	return m.watchAskStart(id), nil
}

func (claudeDriver) findStart(m *model, st *askStart) (claudesession.Session, bool) {
	s, ok := m.claude.snapshot.Find(st.id)
	return s, ok && s.Live
}

func (claudeDriver) attachPane(*model, string, int) {}

func (claudeDriver) sendQueued(_ *model, title string, st *askStart) tea.Cmd {
	queued, paneID := st.queued, st.paneID
	return func() tea.Msg {
		for i, q := range queued {
			if _, err := sendToClaudePrompt(paneID, q.prompt); err != nil {
				draft, mentions := joinQueued(queued[i:])
				return askDelegatedMsg{title: title, draft: draft, mentions: mentions, err: err}
			}
		}
		return askDelegatedMsg{title: title}
	}
}

func (claudeDriver) resumeCommand(s claudesession.Session) string {
	command := "claude --resume " + shellQuote(s.ID) + " " + skipPermissions
	for _, arg := range sessionNameArgs(s) {
		command += " " + shellQuote(arg)
	}
	if s.RemoteControl {
		command += " --remote-control"
	}
	return command
}

func (claudeDriver) resumeWithCommand(s claudesession.Session, model, effort, prompt string) string {
	args := append([]string{skipPermissions}, claudeask.ChoiceArgs(model, effort)...)
	return claudeResumeCommand(s.ID, append(args, sessionNameArgs(s)...), prompt)
}

func (claudeDriver) forkCommand(s claudesession.Session) (string, error) {
	command := "claude --resume " + shellQuote(s.ID) + " --fork-session --worktree " + skipPermissions
	if s.RemoteControl {
		command += " --remote-control"
	}
	return command, nil
}

func (claudeDriver) forked(*model, claudesession.Session, int) {}

func (claudeDriver) movedCommand(s claudesession.Session) string { return movedSessionCommand(s) }

func (claudeDriver) promptEmpty(paneID int) bool { return claudePromptEmpty(paneID) }

func (claudeDriver) show(m *model, s claudesession.Session, focus bool) (string, error) {
	return m.showClaudeCodeSession(s, focus)
}

func (claudeDriver) sending(m *model, s claudesession.Session) askui.Sending {
	if s.App != nil {
		return askui.Sending{Text: "on another computer: enter opens it in the Claude app", Fixed: true}
	}
	if _, inPane := m.weztermPaneForSession(s); !s.Live || !inPane {
		return askui.Sending{Text: "can't reach it: it is no longer in a WezTerm pane", Fixed: true}
	}
	if s.Status == claudesession.StatusWaiting {
		return askui.Sending{Text: "it asks you something: " + firstKey(common.Hotkeys.OpenAskBar) +
			" in the list answers it", Fixed: true}
	}
	return askui.Sending{Text: "typed into its pane (" + m.sessionPlace(s) + ")", Fixed: true, Usual: true,
		Model: s.Model, Effort: s.Effort}
}

func (claudeDriver) send(m *model, s claudesession.Session, question string) (tea.Cmd, error) {
	if s.App != nil {
		return nil, errors.New(s.DisplayTitle() + " is on another computer: enter opens it in the Claude app")
	}
	return m.typeIntoSession(s, question, claudeKeys)
}

func (claudeDriver) interrupt(claudesession.Session) error { return nil }

func (claudeDriver) stopWithoutPane(s claudesession.Session) error {
	return stopClaudeCodeWithoutPane(s)
}

func (claudeDriver) move(_ *model, _ claudesession.Session, msg claudeMovedMsg) tea.Cmd {
	return moveClaudeCodeSession(msg)
}

func (claudeDriver) incremental() bool { return true }

func (claudeDriver) mention(s claudesession.Session) (string, bool) {
	return sessionMention(s.Name), true
}

func (claudeDriver) rename(m *model, s claudesession.Session, name string) tea.Cmd {
	return m.renameClaudeCodeSession(s, name)
}

func (claudeDriver) renameEnded(s claudesession.Session, name string) error {
	return claudesession.SetCustomTitle(s.TranscriptPath, s.ID, name)
}

func (claudeDriver) editTools() string { return "Claude Code's Edit or Write tools" }

func (claudeDriver) diffView(configDir string, ref touchedSessionRef, path string, width int) diffView {
	return claudeCodeDiffView(configDir, ref, path, width)
}

func (claudeDriver) conversation(s claudesession.Session, limit int) ([]claudesession.Turn, error) {
	return claudesession.Conversation(s.TranscriptPath, limit)
}

func (claudeDriver) questionLines(screen string) ([]string, bool) { return claudeQuestionLines(screen) }
