package agysession

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// Home is agy's folder: ~/.gemini/antigravity-cli.
func Home() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

// TranscriptPath is where agy writes a conversation down, a step a line.
func TranscriptPath(home, id string) string {
	return filepath.Join(home, "brain", id, ".system_generated", "logs", "transcript.jsonl")
}

// step is a line of a transcript: what was asked, a reply, or what a tool
// gave back.
type step struct {
	Source    string    `json:"source"` // "USER_EXPLICIT", "MODEL"
	Type      string    `json:"type"`   // "USER_INPUT", "PLANNER_RESPONSE", "GENERIC"
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	ToolCalls []struct {
		Name string `json:"name"`
		// Args are each a JSON value written as a string: "\"/w/a.txt\"".
		Args map[string]string `json:"args"`
	} `json:"tool_calls"`
}

// editTools are the tools that change a file, named by their Path.
//
//nolint:gochecknoglobals // fixed list
var editTools = map[string]bool{"write_file": true, "edit_file": true, "multi_edit_file": true,
	"replace_file_content": true, "write_to_file": true}

// Summary is what a transcript tells of its session.
type Summary struct {
	Turns []claudesession.Turn
	// LastPrompt is what was asked last, LastActivity when it last wrote.
	LastPrompt   string
	LastActivity time.Time
	// EditedFiles are the files its tools changed, first changed first, and
	// Changes what each change was, by file, in the order made: agy keeps
	// no copy of a file from before, so the diff is what its tool calls say.
	EditedFiles []string
	Changes     map[string][]claudesession.Hunk
}

// hunk is a change as a tool call made it: what edit_file replaced (Target
// with Replacement), or all write_file wrote (Content).
func hunk(name string, args map[string]string, at time.Time) (claudesession.Hunk, bool) {
	lines := func(mark, text string) []string {
		if text == "" {
			return nil
		}
		out := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		for i := range out {
			out[i] = mark + out[i]
		}
		return out
	}
	switch name {
	case "edit_file", "replace_file_content", "multi_edit_file":
		old, replaced := argString(args["Target"]), argString(args["Replacement"])
		h := claudesession.Hunk{Lines: append(lines("-", old), lines("+", replaced)...), At: at}
		h.OldLines, h.NewLines = strings.Count(old, "\n")+1, strings.Count(replaced, "\n")+1
		return h, old != "" || replaced != ""
	case "write_file", "write_to_file":
		content := argString(args["Content"])
		h := claudesession.Hunk{Lines: lines("+", content), At: at, NewStart: 1}
		h.NewLines = len(h.Lines)
		return h, true
	}
	return claudesession.Hunk{}, false
}

// Read reads a transcript whole.
func Read(path string) (Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, err
	}
	defer f.Close()
	out := Summary{Changes: map[string][]claudesession.Hunk{}}
	var turn *claudesession.Turn
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, firstLineBytes), longestLineBytes)
	for sc.Scan() {
		var s step
		if json.Unmarshal(sc.Bytes(), &s) != nil {
			continue
		}
		if !s.CreatedAt.IsZero() {
			out.LastActivity = s.CreatedAt
		}
		switch {
		case s.Type == "USER_INPUT":
			out.Turns = append(out.Turns, claudesession.Turn{Prompt: userRequest(s.Content), At: s.CreatedAt})
			turn = &out.Turns[len(out.Turns)-1]
			out.LastPrompt = turn.Prompt
		case turn != nil && s.Type == "PLANNER_RESPONSE":
			out.reply(turn, s)
		}
	}
	return out, sc.Err()
}

const (
	// firstLineBytes is what a line of a transcript is read into first,
	// and longestLineBytes the longest one read: a tool's result can be a
	// whole file.
	firstLineBytes   = 64 << 10
	longestLineBytes = 64 << 20
)

// reply takes a step of agy's answer into its turn: what it wrote, and the
// tools it called, with the files they changed.
func (out *Summary) reply(turn *claudesession.Turn, s step) {
	if text := strings.TrimSpace(s.Content); text != "" {
		if turn.Reply != "" {
			turn.Reply += "\n\n"
		}
		turn.Reply += text
		turn.RepliedAt = s.CreatedAt
		if !turn.RepliedAt.After(turn.At) {
			// agy writes whole seconds: a reply in the second it was asked
			// in still came after the question.
			turn.RepliedAt = turn.At.Add(time.Millisecond)
		}
	}
	for _, call := range s.ToolCalls {
		path := argString(call.Args["Path"])
		turn.Tools = append(turn.Tools, strings.TrimSpace(call.Name+" "+filepath.Base(path)))
		if !editTools[call.Name] || path == "" {
			continue
		}
		if len(out.Changes[path]) == 0 && !slices.Contains(out.EditedFiles, path) {
			out.EditedFiles = append(out.EditedFiles, path)
		}
		if h, ok := hunk(call.Name, call.Args, s.CreatedAt); ok {
			out.Changes[path] = append(out.Changes[path], h)
		}
	}
}

// Conversation is the last limit turns of a transcript.
func Conversation(path string, limit int) ([]claudesession.Turn, error) {
	s, err := Read(path)
	if limit > 0 && len(s.Turns) > limit {
		s.Turns = s.Turns[len(s.Turns)-limit:]
	}
	return s.Turns, err
}

// userRequest is what was asked, out of what agy writes down of it:
// "<USER_REQUEST>\nhi\n</USER_REQUEST>\n<ADDITIONAL_METADATA>…".
func userRequest(content string) string {
	if _, rest, ok := strings.Cut(content, "<USER_REQUEST>"); ok {
		content, _, _ = strings.Cut(rest, "</USER_REQUEST>")
	}
	return strings.TrimSpace(content)
}

// argString is a tool's argument as the string it holds.
func argString(raw string) string {
	var s string
	if json.Unmarshal([]byte(raw), &s) == nil {
		return s
	}
	return raw
}
