package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPurgeExpiredDryRunAndApply(t *testing.T) {
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", -time.Hour, 10, 1, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	token := shareURL[strings.LastIndex(shareURL, "/")+1:]
	dir := filepath.Join(root, "shares", token)
	if err := purgeExpired(root, "upload", false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("dry run deleted data")
	}
	if err := purgeExpired(root, "upload", false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("applied purge did not delete expired data")
	}
}

func TestCleanupTemporaryKeepsCommittedShares(t *testing.T) {
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", time.Hour, 10, 1, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	token := shareURL[strings.LastIndex(shareURL, "/")+1:]
	shareDir := filepath.Join(root, "shares", token)
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Mkdir(filepath.Join(shareDir, "objects", ".tmp-old"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(shareDir, "objects", ".tmp-old"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := cleanupTemporary(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shareDir, "objects", ".tmp-old")); !os.IsNotExist(err) {
		t.Fatal("stale temporary object was not removed")
	}
	if _, err := os.Stat(filepath.Join(shareDir, "meta.json")); err != nil {
		t.Fatal("cleanup removed committed share")
	}
}
