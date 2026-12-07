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

func TestHelpIncludesVersionCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}} {
		output, err := captureStderr(t, func() error { return run(args) })
		if err != nil {
			t.Fatalf("run(%v): %v", args, err)
		}
		for _, want := range []string{"cleanup|version", "fileshare --version"} {
			if !strings.Contains(output, want) {
				t.Fatalf("help output missing %q: %s", want, output)
			}
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	if err := run([]string{"unknown"}); err == nil || !strings.Contains(err.Error(), `unknown command "unknown"`) {
		t.Fatalf("unexpected unknown-command error: %v", err)
	}
}

func captureStderr(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStderr := os.Stderr
	os.Stderr = writer
	err = fn()
	os.Stderr = oldStderr
	_ = writer.Close()
	if err != nil {
		_ = reader.Close()
		return "", err
	}
	output, readErr := io.ReadAll(reader)
	_ = reader.Close()
	return string(output), readErr
}
