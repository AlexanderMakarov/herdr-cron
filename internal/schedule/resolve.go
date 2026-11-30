package schedule

import (
	"fmt"
	"time"
)

// Resolved is a user-typed schedule expression made ready for jobs.yaml.
type Resolved struct {
	// Stored is the text to write. For a one-shot it is the absolute RFC 3339 instant,
	// never the relative text: jobs.yaml is re-read on every reload, so a stored "+2h"
	// would re-anchor and never arrive.
	Stored string
	// Form is FormCron, FormEvery or FormAt.
	Form string
	// Next is the first fire time after now, ignoring jitter. Zero when Invalid is set.
	Next time.Time
	// Invalid is the full parser's verdict (a bad cron field, say). It is reported
	// separately rather than as Resolve's error so `job add` keeps surfacing it through
	// config.Apply as config_invalid, its stable error code; the TUI shows it inline.
	Invalid error
}

// Resolve parses expr the way `job add --schedule` and the TUI's new-job form both need:
// relative instants become absolute, and a one-shot already in the past is refused rather
// than written — it has no Occurrence left to fire, so it would sit in jobs.yaml as a job
// that never runs and never explains itself.
func Resolve(expr string, now time.Time, loc *time.Location) (Resolved, error) {
	if loc == nil {
		loc = time.Local
	}
	spec, form, err := ParseExpr(expr, now, loc)
	if err != nil {
		return Resolved{}, err
	}
	r := Resolved{Stored: expr, Form: form}
	if form == FormAt {
		at, err := time.Parse(time.RFC3339, spec.At)
		if err != nil {
			return Resolved{}, err
		}
		if !at.After(now) {
			return Resolved{}, fmt.Errorf(
				"scheduled instant %q has already passed (now %s); for a relative instant, use \"+2h\"",
				spec.At, now.In(loc).Format(time.RFC3339))
		}
		r.Stored = spec.At
	}
	// The full parser's verdict is data, not this function's error (see Resolved.Invalid).
	if s, perr := Parse(spec); perr != nil {
		r.Invalid = perr
	} else if next, ok := s.Next(now); ok {
		r.Next = next
	}
	return r, nil
}
