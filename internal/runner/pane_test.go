//go:build !windows

package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/huketo/herdr-cron/internal/herdr"
	"github.com/huketo/herdr-cron/internal/model"
)

// paneHerdr is a herdr stand-in for the pane-target path. Each verb answers from files in
// dir (<verb>.out on stdout, <verb>.err on stderr, <verb>.exit), and every call's argv is
// appended to dir/calls, one line per call.
func paneHerdr(t *testing.T, replies map[string][3]string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	script := `#!/bin/sh
d='` + dir + `'
printf '%s\n' "$*" >> "$d/calls"
case "$*" in
  --version) echo "herdr 0.8.2"; exit 0 ;;
  *"status --json"*) v=status ;;
  *"agent get"*) v=get ;;
  *"agent prompt"*) v=prompt ;;
  *) v=other ;;
esac
[ -f "$d/$v.out" ] && cat "$d/$v.out"
[ -f "$d/$v.err" ] && cat "$d/$v.err" >&2
exit "$(cat "$d/$v.exit" 2>/dev/null || echo 0)"
`
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for verb, r := range replies {
		for i, ext := range []string{".out", ".err", ".exit"} {
			if r[i] != "" {
				if err := os.WriteFile(filepath.Join(dir, verb+ext), []byte(r[i]), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	saved := newHerdrClient
	newHerdrClient = func(session string) (*herdr.Client, error) {
		return herdr.NewAt(filepath.Join(dir, "herdr"), session), nil
	}
	t.Cleanup(func() { newHerdrClient = saved })
	return dir
}

const (
	statusRunning = `{"client":{"version":"0.8.2"},"server":{"status":"running","running":true,"version":"0.8.2","compatible":true}}`
	agentIdle     = `{"id":"cli:agent:get","result":{"type":"agent","agent":{"agent":"claude","agent_status":"idle","cwd":"/tmp","foreground_cwd":"/tmp","pane_id":"wF:p1"}}}`
	promptOK      = `{"id":"cli:agent:prompt","result":{"type":"agent","agent":{"agent":"claude","agent_status":"working","pane_id":"wF:p1"}}}`
)

func paneJob() *model.Resolved {
	return &model.Resolved{ID: "ping", Kind: model.KindAgent, Cwd: "/tmp", Payload: model.AgentPayload{
		AgentKind: "claude", Prompt: "draft the PR comment", Session: "current", Pane: "wF:p1",
	}}
}

func calls(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// The prompt is typed into the pane as written — no preamble, since someone is watching —
// and the run waits for delivery only. Nothing is created and nothing is closed.
func TestPanePromptIsDeliveredAsWritten(t *testing.T) {
	t.Setenv("HERDR_SESSION", "")
	dir := paneHerdr(t, map[string][3]string{
		"status": {statusRunning, "", ""},
		"get":    {agentIdle, "", ""},
		"prompt": {promptOK, "", ""},
	})
	var log bytes.Buffer
	out := executeAgent(context.Background(), paneJob(), "ping-1", &log)
	if out.status != model.StatusSuccess {
		t.Fatalf("status %s (%s): %s\n%s", out.status, out.reason, out.excerpt, log.String())
	}
	if out.herdr == nil || out.herdr.PaneID != "wF:p1" {
		t.Errorf("run coordinates = %+v", out.herdr)
	}
	got := calls(t, dir)
	want := []string{
		"--version",
		"status --json",
		"agent get wF:p1",
		"agent prompt wF:p1 draft the PR comment --wait --until working --timeout 30000",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("herdr calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPanePromptFailures(t *testing.T) {
	for _, c := range []struct {
		name    string
		replies map[string][3]string
		status  model.Status
		reason  string
	}{
		{"session down", map[string][3]string{
			"status": {`{"server":{"status":"not_running"}}`, "", ""},
		}, model.StatusFailure, "herdr_unavailable"},
		{"pane has no agent", map[string][3]string{
			"status": {statusRunning, "", ""},
			"get":    {"", `{"error":{"code":"agent_not_found","message":"agent target wF:p1 not found"}}`, "1"},
		}, model.StatusFailure, "agent_vanished"},
		{"pane id reused by another project", map[string][3]string{
			"status": {statusRunning, "", ""},
			"get":    {`{"id":"cli:agent:get","result":{"type":"agent","agent":{"agent":"claude","agent_status":"idle","cwd":"/opt/other","foreground_cwd":"/opt/other","pane_id":"wF:p1"}}}`, "", ""},
		}, model.StatusFailure, "pane_lost"},
		{"agent waiting on a dialog", map[string][3]string{
			"status": {statusRunning, "", ""},
			"get":    {agentIdle, "", ""},
			"prompt": {"", `{"error":{"code":"agent_blocked","message":"blocked"}}`, "1"},
		}, model.StatusBlocked, "agent_blocked"},
		{"prompt changed nothing", map[string][3]string{
			"status": {statusRunning, "", ""},
			"get":    {agentIdle, "", ""},
			"prompt": {"", `{"error":{"code":"agent_prompt_stalled","message":"stalled"}}`, "1"},
		}, model.StatusFailure, "agent_prompt_stalled"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := paneHerdr(t, c.replies)
			var log bytes.Buffer
			out := executeAgent(context.Background(), paneJob(), "ping-1", &log)
			if out.status != c.status || out.reason != c.reason {
				t.Fatalf("got %s/%s, want %s/%s\n%s", out.status, out.reason, c.status, c.reason, log.String())
			}
			for _, call := range calls(t, dir) {
				if c.reason == "pane_lost" && strings.HasPrefix(call, "agent prompt") {
					t.Errorf("prompted an agent outside the job's cwd: %q", call)
				}
				// A human's session is never started, and their pane never closed.
				if strings.HasPrefix(call, "server") || strings.Contains(call, "pane close") {
					t.Errorf("unexpected herdr call %q", call)
				}
			}
		})
	}
}

// The agent's launch directory may differ from its live one (an agent started after a cd):
// either matching the job's cwd identifies the pane.
func TestPanePromptAcceptsTheForegroundCwd(t *testing.T) {
	t.Setenv("HERDR_SESSION", "")
	paneHerdr(t, map[string][3]string{
		"status": {statusRunning, "", ""},
		"get":    {`{"id":"cli:agent:get","result":{"type":"agent","agent":{"agent":"claude","agent_status":"idle","cwd":"/home/u","foreground_cwd":"/tmp/","pane_id":"wF:p1"}}}`, "", ""},
		"prompt": {promptOK, "", ""},
	})
	var log bytes.Buffer
	if out := executeAgent(context.Background(), paneJob(), "ping-1", &log); out.status != model.StatusSuccess {
		t.Fatalf("status %s (%s): %s\n%s", out.status, out.reason, out.excerpt, log.String())
	}
}
