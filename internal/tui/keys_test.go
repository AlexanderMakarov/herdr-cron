package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/huketo/herdr-cron/internal/model"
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

func TestCopyJobNameAndPrompt(t *testing.T) {
	m := newSized(t, 110, 32)
	job := m.snap.Jobs[m.jobs.Cursor()].Job
	job.Name = "Résumé\nFollow-up"
	prompt := "Review the changes.\n  Include the tests."
	job.Payload = model.AgentPayload{Prompt: prompt}

	nameKey := tea.KeyPressMsg{Code: 'c', Text: "c"}
	promptKey := tea.KeyPressMsg{Code: 'C', Text: "C"}
	shiftedPromptKey := tea.KeyPressMsg{Code: 'c', Mod: tea.ModShift}
	assertCopy := func(key tea.KeyPressMsg, want string) {
		t.Helper()
		_, cmd := m.Update(key)
		if cmd == nil {
			t.Fatalf("%s on screen %v produced no clipboard command", key, m.screen)
		}
		if got := cmd(); got != tea.SetClipboard(want)() {
			t.Errorf("%s on screen %v copied %q, want %q", key, m.screen, got, want)
		}
	}

	assertCopy(nameKey, job.Name)
	assertCopy(promptKey, prompt)
	assertCopy(shiftedPromptKey, prompt)
	m.openJob(job.ID)
	m.jobs.Move(1)
	assertCopy(nameKey, job.Name)
	assertCopy(promptKey, prompt)

	job.Name = ""
	job.Payload = model.ShellPayload{}
	assertCopy(nameKey, job.ID)
	if _, cmd := m.Update(promptKey); cmd != nil || m.status != "this job has no prompt" {
		t.Fatal("a shell job should report that it has no prompt without copying")
	}
}
