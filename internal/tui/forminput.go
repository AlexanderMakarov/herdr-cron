package tui

import (
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// formInput is what the new-job form needs from a text widget. Short fields (schedule, cwd)
// are a one-row textinput; free text (name, command or prompt) is a textarea that
// soft-wraps and grows with its content, so the whole text is always visible.
type formInput interface {
	Value() string
	SetValue(string)
	Focus() tea.Cmd
	Blur()
	View() string
	update(tea.Msg) tea.Cmd
	setWidth(int)
	setPlaceholder(string)
}

// lineInput is a one-row field.
type lineInput struct {
	textinput.Model
	width int
}

func newLineInput() *lineInput {
	in := textinput.New()
	in.Prompt = ""
	return &lineInput{Model: in}
}

func (l *lineInput) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	l.Model, cmd = l.Update(msg)
	return cmd
}

func (l *lineInput) setPlaceholder(s string) { l.Placeholder = s }

// setWidth works around a lazy visible window: a textinput moves the window only when the
// cursor leaves it, never when the width changes, so a value set before the first frame
// (at width 0) kept a window spanning all of it and wrapped the form. Emptying the field
// collapses the window; setting the value again rebuilds it around the cursor. The input is
// one cell narrower than its column because the cursor takes a cell past the end of the text.
func (l *lineInput) setWidth(w int) {
	if w == l.width {
		return
	}
	l.width = w
	pos, v := l.Position(), l.Value()
	l.SetWidth(w - 1)
	l.SetValue("")
	l.SetValue(v)
	l.SetCursor(pos)
}

// areaInput is a soft-wrapping field of 1..maxRows rows. With newlines off, enter is left
// to the form (it moves to the next field) and a pasted newline becomes a space.
type areaInput struct {
	textarea.Model
	newlines bool
}

func newAreaInput(maxRows int, newlines bool) *areaInput {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.DynamicHeight = true
	ta.MinHeight = 1
	ta.MaxHeight = maxRows
	ta.KeyMap.InsertNewline.SetEnabled(newlines)
	// The default styles highlight the cursor's row; in a form that reads as a selection.
	st := ta.Styles()
	st.Focused.CursorLine = lipgloss.NewStyle()
	st.Blurred.CursorLine = lipgloss.NewStyle()
	ta.SetStyles(st)
	return &areaInput{Model: ta, newlines: newlines}
}

func (a *areaInput) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	a.Model, cmd = a.Update(msg)
	return cmd
}

func (a *areaInput) setPlaceholder(s string) { a.Placeholder = s }

func (a *areaInput) setWidth(w int) {
	if w != a.Width() {
		a.SetWidth(w)
	}
}

// atFirstRow and atLastRow let ↑/↓ leave a multi-line field from its edges.
func (a *areaInput) atFirstRow() bool { return a.Line() == 0 }
func (a *areaInput) atLastRow() bool  { return a.Line() >= a.LineCount()-1 }
