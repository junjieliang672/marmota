package prompt

import (
	"strings"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/agent"
)

// These could as well be property of prompt Model vs being global consts
// But its fine
const (
	promptHeadlineText = "Marmota Prompt"

	// Agent mode only starts agent sessions, one command an agent (package
	// agent: its first word, "claude").
	// RemoteControlArg is the `claude rc` sub-argument, which an agent
	// whose sessions start with Remote Control takes (agent.Info's
	// RemoteControl).
	RemoteControlArg = "rc"

	// We could later make this configurable. But, not needed now.
	agentPromptChar = ">"
	shellPromptChar = ":"

	successMessagePrefix = "Success"
	failureMessagePrefix = "Error"

	shellModeString = "(Shell Mode)"
	agentModeString = "(Agent Mode)"

	// Error message string
	tokenizationError = "Failed during tokenization"

	// Timeout for command executed for shell substitution
	shellSubTimeout        = 1000 * time.Millisecond
	shellSubTimeoutInTests = 100 * time.Millisecond

	defaultTestCwd = "/"

	PromptMinWidth  = 10
	PromptMinHeight = 3

	defaultTestWidth     = 100
	defaultTestMaxHeight = 100

	// UI dimension constants for prompt modal
	// promptInputPadding is total padding for prompt input fields
	promptInputPadding = 6 // 2 + 1 + 2 + 1 (borders and spacing)
)

func modeString(shellMode bool) string {
	if shellMode {
		return shellModeString
	}
	return agentModeString
}

func shellPrompt(shellMode bool) string {
	if shellMode {
		return shellPromptChar
	}
	return agentPromptChar
}

func defaultCommandSlice() []promptCommand {
	var out []promptCommand
	for _, id := range agent.IDs() {
		c := promptCommand{command: id.Command(), usage: id.Command(),
			description: "Open " + id.Name() + " beside Marmota, skipping permissions"}
		if flag := agent.Get(id).RemoteControl; flag != "" {
			word := id.Command()
			pad := strings.Repeat(" ", len(" rc"))
			c.description += "\n  " + word + ":" + pad + " one session in the current directory\n" +
				"  " + word + " rc: the same, with Remote Control (" + flag + ")"
		}
		out = append(out, c)
	}
	return out
}
