package agysession

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/agent"
	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// Conversations are what agy keeps of its sessions, newest first, limit of
// them: their title, folder and when they last changed, read from its
// conversation_summaries.db with the system's sqlite3, which macOS has.
// Those of agy's own app (the IDE) share the file and are left out.
//
// Test seam.
//
//nolint:gochecknoglobals // test seam
var Conversations = func(ctx context.Context, home string, limit int) ([]claudesession.Session, error) {
	query := "select conversation_id, title, workspace_uris, last_modified_time from conversation_summaries " +
		"where app_data_dir = 'antigravity-cli' order by last_modified_time desc limit " + strconv.Itoa(max(1, limit))
	out, err := readDB(ctx, filepath.Join(home, "conversation_summaries.db"), query)
	if err != nil {
		return nil, err
	}
	return parseConversations(home, out)
}

// Title is the title agy keeps for conversation id, read as Conversations
// reads them: what a rename is waited on for.
//
//nolint:gochecknoglobals // test seam
var Title = func(ctx context.Context, home, id string) (string, error) {
	if id == "" || strings.Trim(id, "0123456789abcdefABCDEF-") != "" {
		return "", fmt.Errorf("%q is no conversation of agy's", id)
	}
	query := "select title from conversation_summaries where conversation_id = '" + id + "'"
	out, err := readDB(ctx, filepath.Join(home, "conversation_summaries.db"), query) // id checked
	if err != nil {
		return "", err
	}
	var rows []row
	if strings.TrimSpace(string(out)) == "" || json.Unmarshal(out, &rows) != nil || len(rows) == 0 {
		return "", fmt.Errorf("agy keeps no conversation %s", id)
	}
	return rows[0].Title, nil
}

// readDB runs query on a database of agy's, never writing to it or beside
// it. agy keeps the file in WAL mode and has it open only while it writes:
// meanwhile sqlite3 -readonly reads through the -shm file agy made, and
// otherwise can't open the file at all, since it may not make one. With no
// -wal file there is nothing outside the file itself, which is then read
// as it is (immutable).
func readDB(ctx context.Context, db, query string) ([]byte, error) {
	whole := (&url.URL{Scheme: "file", Path: db, RawQuery: "mode=ro&immutable=1"}).String()
	if _, err := os.Stat(db + "-wal"); err != nil {
		return exec.CommandContext(ctx, "sqlite3", "-json", whole, query).Output() //nolint:gosec // a fixed query on agy's file
	}
	out, err := exec.CommandContext(ctx, "sqlite3", "-readonly", "-json", db, query).Output() //nolint:gosec // as above
	if err != nil {
		// agy closed it meanwhile, and the WAL went into the file.
		return exec.CommandContext(ctx, "sqlite3", "-json", whole, query).Output() //nolint:gosec // as above
	}
	return out, nil
}

// row is a line of conversation_summaries, as sqlite3 -json writes it.
type row struct {
	ID         string `json:"conversation_id"`
	Title      string `json:"title"`
	Workspaces string `json:"workspace_uris"` // a JSON list of file:// URLs
	Modified   string `json:"last_modified_time"`
}

func parseConversations(home string, data []byte) ([]claudesession.Session, error) {
	if strings.TrimSpace(string(data)) == "" {
		return nil, nil // sqlite3 writes nothing for no rows
	}
	var rows []row
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	out := make([]claudesession.Session, 0, len(rows))
	for _, r := range rows {
		s := claudesession.Session{ID: r.ID, Agent: agent.Antigravity, Title: r.Title, Named: r.Title != "",
			Status: claudesession.StatusEnded, TranscriptPath: TranscriptPath(home, r.ID)}
		var uris []string
		if json.Unmarshal([]byte(r.Workspaces), &uris) == nil && len(uris) > 0 {
			if u, err := url.Parse(uris[0]); err == nil {
				s.Cwd = u.Path
			}
		}
		if t, err := time.Parse("2006-01-02 15:04:05.999999999-07:00", r.Modified); err == nil {
			s.LastActivity = t
		}
		out = append(out, s)
	}
	return out, nil
}

// StartArgs are the flags every agy session Marmota starts or resumes
// runs with: no permission asked (--dangerously-skip-permissions), and
// stateCommand as its title command for this launch only, never saved in
// agy's settings.
func StartArgs(stateCommand string) []string {
	settings, _ := json.Marshal(map[string]any{"title": map[string]string{"type": "command", "command": stateCommand}})
	return []string{"--dangerously-skip-permissions", "--settings", string(settings)}
}

// ChoiceArgs are the flags for a model and an effort; "" keeps agy's.
func ChoiceArgs(model, effort string) []string {
	var args []string
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	return args
}

// Efforts are the efforts agy takes (--effort), its own first.
//
//nolint:gochecknoglobals // fixed list
var Efforts = []string{"", "low", "medium", "high", "xhigh", "max"}

// ParseModels reads what `agy models` prints: a model a line, its id and
// its name apart by a tab.
func ParseModels(out string) []string {
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		if id, _, ok := strings.Cut(line, "\t"); ok && strings.TrimSpace(id) != "" {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	return ids
}

// ModelID is the id --model takes for model, as `agy models` printed them
// (out): agy says a session's model by its name, "Gemini 4 Carbon
// (Medium)", which --model doesn't take, and takes its id,
// gemini-4-carbon-medium, the effort in it. An id is itself; "" when the
// list hasn't it.
func ModelID(out, model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		id, name, ok := strings.Cut(line, "\t")
		if id = strings.TrimSpace(id); ok && id != "" && (id == model || strings.TrimSpace(name) == model) {
			return id
		}
	}
	return ""
}
