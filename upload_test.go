package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func multipartBody(t *testing.T, files map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for name, content := range files {
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

func TestUploadShareLifecycle(t *testing.T) {
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", time.Hour, 4, 2, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	token := strings.TrimPrefix(parsed.Path, "/u/")
	store, _ := NewStore(root, "upload")
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}

	body, contentType := multipartBody(t, map[string]string{"a.txt": "123", "b.txt": "1234"})
	req := httptest.NewRequest(http.MethodPost, parsed.Path, body)
	req.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	meta, err := loadMeta(filepath.Join(root, "shares", token))
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 2 {
		t.Fatalf("uploaded %d files", len(meta.Files))
	}

	oversizedBody, oversizedType := multipartBody(t, map[string]string{"big.txt": "12345"})
	oversizedReq := httptest.NewRequest(http.MethodPost, parsed.Path, oversizedBody)
	oversizedReq.Header.Set("Content-Type", oversizedType)
	oversized := httptest.NewRecorder()
	server.ServeHTTP(oversized, oversizedReq)
	if oversized.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d", oversized.Code)
	}
	meta, _ = loadMeta(filepath.Join(root, "shares", token))
	if len(meta.Files) != 2 {
		t.Fatal("oversized upload changed committed metadata")
	}

	for _, path := range []string{parsed.Path + "/f/0", parsed.Path + "/archive.zip", parsed.Path + "/files"} {
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("upload route %s status = %d", path, recorder.Code)
		}
	}
}

func TestUploadQuotaAndExpiry(t *testing.T) {
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", time.Hour, 4, 2, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	store, _ := NewStore(root, "upload")
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}

	upload := func(content string) int {
		body, contentType := multipartBody(t, map[string]string{"a.txt": content})
		req := httptest.NewRequest(http.MethodPost, parsed.Path, body)
		req.Header.Set("Content-Type", contentType)
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, req)
		return recorder.Code
	}
	if status := upload("123"); status != http.StatusOK {
		t.Fatalf("first upload status = %d", status)
	}
	if status := upload("123"); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("quota upload status = %d", status)
	}

	expiredRoot := t.TempDir()
	expiredURL, err := createUploadShare(expiredRoot, "https://upload.test", -time.Hour, 4, 2, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	expiredParsed, _ := url.Parse(expiredURL)
	expiredStore, _ := NewStore(expiredRoot, "upload")
	expiredServer := &Server{store: expiredStore, uploadSlots: make(chan struct{}, 4)}
	body, contentType := multipartBody(t, map[string]string{"a.txt": "1"})
	req := httptest.NewRequest(http.MethodPost, expiredParsed.Path, body)
	req.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	expiredServer.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expired upload status = %d", recorder.Code)
	}
}

func TestUploadRejectsExtraPartsAndTraversalName(t *testing.T) {
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", time.Hour, 100, 10, 1000, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(shareURL)
	store, _ := NewStore(root, "upload")
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("files", "../../evil.txt")
	_, _ = part.Write([]byte("x"))
	_ = writer.WriteField("other", "value")
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, parsed.Path, body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("extra part status = %d", recorder.Code)
	}

	body2, contentType2 := multipartBody(t, map[string]string{"../../evil.txt": "x"})
	req2 := httptest.NewRequest(http.MethodPost, parsed.Path, body2)
	req2.Header.Set("Content-Type", contentType2)
	recorder2 := httptest.NewRecorder()
	server.ServeHTTP(recorder2, req2)
	if recorder2.Code != http.StatusOK {
		t.Fatalf("sanitized upload status = %d", recorder2.Code)
	}
	token := strings.TrimPrefix(parsed.Path, "/u/")
	meta, _ := loadMeta(filepath.Join(root, "shares", token))
	if len(meta.Files) != 1 || meta.Files[0].Name != "evil.txt" {
		t.Fatalf("unexpected files: %+v", meta.Files)
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); err == nil {
		t.Fatal("traversal file escaped share directory")
	}
}
