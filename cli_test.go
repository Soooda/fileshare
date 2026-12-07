package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultDataRootUsesXDGDataHome(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", xdg)

	got, err := defaultDataRoot("download")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(xdg, "fileshare", "downloads")
	if got != want {
		t.Fatalf("defaultDataRoot() = %q, want %q", got, want)
	}
}

func TestDefaultDataRootFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")

	got, err := defaultDataRoot("upload")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".local", "share", "fileshare", "uploads")
	if got != want {
		t.Fatalf("defaultDataRoot() = %q, want %q", got, want)
	}
}

func TestDefaultDataRootIgnoresRelativeXDGDataHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "relative/path")

	got, err := defaultDataRoot("download")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".local", "share", "fileshare", "downloads")
	if got != want {
		t.Fatalf("defaultDataRoot() = %q, want %q", got, want)
	}
}

func TestResolveRootUsesModeSpecificEnvironment(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("FILESHARE_DOWNLOAD_ROOT", "/tmp/download-root")
	t.Setenv("FILESHARE_UPLOAD_ROOT", "/tmp/upload-root")

	for mode, want := range map[string]string{
		"download": "/tmp/download-root",
		"upload":   "/tmp/upload-root",
	} {
		got, err := resolveRoot(mode)
		if err != nil {
			t.Fatalf("resolveRoot(%q): %v", mode, err)
		}
		if got != want {
			t.Fatalf("resolveRoot(%q) = %q, want %q", mode, got, want)
		}
	}
}

func TestResolveBaseURLUsesModeSpecificEnvironment(t *testing.T) {
	t.Setenv("FILESHARE_DOWNLOAD_BASE_URL", "https://download.example.test/")
	t.Setenv("FILESHARE_UPLOAD_BASE_URL", "https://upload.example.test")

	for mode, want := range map[string]string{
		"download": "https://download.example.test",
		"upload":   "https://upload.example.test",
	} {
		got, err := resolveBaseURL(mode)
		if err != nil {
			t.Fatalf("resolveBaseURL(%q): %v", mode, err)
		}
		if got != want {
			t.Fatalf("resolveBaseURL(%q) = %q, want %q", mode, got, want)
		}
	}
}

func TestResolveBaseURLUsesPortableDefault(t *testing.T) {
	t.Setenv("FILESHARE_DOWNLOAD_BASE_URL", "")
	got, err := resolveBaseURL("download")
	if err != nil {
		t.Fatal(err)
	}
	if got != defaultBaseURL {
		t.Fatalf("resolveBaseURL() = %q, want %q", got, defaultBaseURL)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "https trailing slash", input: "https://example.test/", want: "https://example.test"},
		{name: "http localhost", input: "http://localhost:8080", want: "http://localhost:8080"},
		{name: "root path", input: "https://example.test/", want: "https://example.test"},
		{name: "relative", input: "example.test", wantErr: true},
		{name: "missing host", input: "https:///path", wantErr: true},
		{name: "wrong scheme", input: "ftp://example.test", wantErr: true},
		{name: "query", input: "https://example.test/?x=1", wantErr: true},
		{name: "bare query delimiter", input: "https://example.test/?", wantErr: true},
		{name: "fragment", input: "https://example.test/#x", wantErr: true},
		{name: "path", input: "https://example.test/files", wantErr: true},
		{name: "credentials", input: "https://user:pass@example.test", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeBaseURL(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("normalizeBaseURL(%q) unexpectedly succeeded with %q", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeBaseURL(%q): %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("normalizeBaseURL(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseGlobalOptionsFlagsOverrideEnvironment(t *testing.T) {
	t.Setenv("FILESHARE_DOWNLOAD_ROOT", "/environment/root")
	t.Setenv("FILESHARE_DOWNLOAD_BASE_URL", "://invalid")
	opts, err := parseGlobalOptions([]string{
		"--root", "/flag/root",
		"--base-url", "https://flag.example.test/",
		"--ttl", "1h",
		"file.txt",
	}, "download")
	if err != nil {
		t.Fatal(err)
	}
	if opts.root != "/flag/root" {
		t.Fatalf("root = %q, want flag value", opts.root)
	}
	if opts.baseURL != "https://flag.example.test" {
		t.Fatalf("baseURL = %q, want normalized flag value", opts.baseURL)
	}
	if want := []string{"--ttl", "1h", "file.txt"}; !reflect.DeepEqual(opts.rest, want) {
		t.Fatalf("rest = %#v, want %#v", opts.rest, want)
	}
}

func TestParseGlobalOptionsUsesEnvironment(t *testing.T) {
	t.Setenv("FILESHARE_UPLOAD_ROOT", "/environment/uploads")
	t.Setenv("FILESHARE_UPLOAD_BASE_URL", "https://upload.example.test/")
	opts, err := parseGlobalOptions([]string{"--ttl", "1h"}, "upload")
	if err != nil {
		t.Fatal(err)
	}
	if opts.root != "/environment/uploads" {
		t.Fatalf("root = %q, want environment value", opts.root)
	}
	if opts.baseURL != "" {
		t.Fatalf("baseURL = %q before creation resolution, want empty", opts.baseURL)
	}
	if err := opts.ensureBaseURL("upload"); err != nil {
		t.Fatal(err)
	}
	if opts.baseURL != "https://upload.example.test" {
		t.Fatalf("baseURL = %q, want normalized environment value", opts.baseURL)
	}
	if want := []string{"--ttl", "1h"}; !reflect.DeepEqual(opts.rest, want) {
		t.Fatalf("rest = %#v, want %#v", opts.rest, want)
	}
}

func TestParseGlobalOptionsRejectsMissingValues(t *testing.T) {
	for _, args := range [][]string{{"--root"}, {"--base-url"}, {"--root", ""}, {"--base-url", ""}} {
		if _, err := parseGlobalOptions(args, "download"); err == nil {
			t.Fatalf("parseGlobalOptions(%#v) unexpectedly succeeded", args)
		}
	}
}

func TestManagementCommandIgnoresInvalidBaseURL(t *testing.T) {
	t.Setenv("FILESHARE_UPLOAD_ROOT", t.TempDir())
	t.Setenv("FILESHARE_UPLOAD_BASE_URL", "://invalid")
	if err := uploadCLI([]string{"list"}); err != nil {
		t.Fatalf("uploadCLI(list) with invalid base URL: %v", err)
	}
}

func TestUploadFilesCommandValidatesArguments(t *testing.T) {
	t.Setenv("FILESHARE_UPLOAD_ROOT", t.TempDir())
	if err := uploadCLI([]string{"files"}); err == nil {
		t.Fatal("uploadCLI(files) accepted a missing token")
	}
	if err := uploadCLI([]string{"files", "bad-token"}); err == nil {
		t.Fatal("uploadCLI(files) accepted an invalid token")
	}
}

func TestResolveCLIConfigRejectsInvalidMode(t *testing.T) {
	if _, err := resolveCLIConfig("other"); err == nil {
		t.Fatal("resolveCLIConfig(other) unexpectedly succeeded")
	}
}
