package common

import "github.com/junjieliang672/marmota/src/pkg/agent"

// Placeholder inteface for now, might later move 'model' type to commons and have
// and add an execute(model) function to this
type ModelAction interface {
	String() string
}

type NoAction struct {
}

func (n NoAction) String() string {
	return "NoAction"
}

type ShellCommandAction struct {
	Command string
}

func (s ShellCommandAction) String() string {
	return "ShellCommandAction for command " + s.Command
}

// We could later move 'model' type to commons and have
// these actions implement an execute(model) interface
type CDCurrentPanelAction struct {
	Location string
}

func (c CDCurrentPanelAction) String() string {
	return "CDCurrentPanelAction to " + c.Location
}

type OpenPanelAction struct {
	Location string
}

func (o OpenPanelAction) String() string {
	return "OpenPanelAction at " + o.Location
}

// AgentAction opens an agent beside Marmota, skipping permissions: the
// command prompt's command for it. RemoteControl, for Claude Code, also
// passes --remote-control, so the session is reachable from the Claude app.
type AgentAction struct {
	Agent         agent.ID
	RemoteControl bool
}

func (a AgentAction) String() string {
	if a.RemoteControl {
		return "AgentAction " + string(a.Agent) + " (beside Marmota, skip-permissions, remote-control)"
	}
	return "AgentAction " + string(a.Agent) + " (beside Marmota, skip-permissions)"
}
