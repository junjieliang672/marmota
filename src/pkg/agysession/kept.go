package agysession

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// Marmota lists agy's sessions every few seconds: what it read last of a
// transcript, and of agy's list of conversations, is kept until the file
// changes.

// fileMark is what says a file changed: its size and its time.
type fileMark struct {
	size     int64
	modified time.Time
}

// markOf is path's mark, and false when there is no such file.
func markOf(path string) (fileMark, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return fileMark{}, false
	}
	return fileMark{size: info.Size(), modified: info.ModTime()}, true
}

//nolint:gochecknoglobals // what was read, kept between listings
var kept = struct {
	mu          sync.Mutex
	summaries   map[string]keptSummary
	lists       map[listKey]keptList
	readsCalled int // transcripts read whole, for tests
}{summaries: map[string]keptSummary{}, lists: map[listKey]keptList{}}

type keptSummary struct {
	mark    fileMark
	summary Summary
}

// listKey is a reading of agy's conversations: its folder and how many.
type listKey struct {
	home  string
	limit int
}

type keptList struct {
	db, wal  fileMark
	sessions []claudesession.Session
}

// ReadKept is Read, read again only once the transcript changed. What it
// returns is shared with later calls: a caller doesn't change it.
func ReadKept(path string) (Summary, error) {
	mark, ok := markOf(path)
	if !ok {
		return Read(path)
	}
	kept.mu.Lock()
	k, found := kept.summaries[path]
	kept.mu.Unlock()
	if found && k.mark == mark {
		return k.summary, nil
	}
	summary, err := Read(path)
	if err != nil {
		return summary, err
	}
	kept.mu.Lock()
	kept.summaries[path] = keptSummary{mark: mark, summary: summary}
	kept.readsCalled++
	kept.mu.Unlock()
	return summary, nil
}

// ConversationsKept is Conversations, asked again only once agy's file of
// them, conversation_summaries.db, or what it writes beside it before the
// file takes it in (its -wal), changed: asking starts sqlite3.
func ConversationsKept(ctx context.Context, home string, limit int) ([]claudesession.Session, error) {
	path := filepath.Join(home, "conversation_summaries.db")
	db, ok := markOf(path)
	if !ok {
		return Conversations(ctx, home, limit)
	}
	wal, _ := markOf(path + "-wal")
	key := listKey{home: home, limit: limit}
	kept.mu.Lock()
	k, found := kept.lists[key]
	kept.mu.Unlock()
	if found && k.db == db && k.wal == wal {
		return slices.Clone(k.sessions), nil
	}
	sessions, err := Conversations(ctx, home, limit)
	if err != nil {
		return nil, err
	}
	kept.mu.Lock()
	kept.lists[key] = keptList{db: db, wal: wal, sessions: slices.Clone(sessions)}
	kept.mu.Unlock()
	return sessions, nil
}

// ForgetConversations has the next ConversationsKept ask agy again, as
// after a rename: agy may write its file within the second, which the
// file's time doesn't tell.
func ForgetConversations() {
	kept.mu.Lock()
	kept.lists = map[listKey]keptList{}
	kept.mu.Unlock()
}
