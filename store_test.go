package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseTTL(t *testing.T) {
	cases := map[string]time.Duration{
		"30m": 30 * time.Minute,
		"24h": 24 * time.Hour,
		"2d":  48 * time.Hour,
		"1w":  7 * 24 * time.Hour,
	}
	for input, want := range cases {
		got, err := parseTTL(input)
		if err != nil || got != want {
			t.Fatalf("parseTTL(%q) = %v, %v; want %v", input, got, err, want)
		}
	}
	for _, input := range []string{"", "0h", "-1h", "soon"} {
		if _, err := parseTTL(input); err == nil {
			t.Fatalf("parseTTL(%q) should fail", input)
		}
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"1GiB":   1 << 30,
		"5GB":    5_000_000_000,
		"500MiB": 500 << 20,
		"1024":   1024,
	}
	for input, want := range cases {
		got, err := parseSize(input)
		if err != nil || got != want {
			t.Fatalf("parseSize(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"", "0", "-1GiB", "large"} {
		if _, err := parseSize(input); err == nil {
			t.Fatalf("parseSize(%q) should fail", input)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		`..\\secret.txt`:   "secret.txt",
		"CON":              "_CON",
		"bad\x00name.txt":  "bad_name.txt",
		"..":               "file",
		"normal.txt":       "normal.txt",
	}
	for input, want := range cases {
		if got := sanitizeFilename(input); got != want {
			t.Fatalf("sanitizeFilename(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestRandomIdentifiers(t *testing.T) {
	token, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	if !validToken(token) {
		t.Fatalf("invalid token %q", token)
	}
	object, err := randomObjectID()
	if err != nil {
		t.Fatal(err)
	}
	if !validObjectID(object) {
		t.Fatalf("invalid object ID %q", object)
	}
}

func TestMetaRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	meta := ShareMeta{
		Version:      schemaVersion,
		Mode:         "download",
		Token:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		CreatedAt:    now,
		ExpiresAt:    now.Add(time.Hour),
		MaxTotalSize: 3,
		Files:        []FileMeta{{Object: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a.txt", Size: 3, ModTime: now}},
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Token != meta.Token || len(loaded.Files) != 1 || loaded.Files[0].Name != "a.txt" {
		t.Fatalf("unexpected metadata: %+v", loaded)
	}
	info, err := os.Stat(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("metadata mode = %o", info.Mode().Perm())
	}
}
