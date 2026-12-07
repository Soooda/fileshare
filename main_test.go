package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestVersionCommands(t *testing.T) {
	for _, command := range []string{"version", "--version"} {
		output, err := captureStdout(t, func() error { return run([]string{command}) })
		if err != nil {
			t.Fatalf("run(%q): %v", command, err)
		}
		if want := "fileshare " + productVersion + "\n"; output != want {
			t.Fatalf("run(%q) output = %q, want %q", command, output, want)
		}
	}
}

func TestVersionCommandsRejectExtraArguments(t *testing.T) {
	for _, command := range []string{"version", "--version"} {
		if err := run([]string{command, "extra"}); err == nil {
			t.Fatalf("run(%q, extra) unexpectedly succeeded", command)
		}
	}
}

func TestRootHelpStreams(t *testing.T) {
	stdout, stderr, err := captureOutputStreams(t, func() error { return run(nil) })
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Fatalf("no-argument help wrote to stdout: %s", stdout)
	}
	if !strings.Contains(stderr, "fileshare serve") || !strings.Contains(stderr, "fileshare version") {
		t.Fatalf("no-argument help missing commands: %s", stderr)
	}
	for _, command := range []string{"help", "--help", "-h", "-help"} {
		stdout, stderr, err := captureOutputStreams(t, func() error { return run([]string{command}) })
		if err != nil {
			t.Fatalf("run(%q): %v", command, err)
		}
		if stderr != "" {
			t.Fatalf("run(%q) wrote explicit help to stderr: %s", command, stderr)
		}
		if !strings.Contains(stdout, "fileshare serve") || !strings.Contains(stdout, "fileshare help") {
			t.Fatalf("run(%q) output missing commands: %s", command, stdout)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run([]string{"unknown"}); err == nil || !strings.Contains(err.Error(), `unknown command "unknown"`) {
		t.Fatalf("unexpected unknown-command error: %v", err)
	}
}

func captureOutputStreams(t *testing.T, fn func() error) (string, string, error) {
	t.Helper()
	stdoutFile, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	stderrFile, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatal(err)
	}
	oldStdout, oldStderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutFile, stderrFile
	err = fn()
	os.Stdout, os.Stderr = oldStdout, oldStderr
	if _, seekErr := stdoutFile.Seek(0, io.SeekStart); seekErr != nil {
		t.Fatal(seekErr)
	}
	if _, seekErr := stderrFile.Seek(0, io.SeekStart); seekErr != nil {
		t.Fatal(seekErr)
	}
	stdout, stdoutErr := io.ReadAll(stdoutFile)
	stderr, stderrErr := io.ReadAll(stderrFile)
	_ = stdoutFile.Close()
	_ = stderrFile.Close()
	if err != nil {
		return "", "", err
	}
	if stdoutErr != nil {
		return "", "", stdoutErr
	}
	return string(stdout), string(stderr), stderrErr
}
