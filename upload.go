package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var (
	errShareBusy          = errors.New("share is busy")
	errShareUnavailable   = errors.New("share is not available")
	errTooManyDirectories = errors.New("upload has too many directories")
)

const maxShareDirectories = 10000

type stagedObject struct {
	RelativePath string
	Size         int64
	ModTime      time.Time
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
		Version:      uploadSchemaVersion,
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
		return ShareMeta{}, "", func() {}, errShareBusy
	}
	meta, err := loadMeta(dir)
	if err != nil {
		unlockShare(lock)
		return ShareMeta{}, "", func() {}, err
	}
	if meta.Mode != "upload" || !shareActive(meta, time.Now().UTC()) {
		unlockShare(lock)
		return ShareMeta{}, "", func() {}, errShareUnavailable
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
		"Token":        token,
		"ExpiresAt":    meta.ExpiresAt,
		"MaxFileSize":  humanBytes(meta.MaxFileSize),
		"MaxFiles":     meta.MaxFiles,
		"MaxTotal":     humanBytes(meta.MaxTotalSize),
		"UploadScript": templateJS(uploadScript),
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
		writeUploadOpenError(w, err)
		return
	}
	defer unlock()

	existingTotal := totalSize(meta.Files)
	remaining := meta.MaxTotalSize - existingTotal
	remainingFiles := meta.MaxFiles - len(meta.Files)
	if remaining <= 0 || remainingFiles <= 0 {
		http.Error(w, "Upload quota exhausted", http.StatusRequestEntityTooLarge)
		return
	}
	directoryAllowance := maxShareDirectories - shareDirectoryCount(meta.Files)
	if directoryAllowance < 0 {
		directoryAllowance = 0
	}
	maxBody := remaining + int64(remainingFiles+1)*(1<<20)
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

	filesRoot := filepath.Join(dir, "files")
	if err := os.MkdirAll(filesRoot, 0o700); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	if err := syncDir(dir); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	stagingDir, err := os.MkdirTemp(filesRoot, ".tmp-")
	if err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	finalDir := ""
	batchRenamed := false
	committed := false
	defer func() {
		if stagingDir != "" {
			_ = os.RemoveAll(stagingDir)
		}
		if batchRenamed && !committed {
			_ = os.RemoveAll(finalDir)
		}
	}()

	reader := multipart.NewReader(r.Body, params["boundary"])
	var staged []stagedObject
	seenFiles := make(map[string]struct{})
	seenDirs := make(map[string]struct{})
	var stagedTotal int64
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if isMaxBytesError(err) {
				http.Error(w, "Upload too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "Invalid upload", http.StatusBadRequest)
			}
			return
		}
		disposition, partParams, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition != "form-data" || partParams["name"] != "files" || partParams["filename"] == "" {
			_ = part.Close()
			http.Error(w, "Invalid upload part", http.StatusBadRequest)
			return
		}
		if len(meta.Files)+len(staged) >= meta.MaxFiles {
			_ = part.Close()
			http.Error(w, "Too many files", http.StatusRequestEntityTooLarge)
			return
		}
		relativePath, err := sanitizeUploadRelativePath(partParams["filename"])
		if err != nil {
			_ = part.Close()
			http.Error(w, "Invalid upload path", http.StatusBadRequest)
			return
		}
		if err := reserveUploadPath(relativePath, seenFiles, seenDirs, directoryAllowance); err != nil {
			_ = part.Close()
			if errors.Is(err, errTooManyDirectories) {
				http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, err.Error(), http.StatusConflict)
			}
			return
		}
		filePath := filepath.Join(stagingDir, filepath.FromSlash(relativePath))
		if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
			_ = part.Close()
			http.Error(w, "Storage error", http.StatusInternalServerError)
			return
		}
		f, err := os.OpenFile(filePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			_ = part.Close()
			if os.IsExist(err) {
				http.Error(w, "Duplicate upload path", http.StatusConflict)
			} else {
				http.Error(w, "Storage error", http.StatusInternalServerError)
			}
			return
		}
		n, copyErr := io.Copy(f, io.LimitReader(part, meta.MaxFileSize+1))
		syncErr := f.Sync()
		closeErr := f.Close()
		_ = part.Close()
		if copyErr != nil {
			if isMaxBytesError(copyErr) {
				http.Error(w, "Upload too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "Upload failed", http.StatusBadRequest)
			}
			return
		}
		if syncErr != nil || closeErr != nil {
			http.Error(w, "Upload failed", http.StatusInternalServerError)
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
		staged = append(staged, stagedObject{RelativePath: relativePath, Size: n, ModTime: time.Now().UTC()})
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
	if err := syncTreeDirs(stagingDir); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	if !shareActive(meta, time.Now().UTC()) {
		notFound(w)
		return
	}

	batch, err := randomObjectID()
	if err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	candidate := filepath.Join(filesRoot, batch)
	if _, err := os.Lstat(candidate); err == nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	} else if !os.IsNotExist(err) {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	finalDir = candidate
	if err := os.Rename(stagingDir, finalDir); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	batchRenamed = true
	stagingDir = ""
	if err := syncDir(filesRoot); err != nil {
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	// This is the commit boundary. Once it passes, allow the metadata commit
	// to finish even if the link expires during the write.
	if !shareActive(meta, time.Now().UTC()) {
		notFound(w)
		return
	}
	for _, item := range staged {
		meta.Files = append(meta.Files, FileMeta{
			Object:  batch,
			Batch:   batch,
			Name:    item.RelativePath,
			Size:    item.Size,
			ModTime: item.ModTime,
		})
	}
	meta.Version = uploadSchemaVersion
	if err := writeMetaAtomic(dir, meta); err != nil {
		if errors.Is(err, errMetaNeedsSync) {
			// The metadata rename committed the batch. Keep it, but do not
			// report success when its directory entry is not known durable.
			committed = true
			http.Error(w, "Upload may have committed, but durability sync failed; verify before retrying", http.StatusInternalServerError)
			return
		}
		http.Error(w, "Storage error", http.StatusInternalServerError)
		return
	}
	committed = true
	renderHTML(w, "success.html", map[string]any{"Count": len(staged)})
}

func writeUploadOpenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errShareBusy):
		http.Error(w, "Share is busy; retry after the active transfer finishes", http.StatusConflict)
	case errors.Is(err, errShareUnavailable), errors.Is(err, errInvalidToken), errors.Is(err, os.ErrNotExist):
		notFound(w)
	default:
		http.Error(w, "Storage error", http.StatusInternalServerError)
	}
}

func shareDirectoryCount(files []FileMeta) int {
	batches := make(map[string]map[string]struct{})
	for _, file := range files {
		if file.Batch == "" {
			continue
		}
		dirs := batches[file.Batch]
		if dirs == nil {
			dirs = make(map[string]struct{})
			batches[file.Batch] = dirs
		}
		for ancestor := path.Dir(file.Name); ancestor != "."; ancestor = path.Dir(ancestor) {
			dirs[ancestor] = struct{}{}
		}
	}
	total := 0
	for _, dirs := range batches {
		total += len(dirs)
	}
	return total
}

func reserveUploadPath(name string, files, dirs map[string]struct{}, maxDirs int) error {
	if _, exists := files[name]; exists {
		return errors.New("duplicate upload path")
	}
	if _, exists := dirs[name]; exists {
		return errors.New("upload path conflicts with a directory")
	}
	for ancestor := path.Dir(name); ancestor != "."; ancestor = path.Dir(ancestor) {
		if _, exists := files[ancestor]; exists {
			return errors.New("upload path conflicts with a file")
		}
	}
	newDirs := 0
	for ancestor := path.Dir(name); ancestor != "."; ancestor = path.Dir(ancestor) {
		if _, exists := dirs[ancestor]; !exists {
			newDirs++
		}
	}
	if len(dirs)+newDirs > maxDirs {
		return errTooManyDirectories
	}
	for ancestor := path.Dir(name); ancestor != "."; ancestor = path.Dir(ancestor) {
		dirs[ancestor] = struct{}{}
	}
	files[name] = struct{}{}
	return nil
}

func syncTreeDirs(root string) error {
	var dirs []string
	if err := filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			dirs = append(dirs, filePath)
		}
		return nil
	}); err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := syncDir(dirs[i]); err != nil {
			return err
		}
	}
	return nil
}

func isMaxBytesError(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.As(err, &maxBytesErr)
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
