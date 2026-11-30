//go:build !windows

package herdr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fakeHerdr writes a herdr stand-in that records its argv and prints reply.
func fakeHerdr(t *testing.T, reply string, exit int) (bin, argvFile string) {
	t.Helper()
	dir := t.TempDir()
	argvFile = filepath.Join(dir, "argv")
	bin = filepath.Join(dir, "herdr")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argvFile + "'\nprintf '%s\\n' '" + reply + "'\nexit " +
		strconv.Itoa(exit) + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argvFile
}

func TestOpenPluginPaneSendsTheDocumentedRequest(t *testing.T) {
	bin, argvFile := fakeHerdr(t, `{"id":"cli:plugin","result":{"type":"plugin_pane_opened"}}`, 0)
	c := &Client{bin: bin}
	if err := c.OpenPluginPane(context.Background(), "huketo.herdr-cron", "tui", "split", "right"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(argvFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "plugin pane open --plugin huketo.herdr-cron --entrypoint tui --placement split --focus --direction right"
	if strings.Join(strings.Fields(string(got)), " ") != want {
		t.Fatalf("argv = %q, want %q", got, want)
	}
}

// open-tui maps a refusal onto herdr_error, and no server or no binary onto herdr_unavailable.
func TestOpenPluginPaneErrorKinds(t *testing.T) {
	bin, _ := fakeHerdr(t,
		`{"id":"cli:plugin","error":{"code":"plugin_pane_not_found","message":"plugin pane not found"}}`, 1)
	err := (&Client{bin: bin}).OpenPluginPane(context.Background(), "x", "tui", "split", "")
	if Code(err) != "plugin_pane_not_found" || errors.Is(err, ErrUnavailable) {
		t.Fatalf("a refusal = %v, want Herdr's error body, not unavailable", err)
	}

	bin, _ = fakeHerdr(t,
		`{"id":"cli:plugin","error":{"code":"server_not_running","message":"no herdr server is running"}}`, 1)
	err = (&Client{bin: bin}).OpenPluginPane(context.Background(), "x", "tui", "split", "")
	if !errors.Is(err, ErrUnavailable) || Code(err) != "server_not_running" {
		t.Fatalf("no server = %v, want ErrUnavailable that keeps Herdr's code", err)
	}

	missing := filepath.Join(t.TempDir(), "no-herdr")
	err = (&Client{bin: missing}).OpenPluginPane(context.Background(), "x", "tui", "split", "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a missing binary = %v, want ErrUnavailable", err)
	}
}
