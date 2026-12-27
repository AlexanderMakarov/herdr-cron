package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/huketo/herdr-cron/internal/model"
)

const authored = `version: 1

# 스케줄러가 읽는 파일. 손으로 편집해도 된다.
defaults:
  timezone: Asia/Seoul

jobs:
  # 평일 새벽 의존성 점검
  - id: nightly-deps
    name: Nightly dependency audit
    schedule:
      cron: "17 3 * * 1-5"   # :17, not :00 — jitter is separate
    kind: shell
    shell:
      command: "true"
`

// jobs.yaml is meant to be committed and reviewed, so a write must not eat the comments
// (docs/spec/04-storage.md §3).
func TestApplyPreservesComments(t *testing.T) {
	p := write(t, authored)
	name := "renamed"
	if _, issues, err := Apply(p, UpdateJob(Edit{ID: "nightly-deps", Name: &name})); err != nil || len(issues) > 0 {
		t.Fatalf("apply failed: %v %v", err, issues)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	body := string(got)
	for _, want := range []string{
		"# 스케줄러가 읽는 파일. 손으로 편집해도 된다.",
		"# 평일 새벽 의존성 점검",
		"# :17, not :00",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("comment %q was lost:\n%s", want, body)
		}
	}
	if !strings.Contains(body, "name: renamed") {
		t.Errorf("the edit did not land:\n%s", body)
	}
}

// An edit that would produce an invalid file must leave the original untouched.
func TestApplyRejectsInvalidResultWithoutWriting(t *testing.T) {
	p := write(t, authored)
	before, _ := os.ReadFile(p)

	bad := "not a cron expression at all"
	_, issues, err := Apply(p, UpdateJob(Edit{ID: "nightly-deps", Schedule: &bad}))
	if err == nil && len(issues) == 0 {
		t.Fatal("expected the invalid schedule to be rejected")
	}
	after, _ := os.ReadFile(p)
	if string(before) != string(after) {
		t.Fatalf("the file was modified despite the failure:\n%s", after)
	}
}

func TestAddRejectsDuplicateAndUpdateRejectsMissing(t *testing.T) {
	p := write(t, authored)
	sched := "1h"
	cmd := "true"
	if _, _, err := Apply(p, AddJob(Edit{ID: "nightly-deps", Schedule: &sched, Command: &cmd})); err == nil {
		t.Error("adding a duplicate id must fail")
	}
	if _, _, err := Apply(p, UpdateJob(Edit{ID: "ghost", Schedule: &sched})); err == nil {
		t.Error("updating a missing id must fail")
	}
}

// One --schedule flag, disambiguated by shape (docs/spec/05-cli.md §3.1).
func TestScheduleFormDisambiguation(t *testing.T) {
	for _, tc := range []struct{ in, form string }{
		{"@daily", "cron"},
		{"17 3 * * 1-5", "cron"},
		{"30m", "every"},
		{"2026-12-24T18:00:00+09:00", "at"},
		{"+2h", "at"},
	} {
		form, _, err := scheduleForm(tc.in, time.Local)
		if err != nil {
			t.Errorf("%q: %v", tc.in, err)
			continue
		}
		if form != tc.form {
			t.Errorf("%q resolved to %q, want %q", tc.in, form, tc.form)
		}
	}
	if _, _, err := scheduleForm("nonsense", time.Local); err == nil {
		t.Error("an unparseable expression must be rejected")
	}
}

// A relative one-shot is stored as the instant it resolved to. Storing "+2h" would re-anchor
// on every reload of jobs.yaml and therefore never arrive.
func TestRelativeOneShotIsStoredAbsolute(t *testing.T) {
	form, value, err := scheduleForm("+90m", time.Local)
	if err != nil {
		t.Fatalf("scheduleForm: %v", err)
	}
	if form != "at" {
		t.Fatalf("form is %q, want at", form)
	}
	got, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("stored value %q is not an RFC 3339 instant: %v", value, err)
	}
	if d := time.Until(got); d < 89*time.Minute || d > 91*time.Minute {
		t.Errorf("stored instant is %s away, want about 90m", d.Round(time.Second))
	}
}

// Switching kind must remove the other kind's payload, or validation would reject the
// result (docs/spec/03-job-model.md §1.2).
func TestSwitchingKindDropsTheOtherPayload(t *testing.T) {
	p := write(t, authored)
	prompt := "Audit the dependencies and stop."
	if _, issues, err := Apply(p, UpdateJob(Edit{ID: "nightly-deps", Prompt: &prompt})); err != nil || len(issues) > 0 {
		t.Fatalf("apply failed: %v %v", err, issues)
	}
	body, _ := os.ReadFile(p)
	if strings.Contains(string(body), "shell:") {
		t.Errorf("the shell payload survived a switch to kind: agent:\n%s", body)
	}
	loaded, errs := Load(p)
	if len(errs) > 0 {
		t.Fatalf("result does not validate: %v", errs)
	}
	j, _ := loaded.Job("nightly-deps")
	if j.Kind != "agent" {
		t.Errorf("kind = %q, want agent", j.Kind)
	}
}

// The first job written to a fresh jobs.yaml must not leave the whole file on one line:
// the seed document is `jobs: []`, and yaml.v3 would keep its flow style.
func TestAddJobToAFreshFileWritesBlockStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.yaml")
	cmd, cwd := "true", t.TempDir()
	expr := "30m"
	for _, id := range []string{"first", "second"} {
		_, issues, err := Apply(path, AddJob(Edit{ID: id, Command: &cmd, Cwd: &cwd, Schedule: &expr}))
		if err != nil || len(issues) > 0 {
			t.Fatalf("add %s: %v %v", id, err, issues)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Contains(text, "jobs: [") || !strings.Contains(text, "\n  - id: first\n") ||
		!strings.Contains(text, "\n  - id: second\n") {
		t.Fatalf("jobs.yaml is not block style:\n%s", text)
	}
}

func TestAddJobWithFreeIDSuffixesATakenID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.yaml")
	cmd, cwd, expr := "true", t.TempDir(), "30m"
	var got []string
	for range 3 {
		e := Edit{ID: "backup", Command: &cmd, Cwd: &cwd, Schedule: &expr}
		if _, issues, err := Apply(path, AddJobWithFreeID(&e)); err != nil || len(issues) > 0 {
			t.Fatalf("add: %v %v", err, issues)
		}
		got = append(got, e.ID)
	}
	if strings.Join(got, ",") != "backup,backup-2,backup-3" {
		t.Fatalf("ids = %v, want backup, backup-2, backup-3", got)
	}
}

// A pane move can change the session without changing the prompt; clearing the pane drops
// the pane's session, so the job's new agents go back to herdr-cron's own; a shell job
// never grows an agent map.
func TestPaneEditsCarryTheirSession(t *testing.T) {
	p := write(t, `version: 1
jobs:
  - id: ask
    schedule: { cron: "0 9 * * *" }
    kind: agent
    agent: { prompt: hello }
    cwd: '`+t.TempDir()+`'
  - id: sh
    schedule: { cron: "0 9 * * *" }
    kind: shell
    shell: { command: "true" }
`)
	apply := func(e Edit) {
		t.Helper()
		if _, issues, err := Apply(p, UpdateJob(e)); err != nil || len(issues) > 0 {
			t.Fatalf("apply %s: %v %v", e.ID, err, issues)
		}
	}
	agent := func() model.AgentPayload {
		t.Helper()
		loaded, _ := Load(p)
		j, _ := loaded.Job("ask")
		ap, ok := j.Payload.(model.AgentPayload)
		if !ok {
			t.Fatalf("ask payload = %#v", j.Payload)
		}
		return ap
	}
	pane, session, clear := " wF:p1 ", "work", ""
	apply(Edit{ID: "ask", Pane: &pane, Session: &session})
	if a := agent(); a.Pane != "wF:p1" || a.Session != "work" {
		t.Fatalf("pane %q, session %q", a.Pane, a.Session)
	}
	apply(Edit{ID: "ask", Pane: &clear})
	if a := agent(); a.Pane != "" || a.Session != "herdr-cron" {
		t.Fatalf("after clearing: pane %q, session %q", a.Pane, a.Session)
	}
	apply(Edit{ID: "sh", Pane: &clear, Session: &session})
}

// `job update` with only agent flags used to drop agent_kind and no_op_marker and still
// report success: they were written only along with a new prompt.
func TestAgentFieldsAreWrittenWithoutANewPrompt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "jobs.yaml")
	if _, issues, err := Apply(path, AddJob(Edit{
		ID: "a", Schedule: new("0 9 * * *"), Prompt: new("check CI"),
	})); err != nil || len(issues) > 0 {
		t.Fatalf("add: %v %v", err, issues)
	}
	loaded, issues, err := Apply(path, UpdateJob(Edit{
		ID: "a", AgentKind: new("codex"), NoOpMarker: new("NOTHING_TO_DO"), Session: new("default"),
	}))
	if err != nil || len(issues) > 0 {
		t.Fatalf("update: %v %v", err, issues)
	}
	j, _ := loaded.Job("a")
	p, ok := j.Payload.(model.AgentPayload)
	if !ok {
		t.Fatalf("payload is %T, want an agent payload", j.Payload)
	}
	if p.AgentKind != "codex" || p.NoOpMarker != "NOTHING_TO_DO" || p.Session != "default" || p.Prompt != "check CI" {
		t.Errorf("payload = %+v", p)
	}
}

func TestAgentFieldsAreRefusedForAShellJob(t *testing.T) {
	t.Parallel()
	for name, e := range map[string]Edit{
		"agent kind":   {AgentKind: new("codex")},
		"no-op marker": {NoOpMarker: new("NOTHING_TO_DO")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "jobs.yaml")
			if _, issues, err := Apply(path, AddJob(Edit{
				ID: "s", Schedule: new("0 9 * * *"), Command: new("true"),
			})); err != nil || len(issues) > 0 {
				t.Fatalf("add: %v %v", err, issues)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			e.ID = "s"
			if _, _, err := Apply(path, UpdateJob(e)); err == nil {
				t.Error("update succeeded, want an error")
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Errorf("jobs.yaml changed:\n%s", after)
			}
		})
	}
}
