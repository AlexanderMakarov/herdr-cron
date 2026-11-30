package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/huketo/herdr-cron/internal/config"
	"github.com/huketo/herdr-cron/internal/model"
	"github.com/huketo/herdr-cron/internal/schedule"
)

// The job form: a keyboard-only modal over the job list that writes through config.AddJob
// for a new job and config.UpdateJob for an edited one, the paths `herdr-cron job add` and
// `job update` take, so there is still exactly one YAML writer (docs/spec/06-tui.md §1.2).

type formField int

const (
	fieldName formField = iota
	fieldKind
	fieldBody // the command for kind: shell, the prompt for kind: agent
	fieldSchedule
	fieldCwd
	fieldCount
)

const formLabelWidth = 10

type jobForm struct {
	inputs [fieldCount]formInput // fieldKind's slot is unused: it is a toggle
	// name and body are inputs[fieldName] and inputs[fieldBody], typed for their row limits.
	name, body *areaInput
	agent      bool
	focus      formField
	err        string
	saving     bool
	now        func() time.Time
	// reminder is the command a shell job starts with: a desktop notification showing the
	// job's name, which makes "name + schedule + save" a complete reminder. "" disables it.
	reminder string
	// editID is the job being edited, "" for a new one. orig is what the form opened with:
	// an edit writes only the fields that differ from it.
	editID string
	orig   formValues
	// pane is the Herdr pane a "pane" job prompts: the pane the TUI was opened from, or an
	// edited job's own. "" when there is none, and the Kind toggle then has no pane option.
	// toPane selects it; it implies agent.
	pane   string
	toPane bool
	// session is the Herdr session the TUI runs in (HERDR_SESSION), "" for the default.
	session string
}

// formValues are the job fields the form shows, as they are written: body is the command
// or the prompt itself, even when the form shows an agent's prompt as "the name".
type formValues struct {
	name, body, schedule, cwd, pane string
	agent                           bool
}

// jobAddedMsg reports the write, of a new job or of an edit (updated). On failure the form
// stays open with what was typed.
type jobAddedMsg struct {
	id      string
	updated bool
	err     error
}

func newJobForm(cwd string) *jobForm {
	f := &jobForm{now: time.Now, reminder: defaultReminder(runtime.GOOS)}
	f.name, f.body = newAreaInput(), newAreaInput()
	f.inputs[fieldName] = f.name
	f.inputs[fieldKind] = newLineInput()
	f.inputs[fieldBody] = f.body
	f.inputs[fieldSchedule] = newLineInput()
	f.inputs[fieldCwd] = newLineInput()
	f.inputs[fieldName].setPlaceholder("the reminder text; also becomes the job id")
	f.inputs[fieldSchedule].setPlaceholder("+2h, 30m, 0 9 * * 1-5, 2026-12-24T18:00:00+09:00")
	f.inputs[fieldCwd].SetValue(cwd)
	f.inputs[fieldBody].SetValue(f.reminder)
	f.setBodyPlaceholder()
	return f
}

// newEditForm opens the form on an existing job. An agent job whose prompt is its name
// shows an empty Prompt, so editing the name keeps the two in step.
func newEditForm(j *model.Resolved) *jobForm {
	f := newJobForm(j.Cwd)
	f.editID = j.ID
	// Compared as the form reads its fields, trimmed: a `|` block keeps a trailing newline,
	// and an untouched command must not count as changed because of it.
	f.orig = formValues{name: strings.TrimSpace(j.Name), schedule: scheduleText(j.Schedule), cwd: j.Cwd}
	shown := ""
	switch p := j.Payload.(type) {
	case model.ShellPayload:
		f.orig.body = strings.TrimSpace(p.Command)
		shown = f.orig.body
	case model.AgentPayload:
		f.orig.agent, f.orig.body, f.orig.pane = true, strings.TrimSpace(p.Prompt), p.Pane
		if f.orig.body != f.orig.name {
			shown = f.orig.body
		}
	}
	f.agent = f.orig.agent
	if f.orig.pane != "" {
		f.pane, f.toPane = f.orig.pane, true
	}
	f.inputs[fieldName].SetValue(f.orig.name)
	f.inputs[fieldBody].SetValue(shown)
	f.inputs[fieldSchedule].SetValue(f.orig.schedule)
	f.setBodyPlaceholder()
	return f
}

// scheduleText is a schedule as the Schedule field takes it: the cron expression, the
// interval ("1h30m", not time.Duration's "1h30m0s"), or the instant.
func scheduleText(s model.ResolvedSchedule) string {
	switch s.Type {
	case "cron":
		return s.Expression
	case "every":
		d := (time.Duration(s.EverySec) * time.Second).String()
		if strings.HasSuffix(d, "m0s") {
			d = strings.TrimSuffix(d, "0s")
		}
		if strings.HasSuffix(d, "h0m") {
			d = strings.TrimSuffix(d, "0m")
		}
		return d
	}
	return s.At
}

// defaultReminder is a notification that stays until it is clicked, titled with the job's
// directory and showing its name. The name reaches the shell as $HERDR_CRON_JOB_NAME, never
// interpolated into the command, so any text is safe in it.
func defaultReminder(goos string) string {
	switch goos {
	case "darwin":
		// An alert, unlike `display notification`, stays until it is dismissed.
		return `osascript -e 'on run argv' -e 'display alert (item 1 of argv) message (item 2 of argv)' ` +
			`-e 'end run' "$(basename "$PWD")" "$HERDR_CRON_JOB_NAME"`
	case "windows":
		return ""
	}
	// No expiry (-t 0): the notification daemon keeps it until it is clicked. "--" ends the
	// options, so a name that starts with "-" (a bulleted list) is text, not an option.
	return `notify-send -t 0 -a herdr-cron -- "$(basename "$PWD")" "$HERDR_CRON_JOB_NAME"`
}

// formKind is the Kind toggle's position. kindPane is an agent job with agent.pane: the
// prompt goes to an agent already open in a Herdr pane instead of a new one.
type formKind int

const (
	kindShell formKind = iota
	kindPane
	kindAgent
)

func (f *jobForm) kind() formKind {
	switch {
	case !f.agent:
		return kindShell
	case f.toPane:
		return kindPane
	}
	return kindAgent
}

// toggleKind moves the Kind toggle by step (+1 or -1) through shell, pane (when the form
// has one) and agent. The default reminder is a shell command, so it leaves with the shell
// kind and comes back with it, unless the user has typed their own text.
func (f *jobForm) toggleKind(step int) {
	kinds := []formKind{kindShell, kindPane, kindAgent}
	if f.pane == "" {
		kinds = []formKind{kindShell, kindAgent}
	}
	i := 0
	for k, kind := range kinds {
		if kind == f.kind() {
			i = k
		}
	}
	next := kinds[(i+step+len(kinds))%len(kinds)]
	f.agent, f.toPane = next != kindShell, next == kindPane
	body := f.value(fieldBody)
	switch {
	case f.agent && body == f.reminder:
		f.inputs[fieldBody].SetValue("")
	case !f.agent && body == "":
		f.inputs[fieldBody].SetValue(f.reminder)
	}
	f.setBodyPlaceholder()
}

func (f *jobForm) setBodyPlaceholder() {
	if f.agent {
		f.inputs[fieldBody].setPlaceholder("empty: the name is the prompt")
	} else {
		f.inputs[fieldBody].setPlaceholder("shell command, run with /bin/sh -c")
	}
}

func (f *jobForm) init() tea.Cmd { return f.inputs[f.focus].Focus() }

// setFocus moves the cursor between fields; only one input is focused at a time.
func (f *jobForm) setFocus(to formField) tea.Cmd {
	f.inputs[f.focus].Blur()
	f.focus = (to + fieldCount) % fieldCount
	if f.focus == fieldKind {
		return nil
	}
	return f.inputs[f.focus].Focus()
}

// formResult is what one key press asks the Model to do.
type formResult int

const (
	formContinue formResult = iota
	formSubmit
	formCancel
)

func (f *jobForm) handleKey(msg tea.KeyPressMsg) (tea.Cmd, formResult) {
	// A multi-line field keeps ↑/↓ (between its rows) for itself, except that ↑ on its
	// first row and ↓ on its last leave it. enter always moves on; see areaInput.
	area, multiline := f.inputs[f.focus].(*areaInput)
	switch msg.String() {
	case "esc", "ctrl+c":
		return nil, formCancel
	case "ctrl+s":
		return nil, formSubmit
	case "tab":
		return f.setFocus(f.focus + 1), formContinue
	case "shift+tab":
		return f.setFocus(f.focus - 1), formContinue
	case "down":
		if !multiline || area.atLastRow() {
			return f.setFocus(f.focus + 1), formContinue
		}
	case "up":
		if !multiline || area.atFirstRow() {
			return f.setFocus(f.focus - 1), formContinue
		}
	case "enter":
		if f.focus == fieldCount-1 {
			return nil, formSubmit
		}
		return f.setFocus(f.focus + 1), formContinue
	}
	if f.focus == fieldKind {
		switch msg.String() {
		case "space", "right", "l":
			f.toggleKind(+1)
		case "left", "h":
			f.toggleKind(-1)
		}
		return nil, formContinue
	}
	return f.forward(msg), formContinue
}

// forward hands any other message (typing, paste, cursor blink) to the focused input.
func (f *jobForm) forward(msg tea.Msg) tea.Cmd {
	if f.focus == fieldKind {
		return nil
	}
	cmd := f.inputs[f.focus].update(msg)
	// Only an edit dismisses the error. The cursor blink arrives here too, twice a
	// second, and clearing on it hid every error before it could be read.
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		f.err = ""
	}
	return cmd
}

func (f *jobForm) value(field formField) string {
	return strings.TrimSpace(f.inputs[field].Value())
}

// edit validates the form and builds the config.Edit to write. For a new job its ID is
// only a base: config.AddJobWithFreeID makes it unique under the jobs.yaml lock. An edited
// job keeps its id.
func (f *jobForm) edit() (config.Edit, error) {
	body := f.value(fieldBody)
	if body == "" && f.agent {
		// The name is the text the user wrote down; for an agent it is the prompt too.
		body = f.value(fieldName)
	}
	if body == "" {
		if f.agent {
			return config.Edit{}, errors.New("name or prompt is required")
		}
		return config.Edit{}, errors.New("command is required")
	}
	if !f.agent && f.reminder != "" && body == f.reminder && f.value(fieldName) == "" {
		return config.Edit{}, errors.New("name is required: the reminder shows it")
	}
	expr := f.value(fieldSchedule)
	if expr == "" {
		return config.Edit{}, errors.New("schedule is required")
	}
	// An untouched schedule is not resolved again: a one-shot that already fired has an
	// instant in the past, and renaming the job must not require a new one.
	var stored *string
	if f.editID == "" || expr != f.orig.schedule {
		r, err := schedule.Resolve(expr, f.now(), time.Local)
		if err != nil {
			return config.Edit{}, err
		}
		if r.Invalid != nil {
			return config.Edit{}, r.Invalid
		}
		stored = &r.Stored
	}
	cwd := f.value(fieldCwd)
	// cwd is optional in jobs.yaml (the daemon's own); an edited job without one keeps it so.
	if cwd == "" && (f.editID == "" || f.orig.cwd != "") {
		return config.Edit{}, errors.New("cwd is required")
	}

	name := f.value(fieldName)
	if f.editID != "" {
		return f.changes(name, body, stored, cwd), nil
	}
	idSource := name
	if idSource == "" {
		idSource = body
	}
	e := config.Edit{ID: jobID(idSource), Schedule: stored, Cwd: &cwd}
	if name != "" {
		e.Name = &name
	}
	if f.agent {
		e.Prompt = &body
	} else {
		e.Command = &body
	}
	if pane := f.targetPane(); pane != "" {
		e.Pane = &pane
		// The pane's session: a pane job defaults to "current", which is the daemon's own.
		if f.session != "" {
			e.Session = &f.session
		}
	}
	return e, nil
}

// changes is the update for an edited job: only what differs from what the form opened
// with, so the fields the form does not show (env, retry, timezone, …) and the ones left
// alone stay exactly as written.
func (f *jobForm) changes(name, body string, schedule *string, cwd string) config.Edit {
	e := config.Edit{ID: f.editID, Schedule: schedule}
	if name != f.orig.name {
		e.Name = &name
	}
	if cwd != f.orig.cwd {
		e.Cwd = &cwd
	}
	if pane := f.targetPane(); pane != f.orig.pane {
		e.Pane = &pane
		if pane != "" && f.session != "" {
			e.Session = &f.session
		}
	}
	if f.agent != f.orig.agent || body != f.orig.body {
		if f.agent {
			e.Prompt = &body
		} else {
			e.Command = &body
		}
	}
	return e
}

// targetPane is what agent.pane should hold: the pane for a pane job, "" otherwise.
func (f *jobForm) targetPane() string {
	if f.kind() == kindPane {
		return f.pane
	}
	return ""
}

// schedulePreview is the line under the schedule field: what the typed expression means,
// so a schedule that would never fire is visible before it is written.
//
// The text is cut to w before it is styled: cutting a styled string would drop the
// trailing reset and bleed the colour into the rest of the frame.
func (f *jobForm) schedulePreview(w int) string {
	expr := f.value(fieldSchedule)
	if expr == "" {
		return styleDim.Render(truncate("once: +2h or an instant · repeat: 30m or cron", w))
	}
	if f.editID != "" && expr == f.orig.schedule {
		// Not resolved again on save, so a fired one-shot is not an error here either.
		return styleDim.Render(truncate("unchanged", w))
	}
	now := f.now()
	r, err := schedule.Resolve(expr, now, time.Local)
	switch {
	case err != nil:
		return styleBad.Render(truncate(err.Error(), w))
	case r.Invalid != nil:
		return styleBad.Render(truncate(r.Invalid.Error(), w))
	case r.Next.IsZero():
		return styleWarn.Render("never fires")
	}
	when := r.Next.Local().Format("Mon 02 Jan 15:04")
	in := humanDuration(r.Next.Sub(now))
	text := fmt.Sprintf("→ repeats; next %s (in %s)", when, in)
	if r.Form == schedule.FormAt {
		text = fmt.Sprintf("→ once, %s (in %s)", when, in)
	}
	return styleOK.Render(truncate(text, w))
}

// formFixedRows is every row of the form except the two growing fields, including the
// box's border: title, blank, kind, schedule, its preview, cwd, blank, error, buttons, hint.
const formFixedRows = 12

func (f *jobForm) view(width, height int) string {
	inputWidth := maxInt(10, width-formLabelWidth-4)
	// The growing fields share what is left of the terminal, so the form never runs off it.
	spare := maxInt(2, height-formFixedRows)
	f.name.setMaxRows(spare / 2)
	f.body.setMaxRows(spare - spare/2)
	label := func(field formField, text string) string {
		st := styleDim
		if f.focus == field {
			st = styleInfo
		}
		return st.Render(pad(text, formLabelWidth))
	}
	input := func(field formField) string {
		f.inputs[field].setWidth(inputWidth)
		return f.inputs[field].View()
	}
	// A field may be several rows tall; its label sits on the first.
	row := func(field formField, text string) string {
		return lipgloss.JoinHorizontal(lipgloss.Top, label(field, text), input(field))
	}
	radio := func(on bool, text string) string {
		if on {
			return styleOK.Render("● " + text)
		}
		return styleDim.Render("○ " + text)
	}
	kind := radio(f.kind() == kindShell, "shell") + "  "
	if f.pane != "" {
		kind += radio(f.kind() == kindPane, "pane "+f.pane) + "  "
	}
	kind += radio(f.kind() == kindAgent, "new agent")
	// The hint is dropped rather than wrapped when the box is too narrow for it.
	if hint := "   space/←→ to switch"; f.focus == fieldKind &&
		formLabelWidth+lipgloss.Width(kind)+lipgloss.Width(hint) <= width {
		kind += styleDim.Render(hint)
	}
	bodyLabel := "Command"
	if f.agent {
		bodyLabel = "Prompt"
	}

	title := "New job"
	if f.editID != "" {
		title = "Edit job " + f.editID
	}
	rows := []string{
		styleHeader.Render(truncate(title, width)), "",
		row(fieldName, "Name"),
		label(fieldKind, "Kind") + kind,
		row(fieldBody, bodyLabel),
		row(fieldSchedule, "Schedule"),
		pad("", formLabelWidth) + f.schedulePreview(inputWidth),
		row(fieldCwd, "Cwd"),
		"",
	}
	switch {
	case f.saving:
		rows = append(rows, styleInfo.Render("saving…"))
	case f.err != "":
		rows = append(rows, styleBad.Render(truncate("✗ "+f.err, width)))
	default:
		rows = append(rows, "")
	}
	rows = append(rows,
		lipgloss.JoinHorizontal(lipgloss.Top,
			styleButton.Render("save ctrl+s"), " ", styleButton.Render("cancel esc")),
		styleDim.Render(truncate("enter/tab next field · shift+enter, alt+enter or ctrl+j new line · ctrl+u clear to line start", width)))
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// humanDuration renders "2h", "1h30m", "3d 4h", "45m" — time.Duration's own "2h0m0s"
// is noise in a one-line preview.
func humanDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	if d < time.Minute {
		return "<1m"
	}
	days, d := d/(24*time.Hour), d%(24*time.Hour)
	hours, mins := d/time.Hour, (d%time.Hour)/time.Minute
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%dh%dm", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dm", mins)
}

// jobID derives a valid job id (^[a-z0-9][a-z0-9._-]{0,127}$) from free text. It is kept
// to 40 characters so the -N suffix config.AddJobWithFreeID may add always fits.
func jobID(text string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(text) {
		if b.Len() >= 40 {
			break
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	if id := strings.TrimRight(b.String(), "-"); id != "" {
		return id
	}
	return "job"
}

// defaultCwd is the directory the new-job form starts with: the herdr pane the user was
// in, not the TUI's own. A plugin pane runs in the plugin root, so its cwd is useless;
// herdr records the pane that had focus when this pane opened in HERDR_PLUGIN_CONTEXT_JSON.
// Run as a plain `herdr-cron` in a shell, the process cwd is the right answer.
// originPane is the Herdr pane that had focus when the TUI's pane opened, "" outside a
// plugin pane (docs/spec/06-tui.md §2.5).
func originPane(getenv func(string) string) string {
	var ctx struct {
		FocusedPaneID string `json:"focused_pane_id"`
	}
	if json.Unmarshal([]byte(getenv("HERDR_PLUGIN_CONTEXT_JSON")), &ctx) != nil {
		return ""
	}
	return ctx.FocusedPaneID
}

func defaultCwd(getenv func(string) string, getwd func() (string, error)) string {
	if raw := getenv("HERDR_PLUGIN_CONTEXT_JSON"); raw != "" {
		var ctx struct {
			FocusedPaneCwd string `json:"focused_pane_cwd"`
			WorkspaceCwd   string `json:"workspace_cwd"`
		}
		if json.Unmarshal([]byte(raw), &ctx) == nil {
			if ctx.FocusedPaneCwd != "" {
				return ctx.FocusedPaneCwd
			}
			if ctx.WorkspaceCwd != "" {
				return ctx.WorkspaceCwd
			}
		}
	}
	if wd, err := getwd(); err == nil && wd != "" && wd != getenv("HERDR_PLUGIN_ROOT") {
		return wd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}
