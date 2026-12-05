package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sourceFile struct {
	Path    string
	Name    string
	Size    int64
	ModTime time.Time
}

func createDownloadShare(root, baseURL string, ttl time.Duration, maxTotal int64, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("at least one file or directory is required")
	}
	files, err := collectSourceFiles(paths)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New("no regular files found")
	}
	if len(files) > maxShareFiles {
		return "", fmt.Errorf("too many files (maximum %d)", maxShareFiles)
	}
	var total int64
	for _, file := range files {
		total += file.Size
	}
	if maxTotal > 0 && total > maxTotal {
		return "", fmt.Errorf("selected files total %s, exceeding limit %s", humanBytes(total), humanBytes(maxTotal))
	}
	store, err := NewStore(root, "download")
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	meta := ShareMeta{
		Version:      schemaVersion,
		Mode:         "download",
		CreatedAt:    now,
		ExpiresAt:    now.Add(ttl),
		MaxTotalSize: total,
		Files:        make([]FileMeta, 0, len(files)),
	}
	dir, err := allocateShareDir(store, &meta)
	if err != nil {
		return "", err
	}
	lock, err := lockShare(dir, true)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	defer unlockShare(lock)
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(dir)
		}
	}()
	for _, file := range files {
		object, err := randomObjectID()
		if err != nil {
			return "", err
		}
		objectDir := filepath.Join(dir, "objects", object)
		if err := os.Mkdir(objectDir, 0o700); err != nil {
			return "", err
		}
		size, err := copyRegularFile(file.Path, filepath.Join(objectDir, "blob"), file.ModTime)
		if err != nil {
			return "", err
		}
		if size != file.Size {
			return "", errors.New("source file changed while it was being copied")
		}
		meta.Files = append(meta.Files, FileMeta{Object: object, Name: file.Name, Size: size, ModTime: file.ModTime})
	}
	if err := writeMetaAtomic(dir, meta); err != nil {
		return "", err
	}
	committed = true
	return strings.TrimRight(baseURL, "/") + "/s/" + meta.Token, nil
}

func collectSourceFiles(paths []string) ([]sourceFile, error) {
	var files []sourceFile
	seen := make(map[string]int)
	for _, top := range paths {
		info, err := os.Lstat(top)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symlinks are not supported: %s", top)
		}
		add := func(filePath, display string, info fs.FileInfo) error {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("not a regular file: %s", filePath)
			}
			safe, err := sanitizeDisplayPath(display)
			if err != nil {
				return err
			}
			seen[safe]++
			if seen[safe] > 1 {
				safe = fmt.Sprintf("%s (%d)", safe, seen[safe])
			}
			files = append(files, sourceFile{Path: filePath, Name: safe, Size: info.Size(), ModTime: info.ModTime()})
			return nil
		}
		if info.Mode().IsRegular() {
			if err := add(top, filepath.Base(top), info); err != nil {
				return nil, err
			}
			continue
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("unsupported file type: %s", top)
		}
		err = filepath.WalkDir(top, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlinks are not supported: %s", filePath)
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(top, filePath)
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return add(filePath, rel, info)
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet, http.MethodHead)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/s/")
	parts := strings.Split(rest, "/")
	if len(parts) == 1 && validToken(parts[0]) {
		s.serveDownloadPage(w, r, parts[0])
		return
	}
	if len(parts) == 2 && validToken(parts[0]) && parts[1] == "archive.zip" {
		s.serveDownloadZip(w, r, parts[0])
		return
	}
	if len(parts) == 3 && validToken(parts[0]) && parts[1] == "f" {
		index, err := strconv.Atoi(parts[2])
		if err != nil {
			notFound(w)
			return
		}
		s.serveDownloadFile(w, r, parts[0], index)
		return
	}
	notFound(w)
}

func (s *Server) openActiveDownload(token string) (ShareMeta, string, func(), error) {
	dir, err := s.store.shareDir(token)
	if err != nil {
		return ShareMeta{}, "", func() {}, err
	}
	lock, locked, err := tryLockShare(dir, false)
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
	if meta.Mode != "download" || !shareActive(meta, time.Now().UTC()) {
		unlockShare(lock)
		return ShareMeta{}, "", func() {}, errors.New("share is not available")
	}
	return meta, dir, func() { unlockShare(lock) }, nil
}

func (s *Server) serveDownloadPage(w http.ResponseWriter, r *http.Request, token string) {
	meta, _, unlock, err := s.openActiveDownload(token)
	if err != nil {
		notFound(w)
		return
	}
	defer unlock()
	type fileView struct {
		Index int
		Name  string
		Size  string
	}
	files := make([]fileView, 0, len(meta.Files))
	for i, file := range meta.Files {
		files = append(files, fileView{Index: i, Name: file.Name, Size: humanBytes(file.Size)})
	}
	renderHTML(w, "download.html", map[string]any{
		"Token":     token,
		"Files":     files,
		"ExpiresAt": meta.ExpiresAt,
	})
}

func (s *Server) serveDownloadFile(w http.ResponseWriter, r *http.Request, token string, index int) {
	meta, dir, unlock, err := s.openActiveDownload(token)
	if err != nil {
		notFound(w)
		return
	}
	defer unlock()
	if index < 0 || index >= len(meta.Files) {
		notFound(w)
		return
	}
	file := meta.Files[index]
	objectDir, err := objectPath(dir, file.Object)
	if err != nil {
		notFound(w)
		return
	}
	filePath := filepath.Join(objectDir, "blob")
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		notFound(w)
		return
	}
	f, err := os.Open(filePath)
	if err != nil {
		notFound(w)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", contentDisposition(file.Name))
	http.ServeContent(w, r, file.Name, file.ModTime, f)
}

func (s *Server) serveDownloadZip(w http.ResponseWriter, r *http.Request, token string) {
	meta, dir, unlock, err := s.openActiveDownload(token)
	if err != nil {
		notFound(w)
		return
	}
	defer unlock()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("files.zip"))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	zw := zip.NewWriter(w)
	for _, file := range meta.Files {
		objectDir, err := objectPath(dir, file.Object)
		if err != nil {
			_ = zw.Close()
			return
		}
		f, err := os.Open(filepath.Join(objectDir, "blob"))
		if err != nil {
			_ = zw.Close()
			return
		}
		header := &zip.FileHeader{Name: file.Name, Method: zip.Store}
		header.SetModTime(file.ModTime)
		entry, err := zw.CreateHeader(header)
		if err != nil {
			_ = f.Close()
			_ = zw.Close()
			return
		}
		_, copyErr := io.Copy(entry, f)
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil {
			_ = zw.Close()
			return
		}
	}
	_ = zw.Close()
}

func contentDisposition(name string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}

func logDownloadError(err error) {
	if err != nil {
		log.Printf("download error: %v", err)
	}
}
