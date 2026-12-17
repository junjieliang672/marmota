package internal

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	askui "github.com/junjieliang672/marmota/src/internal/ui/ask"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/agysession"
	"github.com/junjieliang672/marmota/src/pkg/claudeask"
	"github.com/junjieliang672/marmota/src/pkg/claudeprompt"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// agyDriver is Antigravity's (agy): its sessions run in Marmota's tmux, a
// message reaches one typed into its prompt, and it names a session itself,
// once the session's first turn starts (agy_sessions.go).
type agyDriver struct{}

// agyKeys are agy's prompt box, "> " between two rules, and its keys. agy
// has nothing that sets a half-written message aside, so nothing is typed
// into a box that holds something; ctrl+U empties the box.
//
//nolint:gochecknoglobals // fixed keys
var agyKeys = promptKeys{box: claudeprompt.Style{Marker: '>', Space: " ", GreyHint: true}, undo: "\x15"}

func (agyDriver) offer(*model) askui.AgentOffer {
	var models []string
	if listed := agyModels(); len(listed) > 0 {
		models = append([]string{""}, listed...)
	}
	return askui.AgentOffer{Models: models, Efforts: func(string) []string { return agysession.Efforts }}
}

func (agyDriver) launchCommand() string {
	return agyCommand(agysession.StartArgs(agyStateCommand())...)
}

func (agyDriver) notes(dir string) string { return nearestAgyNotes(dir) }

func (agyDriver) newStartID() string {
	return "agy-start-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// startSession starts agy in a hidden window, and types the question in as
// its first message once agy shows its prompt (typeFirst): given with -i,
// agy 1.5.31 drops it when it first asks whether to trust the folder, which
// it asks of every folder it hasn't been told to trust, a repository's
// subfolders too. id names the start until agy names the session.
func (agyDriver) startSession(m *model, folder, id, question string) (tea.Cmd, error) {
	home, _ := os.UserHomeDir()
	prompt := claudeask.Prompt(question, m.agentAskContext(agent.Antigravity), home)
	c := &m.sessions.composer
	model, effort := c.Choices()
	args := append(agysession.StartArgs(agyStateCommand()), agysession.ChoiceArgs(model, effort)...)
	paneID, err := m.launchParkedAgent(folder, agyCommand(args...), agent.Antigravity, "")
	if err != nil {
		return nil, err
	}
	if m.ask.starts == nil {
		m.ask.starts = make(map[string]*askStart)
	}
	m.ask.starts[id] = &askStart{id: id, paneID: paneID, folder: folder, title: oneLine(c.Value()),
		began: time.Now(), agent: agent.Antigravity, firstKeys: agyKeys,
		first: &askQueued{prompt: prompt, draft: c.Value(), mentions: c.Mentions()}}
	m.flashClaude("Started a background session in " + folderName(folder))
	return m.watchAskStart(id), nil
}

// findStart is the agy session listed in the pane the start opened.
func (agyDriver) findStart(m *model, st *askStart) (claudesession.Session, bool) {
	for _, s := range m.claude.snapshot.Live {
		if s.AgentID() != agent.Antigravity || s.Starting { // not named yet
			continue
		}
		if s.ID == st.id {
			return s, true
		}
		if pane, ok := m.weztermPaneForSession(s); ok && pane.PaneID == st.paneID {
			return s, true
		}
	}
	return claudesession.Session{}, false
}

func (agyDriver) attachPane(*model, string, int) {}

func (agyDriver) sendQueued(_ *model, title string, st *askStart) tea.Cmd {
	queued, paneID := st.queued, st.paneID
	return func() tea.Msg {
		for i, q := range queued {
			if _, err := sendToPrompt(paneID, q.prompt, agyKeys); err != nil {
				draft, mentions := joinQueued(queued[i:])
				return askDelegatedMsg{title: title, draft: draft, mentions: mentions, err: err}
			}
		}
		return askDelegatedMsg{title: title}
	}
}

// resumeCommand resumes s, with Remote Control when it runs with it, as
// when = starts it again in another folder: agy doesn't keep whether an
// ended one had it.
func (agyDriver) resumeCommand(s claudesession.Session) string {
	args := append([]string{"--conversation", s.ID}, agysession.StartArgs(agyStateCommand())...)
	if s.RemoteControl {
		args = append(args, agent.Get(agent.Antigravity).RemoteControl)
	}
	return agyCommand(args...)
}

func (agyDriver) resumeWithCommand(s claudesession.Session, model, effort, prompt string) string {
	args := append([]string{"--conversation", s.ID}, agysession.StartArgs(agyStateCommand())...)
	args = append(args, agysession.ChoiceArgs(model, effort)...)
	return agyCommand(append(args, "-i", prompt)...)
}

// forkCommand: Marmota doesn't fork an agy session. agy can (tried with
// 1.5.31): a window that resumes the conversation and is typed /fork into
// goes on as a copy, the original untouched; agy has no --worktree, so
// Marmota would make the worktree, and agy asks to trust each new folder.
// Left out on 2026-12-16, as not wanted.
func (agyDriver) forkCommand(claudesession.Session) (string, error) {
	return "", errors.New("an Antigravity session isn't forked from Marmota: /fork in it switches it to a copy")
}

func (agyDriver) forked(*model, claudesession.Session, int) {}

// movedCommand resumes s as it runs: resumed, agy takes the model its
// settings name, not the one the session ran with, so that one is given.
func (d agyDriver) movedCommand(s claudesession.Session) string {
	command := d.resumeCommand(s)
	if id := agyModelID(s.Model); id != "" {
		command += " --model " + shellQuote(id)
	}
	return command
}

func (agyDriver) promptEmpty(paneID int) bool {
	box, err := readPrompt(paneID, agyKeys.box)
	return err == nil && box.Shown && strings.TrimSpace(box.Text) == ""
}

func (agyDriver) show(m *model, s claudesession.Session, focus bool) (string, error) {
	title := s.DisplayTitle()
	if pane, ok := m.weztermPaneForSession(s); ok {
		return m.showWeztermPaneForSession(pane, title, focus)
	}
	if s.Live {
		return "", errors.New(title + " runs in no window Marmota knows")
	}
	return m.launchVisibleAgent(m.claudeSessionDir(s), agyDriver{}.resumeCommand(s), agent.Antigravity,
		"Resumed "+title, focus, s.ID)
}

// sending: typed into its prompt, as for Claude Code.
func (agyDriver) sending(m *model, s claudesession.Session) askui.Sending {
	return claudeDriver{}.sending(m, s)
}

func (agyDriver) send(m *model, s claudesession.Session, question string) (tea.Cmd, error) {
	return m.typeIntoSession(s, question, agyKeys)
}

func (agyDriver) interrupt(claudesession.Session) error { return nil }

func (agyDriver) stopWithoutPane(claudesession.Session) error {
	return errors.New("it runs in no window Marmota knows")
}

func (agyDriver) incremental() bool { return false }

func (agyDriver) mention(claudesession.Session) (string, bool) { return "", false }

// rename types agy's own /rename into the session's prompt.
func (agyDriver) rename(m *model, s claudesession.Session, name string) tea.Cmd {
	pane, ok := m.weztermPaneForSession(s)
	if !ok || name == "" {
		m.flashClaude("Antigravity renames a running session, by a name: resume it first")
		return nil
	}
	m.setClaudeSessionTitle(s.ID, name)
	id, paneID := s.ID, pane.PaneID
	return func() tea.Msg {
		_, err := sendToPrompt(paneID, "/rename "+name, agyKeys)
		return claudeRenamedMsg{id: id, name: name, err: err, final: true}
	}
}

func (agyDriver) editTools() string { return "Antigravity's write_file or edit_file tools" }

// diffView shows a file's changes as agy's tool calls made them: it keeps
// no copy of a file from before.
func (agyDriver) diffView(_ string, ref touchedSessionRef, path string, width int) diffView {
	summary, _ := agysession.ReadKept(ref.transcript)
	return codexDiffView(path, summary.Changes[path], width)
}

func (agyDriver) conversation(s claudesession.Session, limit int) ([]claudesession.Turn, error) {
	return agysession.Conversation(s.TranscriptPath, limit)
}

func (agyDriver) questionLines(screen string) ([]string, bool) { return agyQuestionLines(screen) }

// agyQuestionLines cuts the question out of an agy screen: up from the line
// that says how to answer ("↑/↓ Navigate · enter Confirm") to the rule above
// it. over reports that the screen shows agy's prompt instead.
func agyQuestionLines(screen string) ([]string, bool) {
	lines := strings.Split(ansi.Strip(strings.ReplaceAll(screen, "\r", "")), "\n")
	end := -1
	for i := len(lines) - 1; i >= 0 && end < 0; i-- {
		if strings.Contains(lines[i], "enter Confirm") || strings.Contains(lines[i], "enter Select") {
			end = i
		}
	}
	if end < 0 {
		over := false
		for _, l := range lines {
			over = over || strings.Contains(l, "? for shortcuts")
		}
		return nil, over
	}
	start := max(0, end-claudeQuestionLookBack+1)
	for i := end - 1; i >= start; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "──") {
			start = i + 1
			break
		}
	}
	var out []string
	for _, l := range lines[start : end+1] {
		if l = strings.TrimRight(l, " "); strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	if len(out) > claudeQuestionMaxLines {
		out = out[len(out)-claudeQuestionMaxLines:]
	}
	return out, false
}
