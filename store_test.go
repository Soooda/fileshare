package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	boundary := "CON." + strings.Repeat("x", 249) + " a"
	got := sanitizeFilename(boundary)
	if second := sanitizeFilename(got); second != got {
		t.Fatalf("sanitizeFilename is not idempotent: %q -> %q -> %q", boundary, got, second)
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

func TestSanitizeUploadRelativePath(t *testing.T) {
	valid := map[string]string{
		"folder/sub/file.txt": "folder/sub/file.txt",
		`folder\sub\file.txt`: "folder/sub/file.txt",
		"a?.txt":              "a_.txt",
		"CON":                 "_CON",
		"目录/文件.txt":           "目录/文件.txt",
	}
	for input, want := range valid {
		got, err := sanitizeUploadRelativePath(input)
		if err != nil || got != want {
			t.Fatalf("sanitizeUploadRelativePath(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	invalid := []string{
		"",
		"/absolute.txt",
		`\absolute.txt`,
		"C:/drive.txt",
		"//server/share/file.txt",
		"a//b.txt",
		"a/./b.txt",
		"a/../b.txt",
		"a/",
		"bad\x00name.txt",
		"bad\u0085name.txt",
		strings.Repeat("a", 256) + ".txt",
		strings.Repeat("a/", maxPathComponents) + "b",
	}
	for _, input := range invalid {
		if got, err := sanitizeUploadRelativePath(input); err == nil {
			t.Fatalf("sanitizeUploadRelativePath(%q) = %q, want error", input, got)
		}
	}
}

func TestSanitizeDisplayPathKeepsUnixNames(t *testing.T) {
	valid := map[string]string{
		"C:notes.txt":         "C:notes.txt",
		"line\nbreak.txt":     "line\nbreak.txt",
		`a\b.txt`:             "a_b.txt",
		"folder/sub/file.txt": "folder/sub/file.txt",
	}
	for input, want := range valid {
		got, err := sanitizeDisplayPath(input)
		if err != nil || got != want {
			t.Fatalf("sanitizeDisplayPath(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"/absolute.txt", "../escape.txt", "a/../b.txt", "a//b.txt"} {
		if _, err := sanitizeDisplayPath(input); err == nil {
			t.Fatalf("sanitizeDisplayPath(%q) unexpectedly succeeded", input)
		}
	}
}

func TestMetaRoundTripV2(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	batch := "AAAAAAAAAAAAAAAAAAAAAA"
	meta := ShareMeta{
		Version:      uploadSchemaVersion,
		Mode:         "upload",
		Token:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		CreatedAt:    now,
		ExpiresAt:    now.Add(time.Hour),
		MaxFileSize:  10,
		MaxFiles:     10,
		MaxTotalSize: 100,
		Files: []FileMeta{{
			Object:  batch,
			Batch:   batch,
			Name:    "sub/a.txt",
			Size:    3,
			ModTime: now,
		}},
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Version != uploadSchemaVersion || len(loaded.Files) != 1 || loaded.Files[0].Batch != batch || loaded.Files[0].Name != "sub/a.txt" {
		t.Fatalf("unexpected v2 metadata: %+v", loaded)
	}
}

func TestLegacyUploadMetadataStillLoads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	meta := ShareMeta{
		Version:      schemaVersion,
		Mode:         "upload",
		Token:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		CreatedAt:    now,
		ExpiresAt:    now.Add(time.Hour),
		MaxFileSize:  10,
		MaxFiles:     10,
		MaxTotalSize: 100,
		Files: []FileMeta{{
			Object:  "AAAAAAAAAAAAAAAAAAAAAA",
			Name:    "a.txt",
			Size:    3,
			ModTime: now,
		}},
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMeta(dir); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMetaRejectsUnknownFieldsAndVersions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	meta := ShareMeta{
		Version:      uploadSchemaVersion,
		Mode:         "upload",
		Token:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		CreatedAt:    now,
		ExpiresAt:    now.Add(time.Hour),
		MaxFileSize:  10,
		MaxFiles:     10,
		MaxTotalSize: 100,
	}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	withUnknown := strings.TrimSuffix(string(data), "}") + `,"unknown":1}`
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(withUnknown), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMeta(dir); err == nil {
		t.Fatal("unknown metadata field was accepted")
	}
	meta.Version = uploadSchemaVersion + 1
	data, err = json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadMeta(dir); err == nil {
		t.Fatal("unknown metadata version was accepted")
	}
}

func TestLoadMetaRejectsInvalidBatchPaths(t *testing.T) {
	tests := []struct {
		name  string
		files []FileMeta
	}{
		{name: "duplicate", files: []FileMeta{
			{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a.txt", Size: 1},
			{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a.txt", Size: 1},
		}},
		{name: "prefix", files: []FileMeta{
			{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a", Size: 1},
			{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a/b", Size: 1},
		}},
		{name: "traversal", files: []FileMeta{
			{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "../a", Size: 1},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			meta := ShareMeta{
				Version:      uploadSchemaVersion,
				Mode:         "upload",
				Token:        "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				CreatedAt:    now,
				ExpiresAt:    now.Add(time.Hour),
				MaxFileSize:  10,
				MaxFiles:     10,
				MaxTotalSize: 100,
				Files:        tt.files,
			}
			if err := writeMetaAtomic(dir, meta); err != nil {
				t.Fatal(err)
			}
			if _, err := loadMeta(dir); err == nil {
				t.Fatal("invalid batch metadata was accepted")
			}
		})
	}
}
