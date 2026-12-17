package prompt

import (
	"fmt"
	"strings"

	"github.com/junjieliang672/marmota/src/internal/common"
	"github.com/junjieliang672/marmota/src/pkg/agent"
)

func getPromptAction(shellMode bool, value string, cwdLocation string) (common.ModelAction, error) {
	noAction := common.NoAction{}
	if value == "" {
		return noAction, nil
	}
	if shellMode {
		return common.ShellCommandAction{
			Command: value,
		}, nil
	}

	promptArgs, err := tokenizePromptCommand(value, cwdLocation)
	if err != nil {
		return noAction, invalidCmdError{
			uiMsg:        tokenizationError + " : " + err.Error(),
			wrappedError: fmt.Errorf("error during tokenization : %w", err),
		}
	}

	id, ok := agent.ByCommand(promptArgs[0])
	if !ok {
		return noAction, invalidCmdError{
			uiMsg: "Invalid Marmota command : " + promptArgs[0] + " (use " + agentCommands() + ")",
		}
	}
	remoteControl := agent.Get(id).RemoteControl != ""
	switch {
	case len(promptArgs) == 1:
		return common.AgentAction{Agent: id}, nil
	case len(promptArgs) == 2 && promptArgs[1] == RemoteControlArg && remoteControl:
		return common.AgentAction{Agent: id, RemoteControl: true}, nil
	case remoteControl:
		return noAction, invalidCmdError{
			uiMsg: id.Command() + " command accepts only 'rc'; usage: " + id.Command() + " [rc]",
		}
	default:
		return noAction, invalidCmdError{
			uiMsg: id.Command() + " command accepts no arguments; usage: " + id.Command(),
		}
	}
}

// agentCommands are the commands that open an agent: "claude, codex".
func agentCommands() string {
	words := make([]string, 0, len(agent.IDs()))
	for _, id := range agent.IDs() {
		words = append(words, id.Command())
	}
	return strings.Join(words, ", ")
}

// Only allocates memory proportional to first token's size
// Only works for space right now. Does not splits command based on
// \n or \t , etc
func getFirstToken(command string) string {
	command = strings.TrimSpace(command)
	spaceIndex := strings.IndexByte(command, ' ')
	if spaceIndex == -1 {
		return command
	}
	return command[:spaceIndex]
}
