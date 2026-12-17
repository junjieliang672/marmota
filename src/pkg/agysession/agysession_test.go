package agysession

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// A transcript as agy 1.5.31 wrote one (2026-12-16): a turn that wrote a
// file and read another, then one that edited the first.
const transcript = `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-16T19:04:43Z","content":"<USER_REQUEST>\nCreate b.txt, then tell me what a.txt says.\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nThe current local time is: 2026-12-16T11:04:43-08:00.\n</ADDITIONAL_METADATA>"}
{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-16T19:04:44Z","model":"gemini-4-neon-high","tool_calls":[{"name":"write_file","args":{"Content":"\"made\\n\"","Overwrite":"true","Path":"\"/w/b.txt\""}},{"name":"read_file","args":{"Path":"\"/w/a.txt\""}}]}
{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-16T19:04:45Z","content":"Created file."}
{"step_index":3,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-16T19:04:46Z","content":"Created b.txt, and a.txt says hello."}
{"step_index":4,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-16T19:05:00Z","content":"<USER_REQUEST>\nIn a.txt replace hello with goodbye.\n</USER_REQUEST>"}
{"step_index":5,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-16T19:05:02Z","tool_calls":[{"name":"edit_file","args":{"Path":"\"/w/a.txt\"","Target":"\"hello\"","Replacement":"\"goodbye\""}}]}
{"step_index":6,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-16T19:05:04Z","content":"done"}
`

func TestATranscriptIsReadAsTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(transcript), 0o600))
	s, err := Read(path)
	require.NoError(t, err)
	require.Len(t, s.Turns, 2)
	first := s.Turns[0]
	assert.Equal(t, "Create b.txt, then tell me what a.txt says.", first.Prompt, "what was asked, without agy's own")
	assert.Equal(t, "Created b.txt, and a.txt says hello.", first.Reply)
	assert.Equal(t, []string{"write_file b.txt", "read_file a.txt"}, first.Tools)
	assert.Equal(t, "2026-12-16T19:04:46Z", first.RepliedAt.UTC().Format("2006-01-02T15:04:05Z"))
	assert.Equal(t, "In a.txt replace hello with goodbye.", s.LastPrompt)

	assert.Equal(t, []string{"/w/b.txt", "/w/a.txt"}, s.EditedFiles, "read_file changes nothing")
	assert.Equal(t, []string{"+made"}, s.Changes["/w/b.txt"][0].Lines)
	assert.Equal(t, []string{"-hello", "+goodbye"}, s.Changes["/w/a.txt"][0].Lines)

	turns, err := Conversation(path, 1)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	assert.Equal(t, "done", turns[0].Reply)
}

// agy writes whole seconds: a reply written in the second it was asked in
// came after the question all the same, which is how a turn is seen to end.
func TestAReplyInTheSecondItWasAskedInComesAfterTheQuestion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	same := `{"type":"USER_INPUT","created_at":"2026-12-16T09:16:13Z","content":"<USER_REQUEST>\nhi\n</USER_REQUEST>"}
{"type":"PLANNER_RESPONSE","created_at":"2026-12-16T09:16:13Z","content":"Hi!"}
`
	require.NoError(t, os.WriteFile(path, []byte(same), 0o600))
	turns, err := Conversation(path, 0)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	assert.True(t, turns[0].RepliedAt.After(turns[0].At))
}

func TestAStateIsKeptByItsPane(t *testing.T) {
	dir := t.TempDir()
	state := `{"cwd":"/w","conversation_id":"c5d9","agent_state":"working",` +
		`"model":{"id":"Gemini 4 Neon (High)","effort":"high"},"product":"antigravity"}`
	require.NoError(t, Record(dir, "%12", strings.NewReader(state)))
	got := States(dir)["%12"]
	assert.Equal(t, "c5d9", got.ConversationID)
	assert.Equal(t, claudesession.StatusWorking, got.Status())
	model, effort := got.ModelAndEffort()
	assert.Equal(t, [2]string{"Gemini 4 Neon (High)", "high"}, [2]string{model, effort})

	require.NoError(t, Record(dir, "%12", strings.NewReader(`{"conversation_id":"c5d9","agent_state":"idle"}`)))
	assert.Equal(t, claudesession.StatusIdle, States(dir)["%12"].Status(), "the last one counts")
	assert.Equal(t, claudesession.StatusWaiting, State{AgentState: "working", ToolConfirmationPending: true}.Status())

	Forget(dir, "%12")
	assert.Empty(t, States(dir))
}

func TestTheConversationsAgyKeepsAreSessions(t *testing.T) {
	rows := `[{"conversation_id":"c5d9","title":"Create File","workspace_uris":"[\"file:///w/my%20repo\"]",` +
		`"last_modified_time":"2026-12-16 19:04:50.490356+00:00"}]`
	got, err := parseConversations("/h", []byte(rows))
	require.NoError(t, err)
	require.Len(t, got, 1)
	s := got[0]
	assert.Equal(t, agent.Antigravity, s.Agent)
	assert.Equal(t, "Create File", s.Title)
	assert.Equal(t, "/w/my repo", s.Cwd)
	assert.Equal(t, claudesession.StatusEnded, s.Status)
	assert.Equal(t, "/h/brain/c5d9/.system_generated/logs/transcript.jsonl", s.TranscriptPath)
	assert.Equal(t, 2026, s.LastActivity.Year())

	none, err := parseConversations("/h", []byte("\n"))
	require.NoError(t, err)
	assert.Empty(t, none, "sqlite3 writes nothing for no rows")
}

// agy keeps conversation_summaries.db in WAL mode and has it open only while
// it writes: a read-only sqlite3 couldn't open it the rest of the time, so
// running sessions lost the titles agy gives them, a rename's included.
func TestTitlesAreReadWhetherOrNotAgyHasTheFileOpen(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3")
	}
	home := filepath.Join(t.TempDir(), "agy home") // a space, as in a URI
	require.NoError(t, os.MkdirAll(home, 0o700))
	db := filepath.Join(home, "conversation_summaries.db")
	sql := func(statements string) {
		t.Helper()
		out, err := exec.Command("sqlite3", db, statements).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	sql("pragma journal_mode=wal; create table conversation_summaries (conversation_id text primary key, " +
		"title text not null default '', workspace_uris text not null, last_modified_time datetime not null, " +
		"app_data_dir text not null default ''); insert into conversation_summaries values " +
		"('c1', 'Clone The Repo', '[\"file:///w\"]', '2026-12-16 19:04:50+00:00', 'antigravity-cli'), " +
		"('ide', 'The IDE''s', '[]', '2026-12-16 19:05:00+00:00', 'antigravity')")
	// Closed, the WAL went into the file, and agy's SQLite takes the -wal
	// and -shm files away; the Mac's sqlite3 leaves them, empty.
	asAgyLeavesIt := func() {
		t.Helper()
		info, err := os.Stat(db + "-wal")
		require.NoError(t, err)
		require.Zero(t, info.Size())
		require.NoError(t, os.Remove(db+"-wal"))
		require.NoError(t, os.Remove(db+"-shm"))
	}
	asAgyLeavesIt()
	titles := func() []string {
		t.Helper()
		got, err := Conversations(context.Background(), home, 10)
		require.NoError(t, err)
		var out []string
		for _, s := range got {
			out = append(out, s.ID+" "+s.Title)
		}
		return out
	}
	assert.Equal(t, []string{"c1 Clone The Repo"}, titles(), "nothing has the file open")
	_, err := os.Stat(db + "-shm")
	assert.True(t, os.IsNotExist(err), "nothing written beside agy's file")

	// agy renames it and still has the file open: the name is in the WAL.
	holder := exec.Command("sqlite3", db)
	in, err := holder.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, holder.Start())
	t.Cleanup(func() { _ = in.Close(); _ = holder.Wait() })
	_, err = io.WriteString(in, "pragma wal_autocheckpoint=0; update conversation_summaries set title = 'report' "+
		"where conversation_id = 'c1'; select 1;\n")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		info, err := os.Stat(db + "-wal")
		return err == nil && info.Size() > 0
	}, 5*time.Second, 20*time.Millisecond)
	assert.Equal(t, []string{"c1 report"}, titles(), "agy has it open, the rename in the WAL")
	_, err = os.Stat(db + "-shm")
	require.NoError(t, err)

	require.NoError(t, in.Close())
	require.NoError(t, holder.Wait())
	asAgyLeavesIt()
	assert.Equal(t, []string{"c1 report"}, titles(), "closed again")
}

// agy says a session's model by its name, and --model takes its id.
func TestAModelIsGivenToAgyByItsID(t *testing.T) {
	models := "gemini-4-neon-high\tGemini 4 Neon (High)\ngemini-4-carbon-medium\tGemini 4 Carbon (Medium)\n"
	assert.Equal(t, "gemini-4-carbon-medium", ModelID(models, "Gemini 4 Carbon (Medium)"))
	assert.Equal(t, "gemini-4-neon-high", ModelID(models, "gemini-4-neon-high"), "an id is itself")
	assert.Empty(t, ModelID(models, "Gemini 9 Unknown (Max)"), "one agy didn't list")
	assert.Empty(t, ModelID(models, ""))
	assert.Empty(t, ModelID("", "Gemini 4 Neon (High)"))
}

func TestStartArgsSkipPermissionsAndKeepTheState(t *testing.T) {
	args := StartArgs("'/bin/y' agy-state --dir '/s'")
	assert.Equal(t, "--dangerously-skip-permissions", args[0])
	assert.Equal(t, "--settings", args[1])
	assert.JSONEq(t, `{"title":{"type":"command","command":"'/bin/y' agy-state --dir '/s'"}}`, args[2])
	assert.Equal(t, []string{"--model", "m", "--effort", "low"}, ChoiceArgs("m", "low"))
	assert.Empty(t, ChoiceArgs("", ""))
	printed := "Fetching available models...\n" +
		"gemini-4-neon-high\tGemini 4 Neon (High)\n" +
		"claude-opus-5-5-low\tClaude Opus 5.5 (Low)\n"
	assert.Equal(t, []string{"gemini-4-neon-high", "claude-opus-5-5-low"}, ParseModels(printed))
}
