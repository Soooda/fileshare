package main

import (
	"io"
	"net/http"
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

func TestCleanupTemporaryRemovesStaleBatches(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: "folder/a.txt", content: "x"}})
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	referenced := meta.Files[0].Batch
	filesRoot := filepath.Join(shareDir, "files")
	old := time.Now().Add(-2 * time.Hour)
	staleTemp := filepath.Join(filesRoot, ".tmp-old")
	orphan := filepath.Join(filesRoot, "BBBBBBBBBBBBBBBBBBBBBB")
	recentOrphan := filepath.Join(filesRoot, "CCCCCCCCCCCCCCCCCCCCCC")
	for _, dir := range []string{staleTemp, orphan, recentOrphan} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{staleTemp, orphan} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := cleanupTemporary(root); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{staleTemp, orphan} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("stale batch was not removed: %s", dir)
		}
	}
	for _, dir := range []string{filepath.Join(filesRoot, referenced), recentOrphan} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("cleanup removed retained batch: %s", dir)
		}
	}
}

func TestCleanupTemporaryInvalidMetadataFailsSafe(t *testing.T) {
	_, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	filesRoot := filepath.Join(shareDir, "files")
	orphan := filepath.Join(filesRoot, "BBBBBBBBBBBBBBBBBBBBBB")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shareDir, "meta.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupTemporary(root); err == nil {
		t.Fatal("cleanup accepted invalid metadata")
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatal("cleanup removed a batch while metadata was invalid")
	}
}

func TestCleanupTemporaryContinuesAfterInvalidMetadata(t *testing.T) {
	root := t.TempDir()
	firstURL, err := createUploadShare(root, "https://upload.test", time.Hour, 10, 10, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	secondURL, err := createUploadShare(root, "https://upload.test", time.Hour, 10, 10, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	renameShare := func(shareURL, newToken string) string {
		t.Helper()
		oldToken := shareURL[strings.LastIndex(shareURL, "/")+1:]
		oldDir := filepath.Join(root, "shares", oldToken)
		meta, err := loadMeta(oldDir)
		if err != nil {
			t.Fatal(err)
		}
		newDir := filepath.Join(root, "shares", newToken)
		if err := os.Rename(oldDir, newDir); err != nil {
			t.Fatal(err)
		}
		meta.Token = newToken
		if err := writeMetaAtomic(newDir, meta); err != nil {
			t.Fatal(err)
		}
		return newDir
	}
	invalidDir := renameShare(firstURL, strings.Repeat("A", 43))
	validDir := renameShare(secondURL, strings.Repeat("B", 43))
	if err := os.WriteFile(filepath.Join(invalidDir, "meta.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(validDir, "objects", ".tmp-old")
	if err := os.Mkdir(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := cleanupTemporary(root); err == nil {
		t.Fatal("cleanup did not report invalid metadata")
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("invalid metadata blocked cleanup of a later share")
	}
}

func TestListUploadFilesIncludesBatchPaths(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: "folder/a.txt", content: "x"}})
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	if err := revokeShare(root, token); err != nil {
		t.Fatal(err)
	}
	output, err := captureStdout(t, func() error { return listUploadFiles(root, token) })
	if err != nil {
		t.Fatal(err)
	}
	meta, err := loadMeta(filepath.Join(root, "shares", token))
	if err != nil {
		t.Fatal(err)
	}
	want := "batch\tfiles/" + meta.Files[0].Batch + "/folder/a.txt\t"
	if !strings.Contains(output, want) {
		t.Fatalf("file listing missing batch path %q: %s", want, output)
	}
}

func TestListUploadFilesIncludesLegacyPaths(t *testing.T) {
	_, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	object := "AAAAAAAAAAAAAAAAAAAAAA"
	objectDir := filepath.Join(shareDir, "objects", object)
	if err := os.Mkdir(objectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(objectDir, "old.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta.Version = schemaVersion
	meta.Files = append(meta.Files, FileMeta{Object: object, Name: "old.txt", Size: 3, ModTime: time.Now().UTC()})
	controlObject := "BBBBBBBBBBBBBBBBBBBBBB"
	controlDir := filepath.Join(shareDir, "objects", controlObject)
	if err := os.Mkdir(controlDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(controlDir, "bad‮name.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta.Files = append(meta.Files, FileMeta{Object: controlObject, Name: "bad‮name.txt", Size: 1, ModTime: time.Now().UTC()})
	if err := writeMetaAtomic(shareDir, meta); err != nil {
		t.Fatal(err)
	}
	output, err := captureStdout(t, func() error { return listUploadFiles(root, token) })
	if err != nil {
		t.Fatal(err)
	}
	want := "legacy\tobjects/" + object + "/old.txt\t"
	if !strings.Contains(output, want) {
		t.Fatalf("file listing missing legacy path %q: %s", want, output)
	}
	escapedControl := "bad" + string(rune(92)) + "u202e" + "name.txt"
	if strings.Contains(output, "bad"+string(rune(0x202e))+"name.txt") || !strings.Contains(output, escapedControl) {
		t.Fatalf("file listing did not escape terminal control formatting: %s", output)
	}
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	oldStdout := os.Stdout
	os.Stdout = file
	err = fn()
	os.Stdout = oldStdout
	if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
		t.Fatal(seekErr)
	}
	output, readErr := io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		return "", err
	}
	return string(output), readErr
}
