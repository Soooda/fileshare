package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type stagedObject struct {
	TmpDir  string
	Object  string
	Name    string
	Size    int64
	ModTime time.Time
}

func createUploadShare(root, baseURL string, ttl time.Duration, maxFile int64, maxFiles int, maxTotal, minFree int64) (string, error) {
	if maxFile <= 0 || maxFiles <= 0 || maxTotal <= 0 || minFree < 0 {
		return "", errors.New("invalid upload limits")
	}
	if maxFile > maxTotal {
		return "", errors.New("per-file limit cannot exceed total limit")
	}
	store, err := NewStore(root, "upload")
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	meta := ShareMeta{
		Version:      schemaVersion,
		Mode:         "upload",
		CreatedAt:    now,
		ExpiresAt:    now.Add(ttl),
		MaxFileSize:  maxFile,
		MaxFiles:     maxFiles,
		MaxTotalSize: maxTotal,
		MinFree:      minFree,
	}
	dir, err := allocateShareDir(store, &meta)
	if err != nil {
		return "", err
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return strings.TrimRight(baseURL, "/") + "/u/" + meta.Token, nil
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/u/")
	if strings.Contains(rest, "/") || !validToken(rest) {
		notFound(w)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.serveUploadPage(w, r, rest)
	case http.MethodPost:
		s.serveUploadPost(w, r, rest)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodHead, http.MethodPost)
	}
}

func (s *Server) openActiveUpload(token string, exclusive bool) (ShareMeta, string, func(), error) {
	dir, err := s.store.shareDir(token)
	if err != nil {
		return ShareMeta{}, "", func() {}, err
	}
	lock, locked, err := tryLockShare(dir, exclusive)
	if err != nil {
		return ShareMeta{}, "", func() {}, err
	}
	if !locked {
		return ShareMeta{}, "", func() {}, errors.New("share is busy")
	}
	meta, err := loadMeta(dir)
	if err != nil {
		unlockShare(lock)
		return ShareMeta{}, "", func() {}, err
	}
	if meta.Mode != "upload" || !shareActive(meta, time.Now().UTC()) {
		unlockShare(lock)
		return ShareMeta{}, "", func() {}, errors.New("share is not available")
	}
	return meta, dir, func() { unlockShare(lock) }, nil
}

func (s *Server) serveUploadPage(w http.ResponseWriter, r *http.Request, token string) {
	meta, _, unlock, err := s.openActiveUpload(token, false)
	if err != nil {
		notFound(w)
		return
	}
	defer unlock()
	renderHTML(w, "upload.html", map[string]any{
		"Token":       token,
		"ExpiresAt":   meta.ExpiresAt,
		"MaxFileSize": humanBytes(meta.MaxFileSize),
		"MaxFiles":    meta.MaxFiles,
		"MaxTotal":    humanBytes(meta.MaxTotalSize),
	})
}

func (s *Server) serveUploadPost(w http.ResponseWriter, r *http.Request, token string) {
	select {
	case s.uploadSlots <- struct{}{}:
		defer func() { <-s.uploadSlots }()
	default:
		http.Error(w, "Too many concurrent uploads", http.StatusTooManyRequests)
		return
	}

	meta, dir, unlock, err := s.openActiveUpload(token, true)
	if err != nil {
		notFound(w)
		return
	}
	defer unlock()

	existingTotal := totalSize(meta.Files)
	remaining := meta.MaxTotalSize - existingTotal
	if remaining <= 0 {
		http.Error(w, "Upload quota exhausted", http.StatusRequestEntityTooLarge)
		return
	}
	maxBody := remaining + int64(meta.MaxFiles+1)*(1<<20)
	if r.ContentLength > maxBody {
		http.Error(w, "Upload too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		http.Error(w, "Expected multipart/form-data", http.StatusBadRequest)
		return
	}
	reader := multipart.NewReader(r.Body, params["boundary"])
	var staged []stagedObject
	defer func() {
		for _, item := range staged {
			_ = os.RemoveAll(item.TmpDir)
		}
	}()
	var stagedTotal int64
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			http.Error(w, "Invalid upload", http.StatusBadRequest)
			return
		}
		if part.FormName() != "files" || part.FileName() == "" {
			_ = part.Close()
			http.Error(w, "Invalid upload part", http.StatusBadRequest)
			return
		}
		if len(meta.Files)+len(staged) >= meta.MaxFiles {
			_ = part.Close()
			http.Error(w, "Too many files", http.StatusRequestEntityTooLarge)
			return
		}
		name := sanitizeFilename(part.FileName())
		tmpDir, err := os.MkdirTemp(filepath.Join(dir, "objects"), ".tmp-")
		if err != nil {
			_ = part.Close()
			http.Error(w, "Storage error", http.StatusInternalServerError)
			return
		}
		item := stagedObject{TmpDir: tmpDir, Name: name, ModTime: time.Now().UTC()}
		filePath := filepath.Join(tmpDir, name)
		f, err := os.OpenFile(filePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			_ = part.Close()
			http.Error(w, "Storage error", http.StatusInternalServerError)
			return
		}
		n, copyErr := io.Copy(f, io.LimitReader(part, meta.MaxFileSize+1))
		syncErr := f.Sync()
		closeErr := f.Close()
		_ = part.Close()
		if copyErr != nil || syncErr != nil || closeErr != nil {
			http.Error(w, "Upload failed", http.StatusBadRequest)
			return
		}
		if n > meta.MaxFileSize {
			http.Error(w, "File too large", http.StatusRequestEntityTooLarge)
			return
		}
		if stagedTotal+n > remaining {
			http.Error(w, "Upload quota exhausted", http.StatusRequestEntityTooLarge)
			return
		}
		item.Size = n
		staged = append(staged, item)
		stagedTotal += n
	}
	if len(staged) == 0 {
		http.Error(w, "No files uploaded", http.StatusBadRequest)
		return
	}
	if !shareActive(meta, time.Now().UTC()) {
		notFound(w)
		return
	}
	if err := ensureFreeSpace(dir, uint64(stagedTotal)+uint64(meta.MinFree)); err != nil {
		http.Error(w, "Insufficient disk space", http.StatusInsufficientStorage)
		return
	}

	committed := make([]string, 0, len(staged))
	for i := range staged {
		object, err := randomObjectID()
		if err != nil {
			s.rollbackObjects(dir, committed)
			http.Error(w, "Storage error", http.StatusInternalServerError)
			return
		}
		finalDir := filepath.Join(dir, "objects", object)
		if err := os.Rename(staged[i].TmpDir, finalDir); err != nil {
			s.rollbackObjects(dir, committed)
			http.Error(w, "Storage error", http.StatusInternalServerError)
			return
		}
		staged[i].Object = object
		staged[i].TmpDir = ""
		committed = append(committed, object)
	}
	for _, item := range staged {
		meta.Files = append(meta.Files, FileMeta{Object: item.Object, Name: item.Name, Size: item.Size, ModTime: item.ModTime})
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		s.rollbackObjects(dir, committed)
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	renderHTML(w, "success.html", map[string]any{"Count": len(staged)})
}

func (s *Server) rollbackObjects(dir string, objects []string) {
	for _, object := range objects {
		_ = os.RemoveAll(filepath.Join(dir, "objects", object))
	}
}

func ensureFreeSpace(path string, required uint64) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return err
	}
	available := stat.Bavail * uint64(stat.Bsize)
	if available < required {
		return fmt.Errorf("need %d available bytes, have %d", required, available)
	}
	return nil
}

func logUploadError(err error) {
	if err != nil {
		log.Printf("upload error: %v", err)
	}
}
