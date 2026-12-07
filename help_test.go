package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestHelpRegistryComplete(t *testing.T) {
	if spec := commandSpecs[""]; spec == nil || len(spec.Usage) == 0 || len(spec.Examples) == 0 {
		t.Fatal("root help specification is incomplete")
	}
	for _, command := range allCommandPaths() {
		spec := commandSpecs[command]
		if spec == nil {
			t.Fatalf("missing help specification for %q", command)
		}
		if spec.Summary == "" || len(spec.Usage) == 0 || len(spec.Examples) == 0 {
			t.Fatalf("incomplete help specification for %q", command)
		}
	}
}

func TestCommandHelpRoutes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{name: "serve", args: []string{"serve", "--help"}, want: []string{"fileshare serve", "--mode", "--root", "--addr"}},
		{name: "download", args: []string{"download", "-h"}, want: []string{"fileshare download", "share-download", "--ttl", "--max-total-size", "--root", "--base-url"}},
		{name: "upload", args: []string{"upload", "--help"}, want: []string{"fileshare upload", "share-upload", "--max-file-size", "--max-files", "--min-free"}},
		{name: "download list", args: []string{"download", "list", "--help"}, want: []string{"fileshare download", "list", "TOKEN", "STATE"}},
		{name: "download revoke", args: []string{"download", "revoke", "-h"}, want: []string{"revoke TOKEN", "retains all data"}},
		{name: "download purge", args: []string{"download", "purge-expired", "--help"}, want: []string{"--include-revoked", "--apply", "Dry run by default"}},
		{name: "upload list", args: []string{"upload", "list", "--help"}, want: []string{"fileshare upload", "list", "TOKEN", "STATE"}},
		{name: "upload path", args: []string{"upload", "path", "--help"}, want: []string{"path TOKEN", "absolute share directory"}},
		{name: "upload files", args: []string{"upload", "files", "-h"}, want: []string{"files TOKEN", "KIND", "PATH", "SIZE"}},
		{name: "upload revoke", args: []string{"upload", "revoke", "--help"}, want: []string{"revoke TOKEN", "retains all data"}},
		{name: "upload purge", args: []string{"upload", "purge-expired", "--help"}, want: []string{"--include-revoked", "--apply", "Dry run by default"}},
		{name: "list", args: []string{"list", "--help"}, want: []string{"fileshare list", "--mode", "--root"}},
		{name: "path", args: []string{"path", "-h"}, want: []string{"fileshare path", "TOKEN", "--mode"}},
		{name: "revoke", args: []string{"revoke", "--help"}, want: []string{"fileshare revoke", "TOKEN", "--mode"}},
		{name: "purge", args: []string{"purge-expired", "--help"}, want: []string{"fileshare purge-expired", "--apply", "--include-revoked"}},
		{name: "cleanup", args: []string{"cleanup", "-h"}, want: []string{"fileshare cleanup", "--root", "no --mode"}},
		{name: "version", args: []string{"version", "--help"}, want: []string{"Print the product version", "fileshare --version"}},
		{name: "version flag help", args: []string{"--version", "--help"}, want: []string{"Print the product version", "fileshare --version"}},
		{name: "help command", args: []string{"help", "--help"}, want: []string{"Show root or command-specific help", "fileshare help"}},
		{name: "nested help command", args: []string{"help", "upload", "files"}, want: []string{"fileshare upload", "files TOKEN", "KIND"}},
		{name: "leading globals", args: []string{"upload", "--root", "./data/uploads", "files", "--help"}, want: []string{"files TOKEN", "--root DIR"}},
		{name: "help after operand", args: []string{"path", "--mode", "upload", "$TOKEN", "--help"}, want: []string{"fileshare path", "TOKEN"}},
		{name: "creation help after operand", args: []string{"download", "./report.pdf", "--help"}, want: []string{"fileshare download", "FILE_OR_DIR"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := captureStdout(t, func() error { return run(tt.args) })
			if err != nil {
				t.Fatalf("run(%v): %v", tt.args, err)
			}
			if strings.Contains(output, "flag: help requested") {
				t.Fatalf("help leaked flag.ErrHelp text: %s", output)
			}
			for _, want := range tt.want {
				if !strings.Contains(output, want) {
					t.Fatalf("help missing %q: %s", want, output)
				}
			}
		})
	}
}

func TestExplicitCommandHelpUsesStdoutOnly(t *testing.T) {
	stdout, stderr, err := captureOutputStreams(t, func() error { return run([]string{"upload", "--help"}) })
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Fatalf("command help wrote to stderr: %s", stderr)
	}
	if !strings.Contains(stdout, "fileshare upload") {
		t.Fatalf("command help missing stdout content: %s", stdout)
	}
}

func TestHelpRejectsInvalidTopicsAndArity(t *testing.T) {
	for _, args := range [][]string{
		{"help", "unknown"},
		{"help", "upload", "unknown"},
		{"unknown", "--help"},
		{"--help", "extra"},
		{"-h", "extra"},
	} {
		if err := run(args); err == nil {
			t.Fatalf("run(%v) unexpectedly succeeded", args)
		}
	}
}

func TestHelpHasNoConfigurationSideEffects(t *testing.T) {
	root := filepath.Join(t.TempDir(), "not-created")
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("FILESHARE_UPLOAD_ROOT", root)
	t.Setenv("FILESHARE_UPLOAD_BASE_URL", "://invalid")
	for _, args := range [][]string{
		{"download", "--help"},
		{"upload", "--help"},
		{"upload", "list", "--help"},
		{"upload", "--root", root, "files", "--help"},
		{"list", "--help"},
		{"path", "--help"},
		{"revoke", "--help"},
		{"purge-expired", "--help"},
		{"cleanup", "--root", root, "--help"},
		{"serve", "--root", root, "--help"},
	} {
		if _, err := captureStdout(t, func() error { return run(args) }); err != nil {
			t.Fatalf("run(%v): %v", args, err)
		}
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("help created the configured root: %v", err)
	}
}

func TestHelpFlagScannerRespectsValuesAndTerminator(t *testing.T) {
	upload := newUploadFlagSet().fs
	if hasHelpFlag([]string{"--ttl", "--help"}, upload) {
		t.Fatal("--help used as a flag value was treated as help")
	}
	if hasHelpFlag([]string{"--", "--help"}, upload) {
		t.Fatal("--help after -- was treated as help")
	}
	if !hasHelpFlag([]string{"./report.pdf", "--help"}, upload) {
		t.Fatal("help after an operand was not detected")
	}
	if !hasHelpFlag([]string{"--ttl=1h", "--help"}, upload) {
		t.Fatal("help after an equals-form flag was not detected")
	}
	purge := newPurgeFlagSet().fs
	if !hasHelpFlag([]string{"--apply", "--help"}, purge) {
		t.Fatal("help after a boolean flag was not detected")
	}
}

func TestNestedHelpDoesNotHideUnknownFlags(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"upload", "--root", root, "purge-expired", "--bogus", "--help"},
		{"download", "--root", root, "purge-expired", "--bogus", "--help"},
		{"upload", "--root", root, "path", "--bogus", "--help"},
		{"purge-expired", "--bogus", "--help"},
	} {
		if err := run(args); err == nil {
			t.Fatalf("run(%v) unexpectedly succeeded", args)
		}
	}
}

func TestNestedListRejectsTrailingArguments(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"download", "--root", root, "list", "extra"},
		{"upload", "--root", root, "list", "extra"},
	} {
		if err := run(args); err == nil {
			t.Fatalf("run(%v) unexpectedly succeeded", args)
		}
	}
}

func TestCreationNoArgumentBehavior(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FILESHARE_UPLOAD_ROOT", root)
	t.Setenv("FILESHARE_UPLOAD_BASE_URL", "https://upload.example.test")
	output, err := captureStdout(t, func() error { return run([]string{"upload"}) })
	if err != nil {
		t.Fatalf("upload without arguments: %v", err)
	}
	if !strings.HasPrefix(output, "https://upload.example.test/u/") {
		t.Fatalf("upload without arguments did not create a share: %q", output)
	}
	t.Setenv("FILESHARE_DOWNLOAD_ROOT", t.TempDir())
	t.Setenv("FILESHARE_DOWNLOAD_BASE_URL", "https://download.example.test")
	if err := run([]string{"download"}); err == nil {
		t.Fatal("download without operands unexpectedly succeeded")
	}
}

func TestHelpFlagsAndDefaultsAreAccurate(t *testing.T) {
	for _, command := range allCommandPaths() {
		spec := commandSpecs[command]
		if spec.Flags == nil {
			continue
		}
		output, err := renderHelpText(command, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		spec.Flags().VisitAll(func(option *flag.Flag) {
			if !strings.Contains(output, "--"+option.Name) {
				t.Fatalf("%s help missing flag --%s", command, option.Name)
			}
			defaultText := option.DefValue
			if label, ok := spec.DefaultLabels[option.Name]; ok {
				defaultText = label
			}
			if defaultText != "" && !strings.Contains(output, "(default: "+defaultText+")") {
				t.Fatalf("%s help missing default %q for --%s", command, defaultText, option.Name)
			}
		})
	}
}

func TestHelpColorPolicy(t *testing.T) {
	unsetEnv(t, "NO_COLOR")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("FILESHARE_COLOR", "auto")
	plain, err := renderHelpText("upload", &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "\x1b[") {
		t.Fatal("auto color emitted ANSI for a buffer")
	}

	t.Setenv("FILESHARE_COLOR", "always")
	colored, err := renderHelpText("upload", &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(colored, "\x1b[") {
		t.Fatal("forced color did not emit ANSI")
	}
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	if stripped := ansi.ReplaceAllString(colored, ""); stripped != plain {
		t.Fatal("colored help differs from plain help after stripping ANSI")
	}

	for _, tc := range []struct {
		name  string
		key   string
		value string
	}{
		{name: "never", key: "FILESHARE_COLOR", value: "never"},
		{name: "no color", key: "NO_COLOR", value: ""},
		{name: "clicolor zero", key: "CLICOLOR", value: "0"},
		{name: "dumb term", key: "TERM", value: "dumb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unsetEnv(t, "NO_COLOR")
			t.Setenv("CLICOLOR", "")
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("FILESHARE_COLOR", "always")
			t.Setenv(tc.key, tc.value)
			output, err := renderHelpText("upload", &bytes.Buffer{})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(output, "\x1b[") {
				t.Fatalf("%s did not disable color", tc.name)
			}
		})
	}

	t.Setenv("FILESHARE_COLOR", "invalid")
	unsetEnv(t, "NO_COLOR")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")
	output, err := renderHelpText("upload", &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "\x1b[") {
		t.Fatal("invalid FILESHARE_COLOR did not fall back to auto")
	}
}

func TestTerminalDetectionRejectsNonTerminals(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	if isTerminalFile(reader) {
		t.Fatal("pipe was reported as a terminal")
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if isTerminalFile(null) {
		t.Fatal("/dev/null was reported as a terminal")
	}
}

func TestVersionOutputStaysPlainWithForcedColor(t *testing.T) {
	unsetEnv(t, "NO_COLOR")
	t.Setenv("FILESHARE_COLOR", "always")
	output, err := captureStdout(t, func() error { return run([]string{"version"}) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "\x1b[") {
		t.Fatalf("version output contains ANSI: %q", output)
	}
}

func TestCLIDocumentation(t *testing.T) {
	docs := renderCLIReference()
	man := renderManPage()
	if os.Getenv("UPDATE_CLI_DOC") == "1" {
		if err := os.MkdirAll("man", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("docs/cli.md", docs, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("man/fileshare.1", man, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	compareGeneratedFile(t, "docs/cli.md", docs)
	compareGeneratedFile(t, "man/fileshare.1", man)
}

func TestManPageStructure(t *testing.T) {
	man := string(renderManPage())
	for _, want := range []string{".TH FILESHARE 1", ".SH NAME", ".SH SYNOPSIS", ".SH DESCRIPTION", ".SH COMMANDS", ".SH OPTIONS", ".SH ENVIRONMENT", ".SH EXAMPLES", ".SH NOTES"} {
		if !strings.Contains(man, want) {
			t.Fatalf("man page missing %q", want)
		}
	}
	for _, command := range allCommandPaths() {
		if !strings.Contains(man, roffEscape(command)) {
			t.Fatalf("man page missing command %q", command)
		}
	}
	if strings.Contains(man, ".IP 2\n") || !strings.Contains(man, `.IP "" 2`) {
		t.Fatal("man page list formatting is invalid")
	}
}

func compareGeneratedFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date; run UPDATE_CLI_DOC=1 go test ./... -run TestCLIDocumentation", path)
	}
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	old, present := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if present {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}
