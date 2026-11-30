package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/huketo/herdr-cron/internal/model"
)

// The Kind toggle offers the origin pane only when the TUI was opened from one.
func TestKindToggleCyclesThroughThePane(t *testing.T) {
	f := newJobForm(t.TempDir())
	f.toggleKind(+1)
	if f.kind() != kindAgent {
		t.Fatalf("without a pane, shell → %v, want agent", f.kind())
	}
	f.toggleKind(+1)

	f.pane = "wF:p1"
	want := []formKind{kindPane, kindAgent, kindShell}
	for _, k := range want {
		f.toggleKind(+1)
		if f.kind() != k {
			t.Fatalf("toggle went to %v, want %v", f.kind(), k)
		}
	}
	f.toggleKind(-1)
	if f.kind() != kindAgent {
		t.Fatalf("← from shell went to %v, want agent", f.kind())
	}
}

// n in a TUI opened from pane wF:p1, Kind → pane, save: an agent job that prompts that
// pane, with the name as its prompt and the human's session as its default.
func TestNewJobFormPromptsTheOriginPane(t *testing.T) {
	t.Setenv("HERDR_SESSION", "")
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{
		"focused_pane_cwd": t.TempDir(), "focused_pane_id": "wF:p1",
	}))
	m := newSized(t, 110, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m = typeText(t, m, "ping the author")
	m, _ = press(t, m, keyTab)
	m, _ = press(t, m, keySpace)
	if m.form.kind() != kindPane {
		t.Fatalf("space on Kind gave %v, want pane", m.form.kind())
	}
	if !strings.Contains(m.form.view(100, 40), "pane wF:p1") {
		t.Error("the Kind row does not name the pane")
	}
	m, _ = press(t, m, keyTab)
	m, _ = press(t, m, keyTab)
	m = typeText(t, m, "+2h")
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)

	j := loadJob(t, m, "ping-the-author")
	p, ok := j.Payload.(model.AgentPayload)
	if !ok || p.Pane != "wF:p1" || p.Prompt != "ping the author" || p.Session != "current" {
		t.Fatalf("payload = %#v", j.Payload)
	}
}

// Editing a pane job: switching to a new agent drops agent.pane; switching to shell leaves
// no agent map behind.
func TestEditFormMovesAJobOffThePane(t *testing.T) {
	m := newEditModel(t)
	// Make ask a pane job through the same writer, then reopen it.
	m, _ = press(t, m, keyE)
	m.form.pane, m.form.toPane = "wF:p1", true
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if p := askPane(t, m); p != "wF:p1" {
		t.Fatalf("pane = %q after the first edit", p)
	}

	m.snap = Load(m.roots) // the refresh a save schedules, run here
	m, _ = press(t, m, keyE)
	if m.form.kind() != kindPane {
		t.Fatalf("a pane job opened as %v", m.form.kind())
	}
	m.form.toggleKind(+1) // pane → new agent
	m, cmd = press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if p := askPane(t, m); p != "" {
		t.Fatalf("pane = %q, want it removed", p)
	}

	m.snap = Load(m.roots)
	m, _ = press(t, m, keyE)
	m.form.pane, m.form.toPane = "wF:p1", true
	m.form.toggleKind(+1) // pane → new agent
	m.form.toggleKind(+1) // → shell
	m.form.inputs[fieldBody].SetValue("echo moved")
	m, cmd = press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if m.form != nil {
		t.Fatalf("the form stayed open: %q", m.form.err)
	}
	raw, err := os.ReadFile(m.roots.JobsFile())
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(raw), "id: ask")
	if start < 0 {
		t.Fatalf("ask is gone:\n%s", raw)
	}
	ask := string(raw)[start:]
	if i := strings.Index(ask, "- id:"); i >= 0 { // ask is last in the fixture today
		ask = ask[:i]
	}
	if strings.Contains(ask, "agent") {
		t.Errorf("a shell job kept an agent map:\n%s", ask)
	}
}

func askPane(t *testing.T, m *Model) string {
	t.Helper()
	p, ok := loadJob(t, m, "ask").Payload.(model.AgentPayload)
	if !ok {
		t.Fatal("ask is no longer an agent job")
	}
	return p.Pane
}

// e in a TUI opened from a pane offers that pane for a job that starts its own agent.
func TestEditFormOffersTheOriginPane(t *testing.T) {
	t.Setenv("HERDR_SESSION", "")
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{"focused_pane_id": "wF:p1"}))
	m := newEditModel(t)
	m, _ = press(t, m, keyE) // ask: a new-agent job
	if m.form.kind() != kindAgent || m.form.pane != "wF:p1" {
		t.Fatalf("kind %v, pane %q", m.form.kind(), m.form.pane)
	}
	m.form.toggleKind(-1) // new agent → pane
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if p := askPane(t, m); p != "wF:p1" {
		t.Fatalf("pane = %q", p)
	}
}
