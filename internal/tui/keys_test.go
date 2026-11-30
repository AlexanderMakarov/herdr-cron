package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/huketo/herdr-cron/internal/store"
)

// Bubble Tea v2 names the space key "space", never " ". The toggle was bound to " " alone,
// so pressing space never paused or resumed a job; only a click on the glyph did.
func TestSpaceTogglesTheCursorJobFromTheKeyboard(t *testing.T) {
	m := newSized(t, 110, 32)
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	if space.String() != "space" {
		t.Fatalf("space key stringifies as %q", space.String())
	}
	_, cmd := m.Update(space)
	if cmd == nil {
		t.Fatal("space produced no command")
	}
	if done, ok := cmd().(actionDoneMsg); !ok || done.err != nil {
		t.Fatalf("space produced %#v", cmd())
	}
	ov, err := store.New(m.roots).LoadOverrides()
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Overrides) != 1 {
		t.Fatalf("overrides = %+v, want the cursor job paused", ov.Overrides)
	}
}
