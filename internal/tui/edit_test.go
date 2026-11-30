package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/huketo/herdr-cron/internal/model"
	"github.com/huketo/herdr-cron/internal/paths"
)

// A one-shot that already fired, with fields the form does not show, and an agent job
// whose prompt is its name.
const editFixture = `version: 1
jobs:
  - id: reminder
    name: Old name
    schedule: { at: "2020-01-01T09:00:00Z" }
    kind: shell
    shell: { command: "echo hi" }
    cwd: %[1]s
    env: { KEEP: "yes" }
    timeout: 5m
  - id: no-cwd
    name: Daemon cwd
    schedule: { cron: "0 9 * * *" }
    kind: shell
    shell:
      command: |
        echo block
  - id: ask
    name: Review the PR
    schedule: { every: 90m }
    kind: agent
    agent: { prompt: Review the PR }
    cwd: %[1]s
`

func newEditModel(t *testing.T) *Model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HERDR_CRON_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := fmt.Sprintf(editFixture, filepath.ToSlash(t.TempDir()))
	if err := os.WriteFile(filepath.Join(home, "config", "jobs.yaml"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	roots, err := paths.Resolve(paths.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	updated, _ := New(roots).Update(tea.WindowSizeMsg{Width: 110, Height: 40})
	return asModel(t, updated)
}

var (
	keyE     = tea.KeyPressMsg{Code: 'e', Text: "e"}
	keyCtrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	keyCtrlS = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
)

// Renaming writes the name and nothing else: the past instant is not re-validated, and
// env, timeout and the command stay as written.
func TestEditFormWritesOnlyWhatChanged(t *testing.T) {
	m := newEditModel(t)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown}) // the list is by id: ask, no-cwd, reminder
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = press(t, m, keyE)
	if m.form == nil || m.form.editID != "reminder" {
		t.Fatal("e did not open the form on the cursor's job")
	}
	if got := m.form.value(fieldBody); got != "echo hi" {
		t.Fatalf("command shows %q", got)
	}
	m, _ = press(t, m, keyCtrlU)
	m = typeText(t, m, "- new name")
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if m.form != nil {
		t.Fatalf("the form stayed open: %q", m.form.err)
	}

	j := loadJob(t, m, "reminder")
	if j.Name != "- new name" {
		t.Errorf("name = %q", j.Name)
	}
	if p, ok := j.Payload.(model.ShellPayload); !ok || p.Command != "echo hi" {
		t.Errorf("payload = %#v", j.Payload)
	}
	if j.Env["KEEP"] != "yes" || j.TimeoutSec != 300 {
		t.Errorf("env %v, timeout %ds: fields the form does not show were touched", j.Env, j.TimeoutSec)
	}
	raw, err := os.ReadFile(m.roots.JobsFile())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `at: "2020-01-01T09:00:00Z"`) {
		t.Errorf("the schedule was rewritten:\n%s", raw)
	}
	if strings.Count(string(raw), "- id:") != 3 {
		t.Errorf("the edit added a job:\n%s", raw)
	}
}

// An agent prompt that is the name shows as an empty Prompt, so it follows a new name.
func TestEditFormAgentPromptFollowsTheName(t *testing.T) {
	m := newEditModel(t)
	m, _ = press(t, m, keyE)
	if m.form == nil || m.form.editID != "ask" || !m.form.agent {
		t.Fatal("e did not open the agent job")
	}
	if got := m.form.value(fieldBody); got != "" {
		t.Errorf("prompt shows %q, want empty: it is the name", got)
	}
	if got := m.form.value(fieldSchedule); got != "1h30m" {
		t.Errorf("schedule shows %q", got)
	}
	m, _ = press(t, m, keyCtrlU)
	m = typeText(t, m, "Review the PR and fix CI")
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)

	j := loadJob(t, m, "ask")
	if p, ok := j.Payload.(model.AgentPayload); !ok || p.Prompt != "Review the PR and fix CI" {
		t.Errorf("payload = %#v", j.Payload)
	}
	if j.Schedule.EverySec != 90*60 {
		t.Errorf("schedule = %+v", j.Schedule)
	}
}

// A changed schedule is validated like a new one.
func TestEditFormRefusesAChangedPastInstant(t *testing.T) {
	m := newEditModel(t)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = press(t, m, keyE)
	for range 3 { // name → kind → command → schedule
		m, _ = press(t, m, keyTab)
	}
	m, _ = press(t, m, keyCtrlU)
	m = typeText(t, m, "2021-01-01T09:00:00Z")
	m, cmd := press(t, m, keyCtrlS)
	if cmd != nil || m.form == nil || m.form.err == "" {
		t.Fatal("a past instant typed into an edit was accepted")
	}
}

// A job without cwd (the daemon's) can be renamed, and its block-scalar command, whose
// trailing newline the form trims, is not rewritten.
func TestEditFormKeepsAnAbsentCwdAndAnUntouchedBlockCommand(t *testing.T) {
	m := newEditModel(t)
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = press(t, m, keyE)
	if m.form == nil || m.form.editID != "no-cwd" {
		t.Fatal("e did not open no-cwd")
	}
	m, _ = press(t, m, keyCtrlU)
	m = typeText(t, m, "Renamed")
	m, cmd := press(t, m, keyCtrlS)
	m = submit(t, m, cmd)
	if m.form != nil {
		t.Fatalf("the form stayed open: %q", m.form.err)
	}
	raw, err := os.ReadFile(m.roots.JobsFile())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "command: |\n        echo block\n") {
		t.Errorf("the untouched command was rewritten:\n%s", raw)
	}
	if strings.Count(string(raw), "cwd:") != 2 {
		t.Errorf("a cwd was added:\n%s", raw)
	}
}

func TestScheduleText(t *testing.T) {
	for _, c := range []struct {
		in   model.ResolvedSchedule
		want string
	}{
		{model.ResolvedSchedule{Type: "cron", Expression: "0 9 * * 1-5"}, "0 9 * * 1-5"},
		{model.ResolvedSchedule{Type: "every", EverySec: 30 * 60}, "30m"},
		{model.ResolvedSchedule{Type: "every", EverySec: 2 * 3600}, "2h"},
		{model.ResolvedSchedule{Type: "every", EverySec: 5400}, "1h30m"},
		{model.ResolvedSchedule{Type: "every", EverySec: 90}, "1m30s"},
		{model.ResolvedSchedule{Type: "at", At: "2026-12-24T18:00:00+09:00"}, "2026-12-24T18:00:00+09:00"},
	} {
		if got := scheduleText(c.in); got != c.want {
			t.Errorf("scheduleText(%+v) = %q, want %q", c.in, got, c.want)
		}
	}
}
