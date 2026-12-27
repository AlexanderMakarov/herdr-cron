package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/huketo/herdr-cron/internal/model"
)

// The detail pane names the agent a job targets on a line of its own, above the prompt.
func TestDetailShowsTheTargetAgent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		payload      model.AgentPayload
		want, absent []string
	}{
		"new agent": {
			payload: model.AgentPayload{AgentKind: "codex", Session: "default", NoOpMarker: "ALL_GOOD", Prompt: "check"},
			want:    []string{"kind         agent", "agent        codex", "session      default", "no-op marker ALL_GOOD"},
		},
		"no marker": {
			payload: model.AgentPayload{AgentKind: "claude", Session: "herdr-cron", Prompt: "check"},
			want:    []string{"agent        claude"},
			absent:  []string{"no-op marker"},
		},
		"pane": {
			payload: model.AgentPayload{AgentKind: "claude", Session: "current", Pane: "w3:p2", NoOpMarker: "ALL_GOOD", Prompt: "check"},
			want:    []string{"agent        already open in pane w3:p2", "session      current"},
			absent:  []string{"claude", "no-op marker"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ansi.Strip(detailText(JobView{Job: &model.Resolved{ID: "a", Kind: "agent", Payload: tc.payload}}))
			head, _, _ := strings.Cut(got, "\nprompt\n")
			for _, w := range tc.want {
				if !strings.Contains(head, w+"\n") {
					t.Errorf("no line %q above the prompt in:\n%s", w, got)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(got, a) {
					t.Errorf("%q should not be shown in:\n%s", a, got)
				}
			}
		})
	}
}
