package prompt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/internal/common"
	"github.com/junjieliang672/marmota/src/pkg/agent"
)

func TestGetPromptAction_Claude_NoArgs(t *testing.T) {
	action, err := getPromptAction(false, "claude", defaultTestCwd)

	require.NoError(t, err)
	assert.Equal(t, common.AgentAction{Agent: agent.Claude}, action)
}

func TestGetPromptAction_Claude_RejectsArguments(t *testing.T) {
	tests := []string{
		"claude -h",
		"claude -v",
		"claude foo",
		"claude 2",
		"claude 3",
		"claude 2 extra",
		"claude rc extra",
		"claude RC",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			action, err := getPromptAction(false, input, defaultTestCwd)

			var cmdErr invalidCmdError
			require.ErrorAs(t, err, &cmdErr)
			assert.Contains(t, cmdErr.uiMessage(), "accepts only 'rc'")
			assert.Equal(t, common.NoAction{}, action)
		})
	}
}

func TestGetPromptAction_Claude_RemoteControl(t *testing.T) {
	action, err := getPromptAction(false, "claude rc", defaultTestCwd)

	require.NoError(t, err)
	assert.Equal(t, common.AgentAction{Agent: agent.Claude, RemoteControl: true}, action)
}

func TestAgentAction_String(t *testing.T) {
	a := common.AgentAction{Agent: agent.Claude}

	assert.Equal(t, "AgentAction cc (beside Marmota, skip-permissions)", a.String())
	assert.Equal(t, "AgentAction cc (beside Marmota, skip-permissions, remote-control)",
		common.AgentAction{Agent: agent.Claude, RemoteControl: true}.String())
}

func TestAgentAction_ImplementsModelAction(t *testing.T) {
	var _ common.ModelAction = common.AgentAction{}
}

func TestDefaultCommandSlice_ClaudeEntry(t *testing.T) {
	cmds := defaultCommandSlice()

	var claudeCmd *promptCommand
	for i := range cmds {
		if cmds[i].command == "claude" {
			claudeCmd = &cmds[i]
			break
		}
	}

	require.NotNil(t, claudeCmd)
	assert.Equal(t, "claude", claudeCmd.usage)
	assert.Contains(t, claudeCmd.description, "skipping permissions")
	assert.Contains(t, claudeCmd.description, "claude:")
	assert.Contains(t, claudeCmd.description, "claude rc:")
	assert.Contains(t, claudeCmd.description, "--remote-control")
	assert.NotContains(t, claudeCmd.description, "claude 2:")
	assert.NotContains(t, claudeCmd.description, "claude 3:")
	assert.NotContains(t, claudeCmd.usage, "[2|3]")
}

// agy opens Antigravity, and agy rc one with Remote Control, as for Claude
// Code; Codex, whose server has Remote Control or not, takes no rc. The help
// names agy first.
func TestAgyOpensAntigravity(t *testing.T) {
	defer agent.UseOrder(agent.Antigravity, agent.Codex, agent.Claude)()
	action, err := getPromptAction(false, "agy", defaultTestCwd)
	require.NoError(t, err)
	assert.Equal(t, common.AgentAction{Agent: agent.Antigravity}, action)
	action, err = getPromptAction(false, "agy rc", defaultTestCwd)
	require.NoError(t, err)
	assert.Equal(t, common.AgentAction{Agent: agent.Antigravity, RemoteControl: true}, action)

	_, err = getPromptAction(false, "agy now", defaultTestCwd)
	var cmdErr invalidCmdError
	require.ErrorAs(t, err, &cmdErr)
	assert.Equal(t, "agy command accepts only 'rc'; usage: agy [rc]", cmdErr.uiMessage())
	_, err = getPromptAction(false, "codex rc", defaultTestCwd)
	require.ErrorAs(t, err, &cmdErr)
	assert.Equal(t, "codex command accepts no arguments; usage: codex", cmdErr.uiMessage())

	_, err = getPromptAction(false, "gem", defaultTestCwd)
	require.ErrorAs(t, err, &cmdErr)
	assert.Equal(t, "Invalid Marmota command : gem (use agy, codex, claude)", cmdErr.uiMessage())

	cmds := defaultCommandSlice()
	require.NotEmpty(t, cmds)
	assert.Equal(t, "agy", cmds[0].command)
	assert.Contains(t, cmds[0].description, "Open Antigravity beside Marmota, skipping permissions")
	assert.Contains(t, cmds[0].description, "agy rc: the same, with Remote Control (--remote-control)")
	assert.NotContains(t, cmds[1].description, "rc:", "Codex has no rc")
}

func TestGetPromptAction_Claude_ShellModePassthrough(t *testing.T) {
	action, err := getPromptAction(true, "claude 2", defaultTestCwd)

	require.NoError(t, err)
	assert.Equal(t, common.ShellCommandAction{Command: "claude 2"}, action)
}
