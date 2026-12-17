// Package agent names the coding agents Marmota runs sessions of, such as
// Claude Code and Codex, and holds what is looked up about each: its name,
// the words that pick it, its color. What a session of one does differently,
// how it starts, lists, reads and is written to, is the agent's driver in
// package internal (agents.go).
//
// An agent more is one Info more in registry, and a driver for it.
package agent

import (
	"fmt"
	"slices"
	"strings"
)

// ID names an agent: what `y session --agent` takes and `y session list`
// says, the tag of its rows in the Sessions box, and, with a dash after it,
// the start of the name of a tmux window that holds one of its sessions:
// "cc-<session id>".
type ID string

const (
	// Claude is Claude Code.
	Claude ID = "cc"
	// Codex is OpenAI's Codex CLI.
	Codex ID = "co"
	// Antigravity is Google's Antigravity CLI, agy.
	Antigravity ID = "ag"
)

// Info is what is looked up about an agent.
type Info struct {
	ID ID
	// Name is how Marmota names it: "Claude Code".
	Name string
	// Words are the words that pick it: as the command prompt's command
	// that opens it (the first one), and as `y session --agent`, beside
	// its ID.
	Words []string
	// Color is its color, as a hex code: its tag's, and its name's in the
	// go to list.
	Color string
	// RowColor is the same color as one of the 256 a terminal has by
	// number, as the escape code that sets it, for the rows of a picker in
	// a terminal that draws no others (micro's).
	RowColor string
	// Mark is drawn before its name in a picker's rows: "✳ Claude Code".
	Mark string
	// Notes is the file it reads a project's notes from: "CLAUDE.md".
	Notes string
	// RemoteControl is the flag that starts a session of it with Remote
	// Control, to follow and answer from a phone or the web: what the
	// command prompt's `<command> rc` adds. "" for an agent whose sessions
	// can't be given it as they start (Codex: its server has it or not).
	RemoteControl string
}

// registry is every agent, in the order the Ask box's tab goes through
// them; the first is the one a new session starts in.
//
//nolint:gochecknoglobals // the list of agents
var registry = []Info{
	{
		ID: Antigravity, Name: "Antigravity", Words: []string{"agy", "antigravity"},
		Color: "#c099ff", RowColor: "\x1b[38;5;141m", Mark: "✦", Notes: "GEMINI.md",
		RemoteControl: "--remote-control",
	},
	{
		ID: Codex, Name: "Codex", Words: []string{"codex"},
		Color: "#7aa2f7", RowColor: "\x1b[38;5;44m", Mark: "◆", Notes: "AGENTS.md",
	},
	{
		ID: Claude, Name: "Claude Code", Words: []string{"claude", "claude-code"},
		Color: "#f0a07a", RowColor: "\x1b[38;5;209m", Mark: "✳", Notes: "CLAUDE.md",
		RemoteControl: "--remote-control",
	},
}

// UseOrder puts the agents in another order, for tests written for that
// one; it returns what puts the order back.
func UseOrder(ids ...ID) func() {
	was := registry
	var order []Info
	for _, id := range ids {
		for _, a := range known {
			if a.ID == id {
				order = append(order, a)
			}
		}
	}
	registry = order
	return func() { registry = was }
}

// known is every agent there is, whatever order UseOrder put them in.
//
//nolint:gochecknoglobals // the list of agents
var known = append([]Info(nil), registry...)

// All is every agent, in the Ask box's order.
func All() []Info {
	return append([]Info(nil), registry...)
}

// IDs is every agent's ID, in the Ask box's order.
func IDs() []ID {
	out := make([]ID, len(registry))
	for i, a := range registry {
		out[i] = a.ID
	}
	return out
}

// First is the agent a new session starts in.
func First() ID {
	return registry[0].ID
}

// Get is what is known of id; Claude Code's for "", a session's agent when
// none was set.
func Get(id ID) Info {
	id = id.Or()
	for _, a := range registry {
		if a.ID == id {
			return a
		}
	}
	return Info{ID: id, Name: string(id), Mark: "·"}
}

// Or is id, or Claude Code for "", which a session holds when its agent was
// never set.
func (id ID) Or() ID {
	if id == "" {
		return Claude
	}
	return id
}

// Is reports whether id names other, "" counting as Claude Code.
func (id ID) Is(other ID) bool {
	return id.Or() == other.Or()
}

// Name is how Marmota names the agent: "Claude Code".
func (id ID) Name() string {
	return Get(id).Name
}

// Prefix starts the name of a tmux window that holds a session of the
// agent: "cc-".
func (id ID) Prefix() string {
	return string(id.Or()) + "-"
}

// Window is the name of the tmux window that holds the agent's session id.
func (id ID) Window(sessionID string) string {
	return id.Prefix() + sessionID
}

// OfWindow returns the agent and the session a window's name holds, and
// false for a window that holds none, such as the first one, or one whose
// session isn't known yet ("new-…").
func OfWindow(name string) (ID, string, bool) {
	for _, a := range registry {
		if rest, found := strings.CutPrefix(name, a.ID.Prefix()); found && rest != "" {
			return a.ID, rest, true
		}
	}
	return "", "", false
}

// Parse is the agent a word names: its ID or one of its Words, any case;
// "" is Claude Code, as `y session start` without --agent has always been.
func Parse(word string) (ID, error) {
	word = strings.ToLower(strings.TrimSpace(word))
	if word == "" {
		return Claude, nil
	}
	for _, a := range registry {
		if word == string(a.ID) || slices.Contains(a.Words, word) {
			return a.ID, nil
		}
	}
	names := make([]string, len(registry))
	for i, a := range registry {
		names[i] = fmt.Sprintf("%s (%s)", a.ID, a.Name)
	}
	return "", fmt.Errorf("an agent is %s, not %q", strings.Join(names, ", "), word)
}

// ByCommand is the agent the command prompt's word opens: the first of its
// Words, "claude" for Claude Code.
func ByCommand(word string) (ID, bool) {
	for _, a := range registry {
		if len(a.Words) > 0 && a.Words[0] == word {
			return a.ID, true
		}
	}
	return "", false
}

// Command is the command prompt's word that opens the agent: "claude".
func (id ID) Command() string {
	if w := Get(id).Words; len(w) > 0 {
		return w[0]
	}
	return string(id)
}

// Next is the agent after id in the Ask box's order, round at the end.
func (id ID) Next() ID {
	for i, a := range registry {
		if a.ID == id.Or() {
			return registry[(i+1)%len(registry)].ID
		}
	}
	return First()
}
