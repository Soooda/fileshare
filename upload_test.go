package main

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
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

type testUploadPart struct {
	name    string
	content string
}

func multipartParts(t *testing.T, files []testUploadPart) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for _, file := range files {
		part, err := writer.CreateFormFile("files", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(file.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

func newUploadTestServer(t *testing.T, maxFile int64, maxFiles int, maxTotal int64) (*Server, string, string) {
	t.Helper()
	root := t.TempDir()
	shareURL, err := createUploadShare(root, "https://upload.test", time.Hour, maxFile, maxFiles, maxTotal, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(shareURL)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(root, "upload")
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}
	return server, parsed.Path, root
}

func postUploadParts(t *testing.T, server *Server, uploadPath string, files []testUploadPart) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartParts(t, files)
	req := httptest.NewRequest(http.MethodPost, uploadPath, body)
	req.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	return recorder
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
	if recorder2.Code != http.StatusBadRequest {
		t.Fatalf("traversal upload status = %d", recorder2.Code)
	}
	token := strings.TrimPrefix(parsed.Path, "/u/")
	meta, _ := loadMeta(filepath.Join(root, "shares", token))
	if len(meta.Files) != 0 {
		t.Fatalf("traversal upload changed metadata: %+v", meta.Files)
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); err == nil {
		t.Fatal("traversal file escaped share directory")
	}
}

func TestUploadPreservesFolderTree(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{
		{name: "vacation/clip1.mp4", content: "one"},
		{name: "vacation/sub/clip2.mp4", content: "two"},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != uploadSchemaVersion || len(meta.Files) != 2 {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
	batch := meta.Files[0].Batch
	if batch == "" || meta.Files[1].Batch != batch || meta.Files[0].Object != batch || meta.Files[1].Object != batch {
		t.Fatalf("files do not share one batch: %+v", meta.Files)
	}
	for i, want := range []string{"vacation/clip1.mp4", "vacation/sub/clip2.mp4"} {
		if meta.Files[i].Name != want {
			t.Fatalf("file %d path = %q, want %q", i, meta.Files[i].Name, want)
		}
		payload, err := uploadPayloadPath(shareDir, meta.Files[i])
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(payload)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != []string{"one", "two"}[i] {
			t.Fatalf("file %d content = %q", i, content)
		}
		info, err := os.Stat(payload)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("file mode = %o", info.Mode().Perm())
		}
	}
	entries, err := os.ReadDir(filepath.Join(shareDir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != batch || !entries[0].IsDir() {
		t.Fatalf("unexpected batch entries: %+v", entries)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("batch directory mode = %o", info.Mode().Perm())
	}
	objects, err := os.ReadDir(filepath.Join(shareDir, "objects"))
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 0 {
		t.Fatalf("new upload created legacy object directories: %+v", objects)
	}
}

func TestUploadNormalizesBackslashAndRejectsUnsafePaths(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: `folder\sub\file.txt`, content: "x"}})
	if recorder.Code != http.StatusOK {
		t.Fatalf("backslash upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	meta, err := loadMeta(filepath.Join(root, "shares", token))
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 1 || meta.Files[0].Name != "folder/sub/file.txt" {
		t.Fatalf("unexpected normalized path: %+v", meta.Files)
	}

	unsafe := []string{
		"/absolute.txt",
		"C:/drive.txt",
		"//server/share/file.txt",
		"a//b.txt",
		"a/./b.txt",
		"a/../b.txt",
		"a/",
		strings.Repeat("a", 256) + ".txt",
	}
	for _, name := range unsafe {
		t.Run(name, func(t *testing.T) {
			server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
			recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: name, content: "x"}})
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("unsafe path status = %d body=%s", recorder.Code, recorder.Body.String())
			}
			token := strings.TrimPrefix(uploadPath, "/u/")
			meta, err := loadMeta(filepath.Join(root, "shares", token))
			if err != nil {
				t.Fatal(err)
			}
			if len(meta.Files) != 0 {
				t.Fatalf("unsafe path changed metadata: %+v", meta.Files)
			}
		})
	}
}

func TestUploadRejectsPathCollisions(t *testing.T) {
	tests := []struct {
		name  string
		parts []testUploadPart
	}{
		{name: "duplicate", parts: []testUploadPart{{name: "a.txt", content: "1"}, {name: "a.txt", content: "2"}}},
		{name: "file directory", parts: []testUploadPart{{name: "a", content: "1"}, {name: "a/b", content: "2"}}},
		{name: "sanitized", parts: []testUploadPart{{name: "a?.txt", content: "1"}, {name: "a*.txt", content: "2"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
			recorder := postUploadParts(t, server, uploadPath, tt.parts)
			if recorder.Code != http.StatusConflict {
				t.Fatalf("collision status = %d body=%s", recorder.Code, recorder.Body.String())
			}
			token := strings.TrimPrefix(uploadPath, "/u/")
			shareDir := filepath.Join(root, "shares", token)
			meta, err := loadMeta(shareDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(meta.Files) != 0 {
				t.Fatalf("collision changed metadata: %+v", meta.Files)
			}
			entries, err := os.ReadDir(filepath.Join(shareDir, "files"))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("collision left batch entries: %+v", entries)
			}
		})
	}
}

func TestShareDirectoryCountIsCumulativeAcrossBatches(t *testing.T) {
	files := []FileMeta{
		{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a/b/one.txt"},
		{Object: "AAAAAAAAAAAAAAAAAAAAAA", Batch: "AAAAAAAAAAAAAAAAAAAAAA", Name: "a/b/two.txt"},
		{Object: "BBBBBBBBBBBBBBBBBBBBBB", Batch: "BBBBBBBBBBBBBBBBBBBBBB", Name: "a/b/three.txt"},
	}
	if got := shareDirectoryCount(files); got != 4 {
		t.Fatalf("shareDirectoryCount() = %d, want 4", got)
	}
}

func TestReserveUploadPathDirectoryBudget(t *testing.T) {
	files := make(map[string]struct{})
	dirs := make(map[string]struct{})
	if err := reserveUploadPath("a/b/c.txt", files, dirs, 1); !errors.Is(err, errTooManyDirectories) {
		t.Fatalf("directory budget error = %v, want %v", err, errTooManyDirectories)
	}
	if len(files) != 0 || len(dirs) != 0 {
		t.Fatalf("failed reservation mutated path state: files=%v dirs=%v", files, dirs)
	}
	if err := reserveUploadPath("a/b/c.txt", files, dirs, 2); err != nil {
		t.Fatal(err)
	}
	if err := reserveUploadPath("a/b/d.txt", files, dirs, 2); err != nil {
		t.Fatalf("shared directories should not consume additional budget: %v", err)
	}
}

func TestUploadRollbackLeavesNoBatch(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 4, 10, 100)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{
		{name: "good.txt", content: "ok"},
		{name: "big.txt", content: "12345"},
	})
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized batch status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 0 {
		t.Fatalf("failed batch changed metadata: %+v", meta.Files)
	}
	entries, err := os.ReadDir(filepath.Join(shareDir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed batch left files: %+v", entries)
	}
}

func TestUploadMultipleBatches(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	for _, content := range []string{"one", "two"} {
		recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: "folder/a.txt", content: content}})
		if recorder.Code != http.StatusOK {
			t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
		}
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 2 || meta.Files[0].Batch == "" || meta.Files[1].Batch == "" || meta.Files[0].Batch == meta.Files[1].Batch {
		t.Fatalf("unexpected batches: %+v", meta.Files)
	}
	entries, err := os.ReadDir(filepath.Join(shareDir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("batch directory count = %d", len(entries))
	}
	for i, want := range []string{"one", "two"} {
		payload, err := uploadPayloadPath(shareDir, meta.Files[i])
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(payload)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != want {
			t.Fatalf("batch %d content = %q, want %q", i, content, want)
		}
	}
}

func TestUploadUpgradesLegacyMetadata(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	token := strings.TrimPrefix(uploadPath, "/u/")
	shareDir := filepath.Join(root, "shares", token)
	meta, err := loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	legacyObject := "AAAAAAAAAAAAAAAAAAAAAA"
	legacyDir := filepath.Join(shareDir, "objects", legacyObject)
	if err := os.Mkdir(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "old.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta.Version = schemaVersion
	meta.Files = append(meta.Files, FileMeta{Object: legacyObject, Name: "old.txt", Size: 3, ModTime: time.Now().UTC()})
	if err := writeMetaAtomic(shareDir, meta); err != nil {
		t.Fatal(err)
	}
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: "new/new.txt", content: "new"}})
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	meta, err = loadMeta(shareDir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != uploadSchemaVersion || len(meta.Files) != 2 {
		t.Fatalf("unexpected upgraded metadata: %+v", meta)
	}
	if meta.Files[0].Batch != "" || meta.Files[0].Object != legacyObject || meta.Files[0].Name != "old.txt" {
		t.Fatalf("legacy entry changed: %+v", meta.Files[0])
	}
	if meta.Files[1].Batch == "" || meta.Files[1].Name != "new/new.txt" {
		t.Fatalf("new entry missing batch data: %+v", meta.Files[1])
	}
}

func TestUploadHandlesRFC2231Filename(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="files"; filename*=UTF-8''folder%2Fsub%2Fcaf%C3%A9.txt`)
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, uploadPath, body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("RFC 2231 upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	token := strings.TrimPrefix(uploadPath, "/u/")
	meta, err := loadMeta(filepath.Join(root, "shares", token))
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 1 || meta.Files[0].Name != "folder/sub/café.txt" {
		t.Fatalf("unexpected RFC 2231 path: %+v", meta.Files)
	}
}

func TestUploadBusyReturnsConflict(t *testing.T) {
	server, uploadPath, root := newUploadTestServer(t, 100, 10, 1000)
	token := strings.TrimPrefix(uploadPath, "/u/")
	lock, err := lockShare(filepath.Join(root, "shares", token), true)
	if err != nil {
		t.Fatal(err)
	}
	defer unlockShare(lock)
	recorder := postUploadParts(t, server, uploadPath, []testUploadPart{{name: "a.txt", content: "x"}})
	if recorder.Code != http.StatusConflict {
		t.Fatalf("busy upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}
