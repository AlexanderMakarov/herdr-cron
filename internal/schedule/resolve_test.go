package schedule

import (
	"strings"
	"testing"
	"time"
)

func TestResolve(t *testing.T) {
	loc := time.FixedZone("T", 4*3600)
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, loc)

	t.Run("a relative instant is stored absolute", func(t *testing.T) {
		r, err := Resolve("+2h", now, loc)
		if err != nil {
			t.Fatal(err)
		}
		if r.Form != FormAt || r.Stored != "2026-11-30T11:00:00+04:00" {
			t.Fatalf("got %+v, want the absolute instant two hours out", r)
		}
		if !r.Next.Equal(now.Add(2 * time.Hour)) {
			t.Fatalf("Next = %s", r.Next)
		}
	})

	t.Run("a past instant is refused", func(t *testing.T) {
		_, err := Resolve("2026-11-30T08:00:00+04:00", now, loc)
		if err == nil || !strings.Contains(err.Error(), "already passed") {
			t.Fatalf("err = %v, want already passed", err)
		}
	})

	t.Run("an interval is stored as typed", func(t *testing.T) {
		r, err := Resolve("30m", now, loc)
		if err != nil || r.Form != FormEvery || r.Stored != "30m" || !r.Next.After(now) {
			t.Fatalf("got %+v, %v", r, err)
		}
	})

	// A bad cron field is not Resolve's error: `job add` must keep reporting it as
	// config_invalid through config.Apply, so it travels in Invalid instead.
	t.Run("a bad cron field is reported, not returned", func(t *testing.T) {
		r, err := Resolve("61 * * * *", now, loc)
		if err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if r.Invalid == nil || !r.Next.IsZero() {
			t.Fatalf("got %+v, want Invalid set and no Next", r)
		}
	})
}
