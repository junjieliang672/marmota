package common

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/junjieliang672/marmota/src/pkg/agent"
)

// AgentColor is the color of the program a session runs in: Claude Code's
// orange, Codex's blue.
func AgentColor(id agent.ID) lipgloss.Color {
	return lipgloss.Color(agent.Get(id).Color)
}

// AgentTag names the program a session runs in, in its color on bg: cc for
// Claude Code, co for Codex.
func AgentTag(id agent.ID, bg lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().Foreground(AgentColor(id)).Background(bg).Bold(true).Render(string(id.Or()))
}

// RemoteControlMark marks a session you can follow and answer from the Claude
// or ChatGPT app (Remote Control), on bg: a phone, or rc without a Nerd Font.
func RemoteControlMark(bg lipgloss.TerminalColor) string {
	mark := "rc"
	if Config.Nerdfont {
		mark = "\U000F011C" // nf-md-cellphone
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(Theme.Correct)).Background(bg).Render(mark)
}

// HostMark says where a session runs, on bg: a line-art monitor for this
// computer, a line-art cloud for another, whose name is in the session's
// own until it is renamed. Each icon is followed by a space, so WezTerm
// draws it two cells wide. Without a Nerd Font only another computer is
// marked, "@".
func HostMark(host string, bg lipgloss.TerminalColor) string {
	style := lipgloss.NewStyle().Background(bg)
	if !Config.Nerdfont {
		if host == "" {
			return ""
		}
		return style.Foreground(lipgloss.Color(Theme.Hint)).Render("@")
	}
	if host == "" {
		return style.Foreground(lipgloss.Color(Theme.FooterBorder)).Render("\U000F0379") // nf-md-monitor
	}
	return style.Foreground(lipgloss.Color(Theme.Hint)).Render("\U000F0163") // nf-md-cloud_outline
}
