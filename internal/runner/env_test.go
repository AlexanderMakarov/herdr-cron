package runner

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/huketo/herdr-cron/internal/model"
)

func lastValue(env []string, key string) (string, bool) {
	val, found := "", false
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			val, found = v, true
		}
	}
	return val, found
}

// A shell job can name itself: the TUI's default reminder command prints
// $HERDR_CRON_JOB_NAME, so a job's text is typed once, in its name.
func TestJobEnvironNamesTheJob(t *testing.T) {
	named := &model.Resolved{ID: "try-caching", Name: "Try caching"}
	env := jobEnviron(named)
	if v, _ := lastValue(env, "HERDR_CRON_JOB_ID"); v != "try-caching" {
		t.Errorf("HERDR_CRON_JOB_ID = %q", v)
	}
	if v, _ := lastValue(env, "HERDR_CRON_JOB_NAME"); v != "Try caching" {
		t.Errorf("HERDR_CRON_JOB_NAME = %q", v)
	}

	// A job without a name is shown by its id everywhere else, so here too.
	if v, _ := lastValue(jobEnviron(&model.Resolved{ID: "nightly"}), "HERDR_CRON_JOB_NAME"); v != "nightly" {
		t.Errorf("unnamed HERDR_CRON_JOB_NAME = %q, want the id", v)
	}

	// The job's own env: is explicit and wins; os/exec keeps the last duplicate.
	own := &model.Resolved{ID: "x", Env: map[string]string{"HERDR_CRON_JOB_NAME": "mine"}}
	if v, _ := lastValue(jobEnviron(own), "HERDR_CRON_JOB_NAME"); v != "mine" {
		t.Errorf("env: override = %q, want mine", v)
	}
}

// End to end through a real shell, the way execute runs a job.
func TestShellJobSeesItsName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell")
	}
	cmd := exec.Command("/bin/sh", "-c", `printf '%s|%s' "$HERDR_CRON_JOB_ID" "$HERDR_CRON_JOB_NAME"`)
	cmd.Env = jobEnviron(&model.Resolved{ID: "a-b", Name: "Ask: \"why\" $HOME"})
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != `a-b|Ask: "why" $HOME` {
		t.Fatalf("job saw %q", got)
	}
}
