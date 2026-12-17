package internal

import (
	"log/slog"

	"github.com/charmbracelet/x/ansi"

	"github.com/junjieliang672/marmota/src/internal/ui/notify"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// Restarting a session (R in the Sessions box, and on a session in the go to
// list): it exits, and is resumed as it ran, its conversation, permission
// mode, model, effort, name and Remote Control (each driver's
// movedCommand), in a new window shown beside Marmota with the keyboard in
// it, as enter shows a session. It then takes up what changed since it
// started: its agent's settings, the status line, a newer version of the
// agent.

// restartSession restarts s, after asking when that loses something.
func (m *model) restartSession(s claudesession.Session) {
	if why := restartRefusal(s); why != "" {
		m.flashClaude(why)
		return
	}
	if lost := m.restartLoses(s); lost != "" {
		m.claude.pendingRestart = s.ID
		m.notifyModel = notify.New(true,
			"Restart “"+ansi.Truncate(s.DisplayTitle(), maxModalTitleRunes, "…")+"”?",
			lost+" "+s.AgentID().Name()+" exits and resumes the conversation in a new window beside Marmota.",
			notify.RestartSessionAction)
		return
	}
	m.restartSessionNow(s)
}

// restartPendingSession restarts the session the confirmation was about.
func (m *model) restartPendingSession() {
	id := m.claude.pendingRestart
	m.claude.pendingRestart = ""
	s, ok := m.claude.snapshot.Find(id)
	if !ok || !s.Live {
		m.flashClaude("That session is no longer running")
		return
	}
	m.restartSessionNow(s)
}

// restartRefusal says why s can't be restarted from here, "" when it can.
func restartRefusal(s claudesession.Session) string {
	title := s.DisplayTitle()
	switch {
	case s.App != nil:
		return inTheClaudeApp
	case s.Host != "":
		return title + " runs on " + s.Host + ": restart it there"
	case !s.Live:
		return title + " has ended: enter resumes it"
	case s.Starting:
		return title + " has no conversation to resume yet: send it its first message"
	}
	return ""
}

// restartLoses says what restarting s now would lose, "" when nothing: the
// reply it is writing, the question it asks you, what its prompt holds.
func (m *model) restartLoses(s claudesession.Session) string {
	switch s.Status {
	case claudesession.StatusWorking:
		return "It is replying, and the reply stops where it is."
	case claudesession.StatusWaiting:
		return "It asks you something, and the question goes unanswered."
	case claudesession.StatusIdle, claudesession.StatusEnded, claudesession.StatusUnknown:
	}
	if pane, ok := m.weztermPaneForSession(s); ok && !driverFor(s).promptEmpty(pane.PaneID) {
		return "What its prompt holds is lost."
	}
	return ""
}

// restartSessionNow closes s and resumes it beside Marmota.
func (m *model) restartSessionNow(s claudesession.Session) {
	title := s.DisplayTitle()
	command := driverFor(s).movedCommand(s)
	if err := m.closeSession(s); err != nil {
		slog.Error("Could not end the session to restart it", "session", s.ID, "error", err)
		m.flashClaude("Couldn't restart " + title + ": " + err.Error())
		return
	}
	message, err := m.launchVisibleAgent(m.claudeSessionDir(s), command, s.AgentID(), "Restarted "+title, true, s.ID)
	if err != nil {
		slog.Error("Could not resume the session it restarts", "session", s.ID, "error", err)
		m.flashClaude("Couldn't start " + title + " again: " + err.Error() + "; resume it from the go to list")
		return
	}
	driverFor(s).attachPane(m, s.ID, m.lastLaunchedPaneID())
	m.markClaudeSessionSeen(s)
	m.flashClaude(message)
}
