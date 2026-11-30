package tui

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/huketo/herdr-cron/internal/config"
	"github.com/huketo/herdr-cron/internal/model"
)

func press(t *testing.T, m *Model, k tea.KeyPressMsg) (*Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(k)
	return asModel(t, updated), cmd
}

func typeText(t *testing.T, m *Model, s string) *Model {
	t.Helper()
	for _, r := range s {
		m, _ = press(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

// paneContext encodes HERDR_PLUGIN_CONTEXT_JSON the way Herdr does. Pasting a path into a
// JSON literal breaks on Windows, where `C:\Users\…` holds the invalid escape `\U`.
func paneContext(t *testing.T, fields map[string]string) string {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var (
	keyTab   = tea.KeyPressMsg{Code: tea.KeyTab}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keySpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
)

// submit runs the write command the form returned and feeds its result back, the way the
// Bubble Tea runtime would.
func submit(t *testing.T, m *Model, cmd tea.Cmd) *Model {
	t.Helper()
	if cmd == nil {
		t.Fatalf("submitting produced no command; form error: %q", m.form.err)
	}
	msg, ok := cmd().(jobAddedMsg)
	if !ok {
		t.Fatalf("submitting produced %T, want jobAddedMsg", cmd())
	}
	updated, _ := m.Update(msg)
	return asModel(t, updated)
}

func loadJob(t *testing.T, m *Model, id string) *model.Resolved {
	t.Helper()
	loaded, issues := config.Load(m.roots.JobsFile())
	if len(issues) > 0 {
		t.Fatalf("jobs.yaml is invalid after the write: %v", issues)
	}
	j, ok := loaded.Job(id)
	if !ok {
		t.Fatalf("%s is not in jobs.yaml", id)
	}
	return j
}

func TestNewJobFormWritesAShellJobInTheOriginPaneCwd(t *testing.T) {
	origin := t.TempDir()
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON",
		paneContext(t, map[string]string{"workspace_cwd": "/elsewhere", "focused_pane_cwd": origin}))
	m := newSized(t, 110, 32)

	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.form == nil {
		t.Fatal("n did not open the new-job form")
	}
	if got := m.form.value(fieldCwd); got != origin {
		t.Fatalf("cwd = %q, want the focused herdr pane's %q", got, origin)
	}

	m = typeText(t, m, "Try caching")
	m, _ = press(t, m, keyTab)                                       // → kind, left at shell
	m, _ = press(t, m, keyTab)                                       // → command, pre-filled
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}) // clear the reminder
	m = typeText(t, m, "echo hi")
	m, _ = press(t, m, keyTab) // → schedule
	m = typeText(t, m, "+2h")
	if !strings.Contains(m.View().Content, "→ once,") {
		t.Error("the schedule preview does not say when the job fires")
	}
	m, _ = press(t, m, keyEnter) // → cwd
	before := time.Now()
	m, cmd := press(t, m, keyEnter) // enter on the last field saves
	m = submit(t, m, cmd)

	if m.form != nil {
		t.Fatalf("the form stayed open after a successful write: %q", m.form.err)
	}
	j := loadJob(t, m, "try-caching")
	if j.Name != "Try caching" || j.Kind != "shell" || j.Cwd != origin {
		t.Errorf("job = name %q kind %q cwd %q", j.Name, j.Kind, j.Cwd)
	}
	if p, ok := j.Payload.(model.ShellPayload); !ok || p.Command != "echo hi" {
		t.Errorf("payload = %#v, want the shell command", j.Payload)
	}
	// "+2h" is resolved once and stored as an instant, never as relative text.
	at, err := time.Parse(time.RFC3339, j.Schedule.At)
	if err != nil {
		t.Fatalf("schedule.at = %q, want an RFC 3339 instant: %v", j.Schedule.At, err)
	}
	if d := at.Sub(before); d < 119*time.Minute || d > 121*time.Minute {
		t.Errorf("schedule.at is %s from now, want about 2h", d)
	}
}

func TestNewJobFormWritesAnAgentJob(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // the trust pre-flight reads ~/.claude.json
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{"focused_pane_cwd": t.TempDir()}))
	m := newSized(t, 110, 32)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	m, _ = press(t, m, keyTab)   // → kind
	m, _ = press(t, m, keySpace) // shell → agent
	m, _ = press(t, m, keyTab)   // → prompt
	m = typeText(t, m, "continue")
	m, _ = press(t, m, keyTab)
	m = typeText(t, m, "0 9 * * 1-5")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = submit(t, m, cmd)

	j := loadJob(t, m, "continue") // no name: the id comes from the prompt
	if p, ok := j.Payload.(model.AgentPayload); !ok || p.Prompt != "continue" {
		t.Errorf("payload = %#v, want an agent prompt", j.Payload)
	}
	if j.Schedule.Type != "cron" || j.Schedule.Expression != "0 9 * * 1-5" {
		t.Errorf("schedule = %+v, want the cron expression as typed", j.Schedule)
	}
}

func TestNewJobFormKeepsWhatWasTypedOnError(t *testing.T) {
	m := newSized(t, 110, 32)
	before, _ := os.ReadFile(m.roots.JobsFile())
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	// The command starts pre-filled on most platforms; empty it so the missing-command
	// error is the same everywhere.
	m.form.inputs[fieldBody].SetValue("")
	// q and ? are text inside the form, not quit and help.
	m = typeText(t, m, "q?")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("an empty command was submitted")
	}
	if m.form == nil || m.form.err != "command is required" {
		t.Fatalf("form = %+v, want it open with the missing-command error", m.form)
	}
	if got := m.form.value(fieldName); got != "q?" {
		t.Fatalf("name = %q, want the typed text kept", got)
	}

	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.form != nil {
		t.Fatal("esc did not close the form")
	}
	after, _ := os.ReadFile(m.roots.JobsFile())
	if string(before) != string(after) {
		t.Error("a cancelled form wrote jobs.yaml")
	}
}

// The inputs' cursor blinks by message, and every such message reaches the form. Only
// typing may clear the error: a blink wiped it half a second after it appeared.
func TestNewJobFormErrorSurvivesNonKeyMessages(t *testing.T) {
	m := newSized(t, 110, 32)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m, _ = press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.form.err == "" {
		t.Fatal("an empty form saved without an error")
	}
	type blinkLike struct{}
	updated, _ := m.Update(blinkLike{})
	m = asModel(t, updated)
	if m.form.err == "" {
		t.Fatal("a non-key message cleared the form error")
	}
	m = typeText(t, m, "x")
	if m.form.err != "" {
		t.Fatalf("typing did not clear the error: %q", m.form.err)
	}
}

// "build-smoke" is a fixture job: the form's id must be made unique when written, and the
// status line must name the id that was actually written.
func TestNewJobFormSuffixesATakenID(t *testing.T) {
	m := newSized(t, 110, 32)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m.form.inputs[fieldName].SetValue("Build smoke")
	m.form.inputs[fieldBody].SetValue("true")
	m.form.inputs[fieldSchedule].SetValue("+1h")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = submit(t, m, cmd)
	loadJob(t, m, "build-smoke-2")
	if !strings.Contains(m.status, "build-smoke-2") {
		t.Errorf("status = %q, want it to name build-smoke-2", m.status)
	}
}

// The everyday case: a reminder is a name and a schedule. The pre-filled command shows the
// name through $HERDR_CRON_JOB_NAME, so nothing else is typed.
func TestNewJobFormDefaultsToAReminder(t *testing.T) {
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{"focused_pane_cwd": t.TempDir()}))
	m := newSized(t, 110, 32)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	reminder := defaultReminder(runtime.GOOS)
	if reminder == "" {
		t.Skipf("no default reminder on %s", runtime.GOOS)
	}
	if got := m.form.value(fieldBody); got != reminder {
		t.Fatalf("command = %q, want the default reminder", got)
	}

	// With the reminder untouched the name is its text, so it is required.
	m.form.inputs[fieldSchedule].SetValue("+1h")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || !strings.HasPrefix(m.form.err, "name is required") {
		t.Fatalf("saved a reminder with no text: err %q", m.form.err)
	}

	m.form.inputs[fieldName].SetValue("Review the cache PR")
	m, cmd = press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = submit(t, m, cmd)
	j := loadJob(t, m, "review-the-cache-pr")
	if p, ok := j.Payload.(model.ShellPayload); !ok || p.Command != reminder {
		t.Errorf("payload = %#v, want the default reminder", j.Payload)
	}
}

// The reminder is a shell command: it leaves with the shell kind and comes back with it,
// but text the user typed is never discarded.
func TestNewJobFormKindToggleKeepsTypedText(t *testing.T) {
	f := newJobForm("/tmp")
	f.reminder = "notify"
	f.inputs[fieldBody].SetValue("notify")

	f.toggleKind(+1)
	if !f.agent || f.value(fieldBody) != "" {
		t.Fatalf("to agent: body %q, want the reminder cleared", f.value(fieldBody))
	}
	f.toggleKind(+1)
	if f.agent || f.value(fieldBody) != "notify" {
		t.Fatalf("back to shell: body %q, want the reminder restored", f.value(fieldBody))
	}

	f.inputs[fieldBody].SetValue("make test")
	f.toggleKind(+1)
	f.toggleKind(+1)
	if f.value(fieldBody) != "make test" {
		t.Fatalf("typed text was replaced: %q", f.value(fieldBody))
	}
}

func TestDefaultReminderUsesTheEnvironmentNotInterpolation(t *testing.T) {
	for _, goos := range []string{"linux", "freebsd", "darwin"} {
		r := defaultReminder(goos)
		if !strings.Contains(r, `"$HERDR_CRON_JOB_NAME"`) {
			t.Errorf("%s: %q does not read the name from the environment", goos, r)
		}
	}
	if !strings.Contains(defaultReminder("linux"), "-t 0") {
		t.Error("the Linux reminder expires; it must stay until clicked")
	}
	// A name that starts with "-" (a bulleted list) failed as "Unknown option".
	if !strings.Contains(defaultReminder("linux"), `-- "$(basename`) {
		t.Error("the Linux reminder does not end its options before the name")
	}
	if defaultReminder("windows") != "" {
		t.Error("windows has no default reminder")
	}
}

// Free text wraps inside its field, under its own column, and never past the frame; a
// one-row field (cwd) scrolls instead of wrapping.
func TestNewJobFormWrapsFreeTextInsideItsField(t *testing.T) {
	m := newSized(t, 110, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	long := strings.TrimSpace(strings.Repeat("long command ", 20))
	m.form.inputs[fieldBody].SetValue(long)
	m.form.inputs[fieldCwd].SetValue("/" + strings.Repeat("deep/", 40))
	frame := m.View().Content

	for i, line := range strings.Split(frame, "\n") {
		if w := lipgloss.Width(line); w > 110 {
			t.Errorf("line %d is %d cells, wider than the terminal", i, w)
		}
	}
	// Read the form's own rendering: the screen behind it shows through at the edges, and
	// what it shows (countdowns, times) depends on the clock and the time zone.
	lines := strings.Split(ansi.Strip(m.form.view(m.width-8, m.height)), "\n")
	// The command's rows run from its label to the schedule's; their words, in order, must
	// be the whole command.
	var words []string
	in := false
	for _, line := range lines {
		switch {
		case strings.Contains(line, "Schedule  "): // the padded label, not the hint's words
			in = false
		case strings.Contains(line, "Command  "):
			in = true
			line = line[strings.Index(line, "Command  ")+len("Command  "):]
		}
		if in {
			words = append(words, strings.Fields(strings.ReplaceAll(line, "│", " "))...)
		}
	}
	if got := strings.Join(words, " "); got != long {
		t.Errorf("the command field shows %q, want all of it", got)
	}
	var cwdRows int
	for i, line := range lines {
		if strings.Contains(line, "Cwd ") {
			cwdRows++
			if i+1 < len(lines) && strings.Contains(lines[i+1], "deep/") {
				t.Errorf("the cwd wrapped onto %q", lines[i+1])
			}
		}
	}
	if cwdRows != 1 {
		t.Errorf("found %d Cwd rows", cwdRows)
	}
}

var (
	keyShiftEnter = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	keyCtrlJ      = tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl}
	// What a terminal sends for shift+enter when it is set to ESC CR, as WezTerm and
	// Alacritty commonly are for Claude Code.
	keyAltEnter = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}
)

// enter always moves on; shift+enter (or ctrl+j, the LF byte, for terminals that cannot
// report shift+enter) breaks the line, in Name and in Command alike.
func TestNewJobFormLineBreaksAndEnter(t *testing.T) {
	if keyShiftEnter.String() != "shift+enter" || keyCtrlJ.String() != "ctrl+j" {
		t.Fatalf("keys stringify as %q and %q", keyShiftEnter.String(), keyCtrlJ.String())
	}
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{"focused_pane_cwd": t.TempDir()}))
	m := newSized(t, 110, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m = typeText(t, m, "Two steps")
	m, _ = press(t, m, keyShiftEnter)
	m = typeText(t, m, "in one job")
	m, _ = press(t, m, keyAltEnter)
	m = typeText(t, m, "and a third line")
	if m.form.focus != fieldName {
		t.Fatal("shift+enter or alt+enter in Name left the field")
	}
	if got := m.form.inputs[fieldName].Value(); got != "Two steps\nin one job\nand a third line" {
		t.Fatalf("name is %q", got)
	}
	m, _ = press(t, m, keyEnter)
	if m.form.focus != fieldKind {
		t.Fatalf("enter in Name went to field %d, want Kind", m.form.focus)
	}
	m, _ = press(t, m, keyTab)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m = typeText(t, m, "make build")
	m, _ = press(t, m, keyCtrlJ)
	m = typeText(t, m, "make test")
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyUp}) // row 2 → row 1, still in Command
	if m.form.focus != fieldBody {
		t.Fatal("↑ on the second row left the field")
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyUp}) // first row: leaves
	if m.form.focus != fieldKind {
		t.Fatalf("↑ on the first row went to field %d, want Kind", m.form.focus)
	}
	m.form.inputs[fieldSchedule].SetValue("+1h")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = submit(t, m, cmd)
	j := loadJob(t, m, "two-steps-in-one-job-and-a-third-line")
	if j.Name != "Two steps\nin one job\nand a third line" {
		t.Errorf("name = %q, want the line break kept", j.Name)
	}
	if p, ok := j.Payload.(model.ShellPayload); !ok || p.Command != "make build\nmake test" {
		t.Errorf("payload = %#v, want both lines", j.Payload)
	}
	// The job list is one row per job: the name is flattened there, not cut. The write's
	// follow-up store re-read is a command submit does not run, so apply it here.
	updated, _ := m.Update(snapshotMsg(Load(m.roots)))
	m = asModel(t, updated)
	if !strings.Contains(ansi.Strip(m.View().Content), "│ ●   Two steps in") { // flattened; the cell is narrow
		t.Error("the job list does not show the two-line name on one row")
	}
}

// The name is the text the user wrote down; for an agent it is also the prompt.
func TestNewJobFormAgentUsesTheNameAsThePrompt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", paneContext(t, map[string]string{"focused_pane_cwd": t.TempDir()}))
	m := newSized(t, 110, 40)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m, _ = press(t, m, keyTab)
	m, _ = press(t, m, keySpace) // → agent; the untouched reminder is cleared
	m.form.inputs[fieldSchedule].SetValue("+1h")

	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || m.form.err != "name or prompt is required" {
		t.Fatalf("an empty agent job: err %q", m.form.err)
	}

	m.form.inputs[fieldName].SetValue("Continue the refactor\nand run the tests")
	m, cmd = press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	m = submit(t, m, cmd)
	j := loadJob(t, m, "continue-the-refactor-and-run-the-tests")
	if p, ok := j.Payload.(model.AgentPayload); !ok || p.Prompt != "Continue the refactor\nand run the tests" {
		t.Errorf("payload = %#v, want the name as the prompt", j.Payload)
	}
}

// The growing fields share the terminal's height: more than the old three rows when there
// is room, and never so many that the form runs off the screen.
func TestNewJobFormFieldsGrowWithTheTerminal(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("a fairly long reminder text ", 300)) // ≫ any cap
	for _, h := range []int{24, 40, 60} {
		m := newSized(t, 110, h)
		m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
		m.form.inputs[fieldName].SetValue(long)
		m.form.inputs[fieldBody].SetValue(long)
		frame := m.View().Content
		if got := lipgloss.Height(frame); got > h {
			t.Errorf("h=%d: the frame is %d rows", h, got)
		}
		name := m.form.name
		if want := (h - formFixedRows) / 2; name.Height() != want {
			t.Errorf("h=%d: Name is %d rows, want %d", h, name.Height(), want)
		}
	}
}

func TestNewJobFormRefusesAPastInstant(t *testing.T) {
	m := newSized(t, 110, 32)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'n', Text: "n"})
	m.form.inputs[fieldBody].SetValue("true")
	m.form.inputs[fieldSchedule].SetValue("2020-01-01T00:00:00Z")
	m, cmd := press(t, m, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || m.form == nil || !strings.Contains(m.form.err, "already passed") {
		t.Fatalf("a past instant was not refused: form %+v", m.form)
	}
}

func TestJobID(t *testing.T) {
	for in, want := range map[string]string{
		"Try caching!":          "try-caching",
		"  --spaced  out--  ":   "spaced-out",
		"Проверить кэш":         "job",
		"build 2.0 (beta)":      "build-2-0-beta",
		strings.Repeat("a", 60): strings.Repeat("a", 40),
	} {
		if got := jobID(in); got != want {
			t.Errorf("jobID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultCwd(t *testing.T) {
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	wd := func(dir string) func() (string, error) {
		return func() (string, error) { return dir, nil }
	}
	home, _ := os.UserHomeDir()
	cases := []struct {
		name   string
		env    map[string]string
		getwd  func() (string, error)
		expect string
	}{
		{"the focused pane wins", map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": `{"focused_pane_cwd":"/p","workspace_cwd":"/w"}`},
			wd("/proc-cwd"), "/p"},
		{"then the workspace", map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": `{"workspace_cwd":"/w"}`},
			wd("/proc-cwd"), "/w"},
		{"a plain shell uses its own cwd", nil, wd("/proc-cwd"), "/proc-cwd"},
		{"never the plugin root", map[string]string{"HERDR_PLUGIN_ROOT": "/plugin"}, wd("/plugin"), home},
		{"bad context JSON falls through", map[string]string{"HERDR_PLUGIN_CONTEXT_JSON": `{`},
			wd("/proc-cwd"), "/proc-cwd"},
		{"no cwd at all", nil, func() (string, error) { return "", errors.New("gone") }, home},
	}
	for _, c := range cases {
		if got := defaultCwd(env(c.env), c.getwd); got != c.expect {
			t.Errorf("%s: got %q, want %q", c.name, got, c.expect)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		2 * time.Hour:                   "2h",
		90 * time.Minute:                "1h30m",
		45*time.Minute + 20*time.Second: "45m",
		76 * time.Hour:                  "3d 4h",
		48 * time.Hour:                  "2d",
		10 * time.Second:                "<1m",
	} {
		if got := humanDuration(d); got != want {
			t.Errorf("humanDuration(%s) = %q, want %q", d, got, want)
		}
	}
}
