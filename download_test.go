package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDownloadShareLifecycle(t *testing.T) {
	src := t.TempDir()
	if err := os.Mkdir(filepath.Join(src, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(src, "one.txt"):        "one",
		filepath.Join(src, "sub", "two.txt"): "two",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	shareURL, err := createDownloadShare(root, "https://download.test", time.Hour, 0, []string{src})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	token := strings.TrimPrefix(parsed.Path, "/s/")
	store, _ := NewStore(root, "download")
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}

	page := httptest.NewRecorder()
	server.ServeHTTP(page, httptest.NewRequest(http.MethodGet, parsed.Path, nil))
	if page.Code != http.StatusOK {
		t.Fatalf("page status = %d", page.Code)
	}
	for _, name := range []string{"one.txt", "sub/two.txt", "archive.zip"} {
		if !strings.Contains(page.Body.String(), name) {
			t.Fatalf("page missing %q", name)
		}
	}

	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, parsed.Path+"/f/"+string(rune('0'+i)), nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("file %d status = %d", i, recorder.Code)
		}
		if !strings.Contains(recorder.Header().Get("Content-Disposition"), "attachment") {
			t.Fatal("missing attachment disposition")
		}
	}

	zipRecorder := httptest.NewRecorder()
	server.ServeHTTP(zipRecorder, httptest.NewRequest(http.MethodGet, parsed.Path+"/archive.zip", nil))
	if zipRecorder.Code != http.StatusOK {
		t.Fatalf("zip status = %d", zipRecorder.Code)
	}
	zipReader, err := zip.NewReader(bytes.NewReader(zipRecorder.Body.Bytes()), int64(zipRecorder.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zipReader.File) != 2 {
		t.Fatalf("zip contains %d files", len(zipReader.File))
	}

	if err := revokeShare(root, token); err != nil {
		t.Fatal(err)
	}
	revoked := httptest.NewRecorder()
	server.ServeHTTP(revoked, httptest.NewRequest(http.MethodGet, parsed.Path, nil))
	if revoked.Code != http.StatusNotFound {
		t.Fatalf("revoked status = %d", revoked.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "shares", token, "meta.json")); err != nil {
		t.Fatal("revoke removed retained data")
	}
}

func TestDownloadRejectsSymlinkAndExpiry(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real.txt")
	if err := os.WriteFile(real, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := createDownloadShare(t.TempDir(), "https://download.test", time.Hour, 0, []string{link}); err == nil {
		t.Fatal("symlink should be rejected")
	}

	shareRoot := t.TempDir()
	shareURL, err := createDownloadShare(shareRoot, "https://download.test", -time.Hour, 0, []string{real})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	store, _ := NewStore(shareRoot, "download")
	server := &Server{store: store}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, parsed.Path, nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expired status = %d", recorder.Code)
	}
}

func TestDownloadFileBytes(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(src, []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	shareRoot := t.TempDir()
	shareURL, err := createDownloadShare(shareRoot, "https://download.test", time.Hour, 0, []string{src})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	store, _ := NewStore(shareRoot, "download")
	server := &Server{store: store}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, parsed.Path+"/f/0", nil))
	body, _ := io.ReadAll(recorder.Result().Body)
	if recorder.Code != http.StatusOK || string(body) != "hello world" {
		t.Fatalf("status=%d body=%q", recorder.Code, body)
	}
}
