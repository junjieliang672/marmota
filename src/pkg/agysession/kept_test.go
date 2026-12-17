package agysession

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// A transcript is read again only once it changed: Marmota lists sessions
// every few seconds.
func TestATranscriptIsReadAgainOnlyOnceItChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(transcript), 0o600))
	reads := func() int {
		kept.mu.Lock()
		defer kept.mu.Unlock()
		return kept.readsCalled
	}
	before := reads()
	first, err := ReadKept(path)
	require.NoError(t, err)
	again, err := ReadKept(path)
	require.NoError(t, err)
	assert.Equal(t, first, again)
	assert.Equal(t, before+1, reads(), "read once")

	more := transcript + `{"type":"USER_INPUT","created_at":"2026-12-16T19:06:00Z","content":"<USER_REQUEST>\nand b.txt?\n</USER_REQUEST>"}` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(more), 0o600))
	later, err := ReadKept(path)
	require.NoError(t, err)
	assert.Equal(t, "and b.txt?", later.LastPrompt)
	assert.Equal(t, before+2, reads())
}

// agy's list of conversations is asked again only once its file, or what
// agy writes beside it before the file takes it in, changed; or once a
// rename says so.
func TestAgysConversationsAreAskedAgainOnlyOnceTheirFileChanged(t *testing.T) {
	home := t.TempDir()
	db := filepath.Join(home, "conversation_summaries.db")
	require.NoError(t, os.WriteFile(db, []byte("db"), 0o600))
	asked := 0
	was := Conversations
	t.Cleanup(func() { Conversations = was; ForgetConversations() })
	Conversations = func(context.Context, string, int) ([]claudesession.Session, error) {
		asked++
		return []claudesession.Session{{ID: "c1", Title: "first"}, {ID: "c2"}}, nil
	}
	ctx := context.Background()
	got, err := ConversationsKept(ctx, home, 40)
	require.NoError(t, err)
	got[0].Title = "changed by its caller"
	got, err = ConversationsKept(ctx, home, 40)
	require.NoError(t, err)
	assert.Equal(t, 1, asked)
	assert.Equal(t, "first", got[0].Title, "what a caller does to the list isn't kept")

	later := time.Now().Add(time.Second)
	require.NoError(t, os.WriteFile(db+"-wal", []byte("wal"), 0o600))
	require.NoError(t, os.Chtimes(db+"-wal", later, later))
	_, err = ConversationsKept(ctx, home, 40)
	require.NoError(t, err)
	assert.Equal(t, 2, asked, "agy wrote beside its file")

	ForgetConversations()
	_, err = ConversationsKept(ctx, home, 40)
	require.NoError(t, err)
	assert.Equal(t, 3, asked)
}

// Marmota says where a session it starts again works, before agy does.
func TestAMovedSessionsStateSaysItsNewFolder(t *testing.T) {
	dir := t.TempDir()
	state := `{"conversation_id":"c1","cwd":"/w/a","agent_state":"idle"}`
	require.NoError(t, Record(dir, "%7", strings.NewReader(state)))
	require.NoError(t, Moved(dir, "%7", "/w/b"))
	st := States(dir)["%7"]
	assert.Equal(t, "/w/b", st.Cwd)
	assert.Equal(t, "c1", st.ConversationID)
	assert.Error(t, Moved(dir, "%8", "/w/b"), "a pane agy never said anything of")
}
