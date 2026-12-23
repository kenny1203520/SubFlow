package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"subflow/internal/upgrade"
)

// One-shot commands must leave the data directory startable. This drives the
// real binary because the failure depends on PocketBase's command lifecycle.
func TestCommandsLeaveDataDirectoryStartable(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the server binary")
	}
	binary := filepath.Join(t.TempDir(), "subflow")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	data := filepath.Join(t.TempDir(), "data")
	run := func(args ...string) (string, error) {
		command := exec.Command(binary, append(args, "--dir", data)...)
		command.Env = append(os.Environ(), "SUBFLOW_SETTINGS_ENCRYPTION_KEY=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
		output, err := command.CombinedOutput()
		return string(output), err
	}
	manager, err := upgrade.New(data)
	if err != nil {
		t.Fatal(err)
	}
	upsert := []string{"superuser", "upsert", "test@example.test", "TestPassword123456"}

	for _, step := range []struct {
		name  string
		args  []string
		fails bool
	}{
		{"unknown command on a new directory", []string{"nosuchcommand"}, true},
		{"rejected command on a new directory", []string{"superuser", "upsert", "not-an-email", "short"}, true},
		{"first upsert", upsert, false},
		{"second upsert", upsert, false},
		{"rejected command on a ready directory", []string{"superuser", "upsert", "not-an-email", "short"}, true},
		{"upsert after a rejected command", upsert, false},
	} {
		output, err := run(step.args...)
		if (err != nil) != step.fails {
			t.Fatalf("%s: error = %v\n%s", step.name, err, output)
		}
		if strings.Contains(output, "upgrade stopped") || strings.Contains(output, "upgrade_finalize_failed") {
			t.Fatalf("%s: upgrade failed\n%s", step.name, output)
		}
		state, err := manager.ReadState()
		if err != nil {
			t.Fatal(err)
		}
		if state.State == upgrade.StatusFailed || (state.State != "" && !state.Ready) {
			t.Fatalf("%s: state = %q ready = %v problem = %q", step.name, state.State, state.Ready, state.ProblemCode)
		}
	}

	// An audit event that cannot be imported still fails closed: the command
	// reports it and the failure is itself audited.
	log := filepath.Join(manager.Dir, "events.jsonl")
	file, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString(`{"id":"0123456789abcdef","action":"upgrade.test","outcome":"unsupported-outcome-too-long-for-the-schema","createdAt":"2026-01-01T00:00:00Z"}` + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	output, err := run(upsert...)
	if err == nil || !strings.Contains(output, "durable upgrade event import failed (action=upgrade.test): ") {
		t.Fatalf("unimportable audit event: error = %v\n%s", err, output)
	}
	state, err := manager.ReadState()
	if err != nil {
		t.Fatal(err)
	}
	if state.State != upgrade.StatusFailed || state.ProblemCode != "audit_unavailable" {
		t.Fatalf("state = %q problem = %q", state.State, state.ProblemCode)
	}
	events, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(events), `"action":"upgrade.failed","outcome":"failure"`) {
		t.Fatalf("failure was not audited:\n%s", events)
	}
}
