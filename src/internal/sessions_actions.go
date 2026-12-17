package internal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/junjieliang672/marmota/src/internal/ui/notify"
	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

const maxModalTitleRunes = 40

func (m *model) visibleSessionID() string {
	if s, _, ok := m.visibleClaudeSessionPane(); ok {
		return s.ID
	}
	return ""
}

func (m *model) sessionPlace(s claudesession.Session) string {
	pane, ok := m.weztermPaneForSession(s)
	switch {
	case s.App != nil:
		return "in the Claude app"
	case ok && m.isClaudeSessionVisible(s):
		return "beside Marmota"
	case ok && inHiddenWorkspace(pane), ok && isTmuxPane(pane.PaneID):
		return "hidden"
	case ok:
		return "in another WezTerm tab"
	case s.Background:
		return "in the background"
	default:
		return "outside WezTerm"
	}
}

// newestFirstFiles lists changed files newest first, relative to the
// session's folder when they are inside it.
func newestFirstFiles(files []string, cwd string) []string {
	out := make([]string, 0, len(files))
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if cwd != "" {
			if rel, err := filepath.Rel(cwd, f); err == nil && !strings.HasPrefix(rel, "..") {
				f = rel
			}
		}
		out = append(out, tildePath(f))
	}
	return out
}

// focusClaudeSession shows a session beside Marmota and puts the keyboard
// in it; a finished session is resumed first.
func (m *model) focusClaudeSession(s claudesession.Session) {
	m.markClaudeSessionSeen(s)
	message, err := m.jumpToClaudeSession(s, true)
	if err != nil {
		slog.Error("Could not switch to Claude session", "session", s.ID, "error", err)
		m.flashClaude(err.Error())
		return
	}
	m.flashClaude(message)
}

// launchVisibleSession runs command in a new agent pane and shows it beside
// Marmota; with focus the keyboard moves into it.
func (m *model) launchVisibleSession(cwd, command, message string, focus bool, id string) (string, error) {
	return m.launchVisibleAgent(cwd, command, agent.Claude, message, focus, id)
}

// launchVisibleAgent starts an agent beside Marmota. When another agent
// is shown there, the new one takes its place and the other is parked. id
// is the session's, when known, to name its tmux window.
func (m *model) launchVisibleAgent(cwd, command string, provider agent.ID, message string,
	focus bool, id string,
) (string, error) {
	if m.tmuxSessionsOn() {
		paneID, err := m.startTmuxAgent(cwd, command, provider, id)
		if err != nil {
			return "", err
		}
		if _, err := m.showTmuxPane(paneID, "", focus); err != nil {
			return message, err
		}
		return message, nil
	}
	message, err := m.launchManagedSessionInWeztermAt(cwd, command, provider, message)
	if err != nil {
		return "", err
	}
	sessions := m.managedWeztermState.Sessions
	if len(sessions) == 0 {
		return message, nil
	}
	launched := sessions[len(sessions)-1]
	marmotaPaneID, err := currentWeztermPaneID()
	if err != nil {
		return message, nil //nolint:nilerr // launched; only the swap is skipped
	}
	if launched.VisibleSlot != managedAgentSlotOne {
		if err := m.foregroundManagedPane(marmotaPaneID, launched.PaneID); err != nil {
			return message, err
		}
	}
	if focus {
		if err := activateWeztermPane(cwd, launched.PaneID); err != nil {
			slog.Warn("Could not focus the new session's pane", "error", err)
		}
		return message, nil
	}
	// A new pane takes the keyboard; give it back, so the next key still
	// reaches Marmota.
	if err := activateWeztermPane(cwd, marmotaPaneID); err != nil {
		slog.Warn("Could not give the keyboard back to Marmota", "error", err)
	}
	return message, nil
}

// foregroundManagedPane shows a managed agent pane beside Marmota,
// parking the one shown there.
func (m *model) foregroundManagedPane(marmotaPaneID, paneID int) error {
	if isTmuxPane(paneID) {
		_, err := m.showTmuxPane(paneID, "", false)
		return err
	}
	state, err := m.foregroundManagedAgentSessionByPaneID(marmotaPaneID, m.managedWeztermState, paneID)
	if err != nil {
		return err
	}
	persistWeztermPaneLayoutState(marmotaPaneID, state)
	state.loaded = true
	m.setManagedWeztermState(marmotaPaneID, state)
	m.markPaneTabLocally(paneID)
	return nil
}

// launchParkedAgent starts an agent in a new pane in the hidden workspace,
// where it works without taking the place of the agent beside Marmota;
// the keyboard stays with Marmota. It returns the new pane.
func (m *model) launchParkedAgent(cwd, command string, provider agent.ID, id string) (int, error) {
	if m.tmuxSessionsOn() {
		return m.startTmuxAgent(cwd, command, provider, id)
	}
	marmotaPaneID, err := currentWeztermPaneID()
	if err != nil {
		return 0, err
	}
	state, err := loadWeztermPaneLayoutState(marmotaPaneID)
	if err != nil {
		slog.Warn("Ignoring unreadable WezTerm pane state", "paneID", marmotaPaneID, "error", err)
		state = weztermPaneLayoutState{}
	}
	if allPanes, listErr := listWeztermPanes(cwd); listErr == nil {
		state = pruneDeadManagedPanes(state, allPanes)
	}
	paneID, err := spawnBackgroundManagedSessionInWezterm(cwd, command)
	if err != nil {
		return 0, fmt.Errorf("failed to spawn background agent session: %w", err)
	}
	state.Sessions = append(state.Sessions, managedAgentSession{
		PaneID:      paneID,
		Provider:    provider,
		Cwd:         cwd,
		DisplayName: managedAgentFolderName(cwd),
		VisibleSlot: managedAgentHiddenSlot,
	})
	// Normalizing puts a session in front when none is, which would claim
	// the new one is beside Marmota: only a state with one there is.
	if len(state.ManagedPaneIDs) > 0 {
		state = normalizeWeztermPaneLayoutState(state)
	}
	persistWeztermPaneLayoutState(marmotaPaneID, state)
	state.loaded = true
	m.setManagedWeztermState(marmotaPaneID, state)
	// Should the new pane have taken the keyboard, Marmota takes it back.
	if err := activateWeztermPane(cwd, marmotaPaneID); err != nil {
		slog.Warn("Could not keep the keyboard in Marmota", "error", err)
	}
	return paneID, nil
}

// forkClaudeSession continues a copy of the session in a new git worktree.
func (m *model) forkClaudeSession(s claudesession.Session) {
	if s.Host != "" {
		m.flashClaude("Forking makes a git worktree on this computer; " + s.DisplayTitle() + " runs on " + s.Host)
		return
	}
	dir := m.claudeSessionDir(s)
	if !insideGitRepository(dir) {
		m.flashClaude("Forking makes a git worktree, and " + tildePath(dir) + " isn't in a git repository")
		return
	}
	command, err := driverFor(s).forkCommand(s)
	if err != nil {
		m.flashClaude(err.Error())
		return
	}
	message, err := m.launchVisibleAgent(dir, command, s.AgentID(), "Forked "+s.DisplayTitle()+" into a new worktree",
		true, "")
	if err != nil {
		slog.Error("Could not fork the session", "session", s.ID, "error", err)
		m.flashClaude(err.Error())
		return
	}
	driverFor(s).forked(m, s, m.lastLaunchedPaneID())
	m.flashClaude(message)
}

// insideGitRepository reports whether dir is in a git repository or
// worktree.
func insideGitRepository(dir string) bool {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

// renameClaudeSession renames a session the way Claude Code's own rename
// does, so `claude --resume`, the Claude app and the sheet all show the name.
// An empty name gives back Claude's own title.
func (m *model) renameClaudeSession(id, name string) tea.Cmd {
	s, ok := m.claude.snapshot.Find(id)
	if !ok {
		m.flashClaude("That session is no longer listed")
		return nil
	}
	// The same name again is still a rename for a running session Claude
	// Code registered under another one, as it does a resumed session: its
	// own /rename registers the name, so @name reaches it.
	registered := !s.Live || !s.Named || s.AgentID() != agent.Claude || s.App != nil || s.Name == "" ||
		s.Name == name
	if name == s.DisplayTitle() && registered {
		return nil
	}
	if s.App != nil {
		m.flashClaude(inTheClaudeApp)
		return nil
	}
	return driverFor(s).rename(m, s, name)
}

// renameClaudeCodeSession renames a Claude Code session: a running one by
// its own /rename, typed into its prompt, else in its transcript.
func (m *model) renameClaudeCodeSession(s claudesession.Session, name string) tea.Cmd {
	id := s.ID
	if name != "" && s.Live {
		if pane, inPane := m.weztermPaneForSession(s); inPane {
			// Renamed by its own /rename, so its pane shows the name at once.
			// The list shows it already.
			m.setClaudeSessionTitle(id, name)
			paneID := pane.PaneID
			return func() tea.Msg {
				_, err := sendToClaudePrompt(paneID, "/rename "+name)
				return claudeRenamedMsg{id: id, name: name, err: err}
			}
		}
	}
	m.nameClaudeSessionInTranscript(s, name, "")
	return nil
}

// claudeRenamedMsg reports a /rename typed into a running session, or a
// name an agent's server was given (final: there is no other way to name
// it).
type claudeRenamedMsg struct {
	id, name string
	err      error
	final    bool
}

func (m *model) applyClaudeRenamed(msg claudeRenamedMsg) {
	if msg.err == nil {
		m.flashClaude("Renamed to " + msg.name)
		return
	}
	if msg.final {
		slog.Error("Could not rename the session", "session", msg.id, "error", msg.err)
		m.flashClaude("Couldn't rename: " + msg.err.Error())
		return
	}
	slog.Info("Could not type /rename into the session; writing the name to its transcript",
		"session", msg.id, "error", msg.err)
	s, ok := m.claude.snapshot.Find(msg.id)
	if !ok {
		m.flashClaude("That session is no longer listed")
		return
	}
	m.nameClaudeSessionInTranscript(s, msg.name, msg.err.Error())
}

// nameClaudeSessionInTranscript renames a session by appending the record
// /rename writes to its transcript. The sheet, `claude --resume` and the
// Claude app show the name; a running session takes it when it is resumed.
// why says why a running one wasn't renamed with its own /rename.
func (m *model) nameClaudeSessionInTranscript(s claudesession.Session, name, why string) {
	if s.TranscriptPath == "" {
		m.flashClaude(s.DisplayTitle() + " has no conversation yet; rename it after its first message")
		return
	}
	if err := claudesession.SetCustomTitle(s.TranscriptPath, s.ID, name); err != nil {
		slog.Error("Could not rename Claude session", "session", s.ID, "error", err)
		m.flashClaude("Couldn't rename: " + err.Error())
		return
	}
	if name == "" {
		m.flashClaude("Name cleared; Claude's own title shows after the next refresh")
		return
	}
	m.setClaudeSessionTitle(s.ID, name)
	if s.Live && why != "" {
		m.flashClaude("Renamed to " + name + ". Its pane shows it once resumed: " + why)
		return
	}
	m.flashClaude("Renamed to " + name)
}

// setClaudeSessionTitle shows a new name for a session until the next
// refresh reads it back.
func (m *model) setClaudeSessionTitle(id, name string) {
	for _, list := range [][]claudesession.Session{m.claude.snapshot.Live, m.claude.snapshot.Past} {
		for i := range list {
			if list[i].ID == id {
				list[i].Title, list[i].Named = name, name != ""
			}
		}
	}
	m.refreshSessionsList()
}

// confirmStopClaudeSession asks before stopping a running session.
func (m *model) confirmStopClaudeSession(s claudesession.Session) {
	if s.App != nil {
		m.flashClaude(inTheClaudeApp)
		return
	}
	if !s.Live {
		m.flashClaude(s.DisplayTitle() + " has already ended")
		return
	}
	m.claude.pendingStop = s.ID
	m.notifyModel = notify.New(true,
		"Stop “"+ansi.Truncate(s.DisplayTitle(), maxModalTitleRunes, "…")+"”?",
		stopSessionText(s),
		notify.StopClaudeSessionAction)
}

// stopPendingClaudeSession stops the session the confirmation was about.
func (m *model) stopPendingClaudeSession() {
	id := m.claude.pendingStop
	m.claude.pendingStop = ""
	s, ok := m.claude.snapshot.Find(id)
	if !ok || !s.Live {
		return
	}
	title := s.DisplayTitle()
	if err := m.closeSession(s); err != nil {
		slog.Error("Could not stop the session", "session", s.ID, "error", err)
		m.flashClaude("Couldn't stop " + title + ": " + err.Error())
		return
	}
	m.endLiveClaudeSession(s)
	m.flashClaude("Stopped " + title)
}

// closeSession ends the running session s: its turn first, where its agent
// runs it outside its window, then its tmux window or WezTerm pane, else a
// background session with `claude stop` or by asking the process to exit.
func (m *model) closeSession(s claudesession.Session) error {
	pane, inPane := m.weztermPaneForSession(s)
	if err := driverFor(s).interrupt(s); err != nil {
		return fmt.Errorf("its turn didn't stop: %w", err)
	}
	var err error
	switch {
	case inPane && isTmuxPane(pane.PaneID):
		if m.isClaudeSessionVisible(s) {
			// Its window would give its place to another session's.
			if hideErr := m.hideTmuxViewer(); hideErr != nil {
				slog.Debug("Could not close the pane beside Marmota", "error", hideErr)
			}
		}
		err = tmuxCloseWindow(pane.PaneID)
	case inPane:
		cwd := m.getFocusedFilePanel().location
		if err = killWeztermPane(cwd, pane.PaneID); err == nil {
			// Drops the closed pane and shows a parked session in its place.
			m.refreshManagedWeztermState()
			// WezTerm moves the keyboard to another pane when one closes, but
			// you are still in Marmota.
			if marmotaPaneID, idErr := currentWeztermPaneID(); idErr == nil {
				if actErr := activateWeztermPane(cwd, marmotaPaneID); actErr != nil {
					slog.Debug("Could not give the keyboard back to Marmota", "error", actErr)
				}
			}
		}
	default:
		err = driverFor(s).stopWithoutPane(s)
	}
	return err
}

// stopClaudeCodeWithoutPane stops a Claude Code session no pane shows: a
// background one through `claude stop`, else its process.
func stopClaudeCodeWithoutPane(s claudesession.Session) error {
	switch {
	case s.Background:
		// `claude stop` takes the job's id, not its name.
		target := s.JobID
		if target == "" {
			target = s.ID
		}
		ctx, cancel := context.WithTimeout(context.Background(), claudeSendTextTimeout)
		defer cancel()
		_, err := claudeSessionRunner(ctx, "claude", "stop", target)
		return err
	case s.PID > 0:
		return stopProcess(s.PID)
	default:
		return errors.New("no way to reach it")
	}
}

// stopSessionText says what stopping a session does.
func stopSessionText(s claudesession.Session) string {
	return s.AgentID().Name() + " stops and its pane closes. The conversation is kept: open it again later to resume it."
}

// claudeStopGrace is how long a stopped session's process is given to exit.
// Until then a refresh that still lists it as running is not believed.
const claudeStopGrace = 30 * time.Second

type stoppedClaudeSession struct {
	pid int
	at  time.Time
}

// endLiveClaudeSession shows a session Marmota stopped as finished at
// once, instead of when a refresh no longer lists it as running.
func (m *model) endLiveClaudeSession(s claudesession.Session) {
	if m.claude.stopped == nil {
		m.claude.stopped = make(map[string]stoppedClaudeSession)
	}
	m.claude.stopped[s.ID] = stoppedClaudeSession{pid: s.PID, at: time.Now()}
	m.settleStoppedClaudeSessions(false)
	delete(m.claude.unread, s.ID)
	m.refreshSessionsList()
}

// settleStoppedClaudeSessions moves the sessions Marmota stopped from the
// running list to the finished ones, which is where the next refresh lists
// them once they have exited. With fresh set the snapshot was
// just collected, and sessions it no longer lists as running are forgotten.
func (m *model) settleStoppedClaudeSessions(fresh bool) {
	snap := &m.claude.snapshot
	running := make(map[string]bool, len(snap.Live))
	live := snap.Live[:0]
	for _, s := range snap.Live {
		stop, stopped := m.claude.stopped[s.ID]
		if !stopped || s.PID != stop.pid || time.Since(stop.at) > claudeStopGrace {
			live = append(live, s)
			continue
		}
		running[s.ID] = true
		if s.TranscriptPath == "" ||
			slices.ContainsFunc(snap.Past, func(p claudesession.Session) bool { return p.ID == s.ID }) {
			continue
		}
		s.Live, s.PID, s.TTY, s.Status = false, 0, "", claudesession.StatusEnded
		snap.Past = append([]claudesession.Session{s}, snap.Past...)
	}
	snap.Live = live
	for id := range m.claude.stopped {
		if fresh && !running[id] {
			delete(m.claude.stopped, id)
		}
	}
}

func firstKey(keys []string) string {
	for _, k := range keys {
		if k != "" {
			return k
		}
	}
	return ""
}

func sessionAgeAnchor(s claudesession.Session) time.Time {
	if !s.LastActivity.IsZero() {
		return s.LastActivity
	}
	return s.StartedAt
}

// shortAge formats the time since t as "now", "4m", "3h", "2d" or "5w".
func shortAge(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	const (
		day  = 24 * time.Hour
		week = 7 * day
	)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < day:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < week:
		return fmt.Sprintf("%dd", int(d/day))
	default:
		return fmt.Sprintf("%dw", int(d/week))
	}
}

func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
