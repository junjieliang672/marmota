package ask

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/junjieliang672/marmota/src/pkg/claudesession"
)

// A turn is laid out once, but a reply that goes on as the session works is
// drawn as it is now, and so are its tools.
func TestATurnIsDrawnAgainWhenItGoesOn(t *testing.T) {
	s := Session{Title: "s", Turns: []claudesession.Turn{{Prompt: "fix it", Reply: "Looking."}}}
	PrepareTurns(s, 80)
	first := ansi.Strip(RenderSession(s, "", 80, 30, 0, true))
	if !strings.Contains(first, "Looking.") {
		t.Fatalf("the reply isn't drawn:\n%s", first)
	}
	s.Turns[0].Reply += "\n\nFixed in app.go."
	s.Turns[0].Tools = []string{"Edit(app.go)"}
	again := ansi.Strip(RenderSession(s, "", 80, 30, 0, true))
	if !strings.Contains(again, "Fixed in app.go.") || !strings.Contains(again, "Edit(app.go)") {
		t.Fatalf("what the turn went on with isn't drawn:\n%s", again)
	}
}

// The session's name is on the preview's bottom edge, with how it stands
// after it; an edge too short for both keeps the name whole.
func TestThePreviewNamesItsSessionOnItsBottomEdge(t *testing.T) {
	s := Session{Glyph: "○", Title: "marmota-nova", State: "waiting for your next prompt", Hint: "V pin"}
	foot := func(width int) string {
		lines := strings.Split(ansi.Strip(RenderSession(s, "", width, 12, 0, false)), "\n")
		return lines[len(lines)-1]
	}
	assert.True(t, strings.HasPrefix(foot(80), "╰─ ○ marmota-nova waiting for your next prompt ─"), foot(80))
	assert.True(t, strings.HasSuffix(foot(80), " V pin ─╯"), foot(80))

	narrow := foot(40)
	assert.True(t, strings.HasPrefix(narrow, "╰─ ○ marmota-nova ─"), "the name alone: %q", narrow)
	assert.NotContains(t, narrow, "waiting")

	cell := strings.Split(ansi.Strip(RenderCell(s, Cell{Number: 2, Scroll: 0, More: 1}, 40, 8)), "\n")
	assert.True(t, strings.HasPrefix(cell[7], "╰─ ○ 2 marmota-nova ─"), "a cell's too: %q", cell[7])
	assert.True(t, strings.HasSuffix(cell[7], " +1 more ─╯"), cell[7])
}
