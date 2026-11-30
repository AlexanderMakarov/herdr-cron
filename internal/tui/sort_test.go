package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// sortFixture writes three jobs whose order differs by id and by next run:
// by next run z-soon (1h), c-late (3h), then a-paused (paused: no next run, last).
func sortFixture(t *testing.T, soon, late time.Duration) *Model {
	t.Helper()
	m := newSized(t, 110, 32)
	writeSortJobs(t, m, soon, late)
	updated, _ := m.Update(snapshotMsg(Load(m.roots)))
	return asModel(t, updated)
}

func writeSortJobs(t *testing.T, m *Model, soon, late time.Duration) {
	t.Helper()
	cwd := filepath.ToSlash(t.TempDir())
	at := func(d time.Duration) string { return time.Now().Add(d).Truncate(time.Second).Format(time.RFC3339) }
	jobs := fmt.Sprintf(`version: 1
jobs:
  - id: a-paused
    enabled: false
    schedule: { every: 10m }
    kind: shell
    shell: { command: "true" }
    cwd: %[1]s
  - id: c-late
    schedule: { at: %[2]q }
    kind: shell
    shell: { command: "true" }
    cwd: %[1]s
  - id: z-soon
    schedule: { at: %[3]q }
    kind: shell
    shell: { command: "true" }
    cwd: %[1]s
`, cwd, at(late), at(soon))
	if err := os.WriteFile(m.roots.JobsFile(), []byte(jobs), 0o644); err != nil {
		t.Fatal(err)
	}
}

func order(m *Model) string {
	ids := make([]string, len(m.snap.Jobs))
	for i, v := range m.snap.Jobs {
		ids[i] = v.Job.ID
	}
	return strings.Join(ids, ",")
}

func TestJobListSortsByNextRunByDefault(t *testing.T) {
	m := sortFixture(t, time.Hour, 3*time.Hour)
	if got := order(m); got != "z-soon,c-late,a-paused" {
		t.Fatalf("order = %s, want soonest first and the job with no next run last", got)
	}
	if !strings.Contains(m.View().Content, "next run ▾") {
		t.Error("the header does not mark the next-run column as the sort key")
	}
}

func TestSortKeyTogglesAndTheCursorFollowsTheJob(t *testing.T) {
	m := sortFixture(t, time.Hour, 3*time.Hour)
	if m.cursorJob() != "z-soon" {
		t.Fatalf("cursor on %q, want the first row", m.cursorJob())
	}
	updated, _ := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	m = asModel(t, updated)
	if got := order(m); got != "a-paused,c-late,z-soon" {
		t.Fatalf("after s: order = %s, want by id", got)
	}
	if m.cursorJob() != "z-soon" {
		t.Errorf("after s the cursor is on %q, want it to stay on z-soon", m.cursorJob())
	}
	if !strings.Contains(m.View().Content, "job ▾") {
		t.Error("the header does not mark the job column as the sort key")
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	m = asModel(t, updated)
	if got := order(m); got != "z-soon,c-late,a-paused" {
		t.Fatalf("after s s: order = %s, want next run again", got)
	}
}

// The store is re-read every two seconds and next-run order moves as time passes; the
// cursor must stay on the job it was on, not on the row number.
func TestRefreshKeepsTheCursorOnTheSameJob(t *testing.T) {
	m := sortFixture(t, time.Hour, 3*time.Hour) // z-soon, c-late, a-paused
	if m.cursorJob() != "z-soon" {
		t.Fatalf("cursor on %q", m.cursorJob())
	}
	writeSortJobs(t, m, 5*time.Hour, 3*time.Hour) // z-soon now fires after c-late
	updated, _ := m.Update(snapshotMsg(Load(m.roots)))
	m = asModel(t, updated)
	if got := order(m); got != "c-late,z-soon,a-paused" {
		t.Fatalf("order = %s", got)
	}
	if m.cursorJob() != "z-soon" {
		t.Errorf("after the refresh the cursor is on %q, want z-soon", m.cursorJob())
	}
}
