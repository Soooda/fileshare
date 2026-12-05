package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	schemaVersion = 1

	defaultTTL         = 24 * time.Hour
	defaultMaxFileSize = int64(1 << 30)
	defaultMaxFiles    = 100
	defaultMaxTotal    = int64(10 << 30)
	defaultMinFree     = int64(20 << 30)

	maxShareFiles = 10000
)

var (
	tokenPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	objectPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)
	durationPattern = regexp.MustCompile(`^([0-9]+)([mhdw])$`)
	sizePattern     = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*([KMGT]?I?B)?$`)
)

var (
	errInvalidToken = errors.New("invalid share token")
	errInvalidMode  = errors.New("invalid share mode")
)

type FileMeta struct {
	Object  string    `json:"object"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

type ShareMeta struct {
	Version      int        `json:"version"`
	Mode         string     `json:"mode"`
	Token        string     `json:"token"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	MaxFileSize  int64      `json:"max_file_size,omitempty"`
	MaxFiles     int        `json:"max_files,omitempty"`
	MaxTotalSize int64      `json:"max_total_size"`
	MinFree      int64      `json:"min_free,omitempty"`
	Files        []FileMeta `json:"files,omitempty"`
}

type Store struct {
	Root string
	Mode string
}

func NewStore(root, mode string) (*Store, error) {
	if mode != "download" && mode != "upload" {
		return nil, errInvalidMode
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(abs, "shares"), 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(filepath.Join(abs, "shares"), 0o700); err != nil {
		return nil, err
	}
	return &Store{Root: abs, Mode: mode}, nil
}

func (s *Store) sharesDir() string {
	return filepath.Join(s.Root, "shares")
}

func validToken(token string) bool {
	return tokenPattern.MatchString(token)
}

func validObjectID(id string) bool {
	return objectPattern.MatchString(id)
}

func (s *Store) shareDir(token string) (string, error) {
	if !validToken(token) {
		return "", errInvalidToken
	}
	return filepath.Join(s.sharesDir(), token), nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func randomObjectID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func allocateShareDir(s *Store, meta *ShareMeta) (string, error) {
	for i := 0; i < 16; i++ {
		token, err := randomToken()
		if err != nil {
			return "", err
		}
		dir := filepath.Join(s.sharesDir(), token)
		if err := os.Mkdir(dir, 0o700); err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		if err := os.Mkdir(filepath.Join(dir, "objects"), 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		lock, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		_ = lock.Close()
		meta.Token = token
		return dir, nil
	}
	return "", errors.New("could not allocate a unique share token")
}

func loadMeta(dir string) (ShareMeta, error) {
	var meta ShareMeta
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, err
	}
	if meta.Version != schemaVersion {
		return meta, errors.New("unsupported metadata version")
	}
	if meta.Mode != "download" && meta.Mode != "upload" {
		return meta, errInvalidMode
	}
	if !validToken(meta.Token) || filepath.Base(dir) != meta.Token {
		return meta, errors.New("metadata token does not match directory")
	}
	if meta.ExpiresAt.IsZero() || meta.CreatedAt.IsZero() {
		return meta, errors.New("metadata is missing timestamps")
	}
	if meta.Mode == "upload" && (meta.MaxFileSize <= 0 || meta.MaxFiles <= 0 || meta.MaxTotalSize <= 0) {
		return meta, errors.New("upload metadata is missing limits")
	}
	for _, file := range meta.Files {
		if !validObjectID(file.Object) || file.Name == "" || file.Size < 0 {
			return meta, errors.New("metadata contains an invalid file entry")
		}
	}
	return meta, nil
}

func writeMetaAtomic(dir string, meta ShareMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".meta-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(dir, "meta.json"))
}

func lockShare(dir string, exclusive bool) (*os.File, error) {
	f, locked, err := lockShareMode(dir, exclusive, false)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, errors.New("share is busy")
	}
	return f, nil
}

func tryLockShare(dir string, exclusive bool) (*os.File, bool, error) {
	return lockShareMode(dir, exclusive, true)
}

func lockShareMode(dir string, exclusive, nonblocking bool) (*os.File, bool, error) {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if nonblocking {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return f, true, nil
}

func unlockShare(f *os.File) {
	if f == nil {
		return
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}

func shareState(meta ShareMeta, now time.Time) string {
	if meta.RevokedAt != nil {
		return "revoked"
	}
	if !now.Before(meta.ExpiresAt) {
		return "expired"
	}
	return "active"
}

func shareActive(meta ShareMeta, now time.Time) bool {
	return shareState(meta, now) == "active"
}

func totalSize(files []FileMeta) int64 {
	var total int64
	for _, file := range files {
		total += file.Size
	}
	return total
}

func objectPath(dir, object string) (string, error) {
	if !validObjectID(object) {
		return "", errors.New("invalid object ID")
	}
	return filepath.Join(dir, "objects", object), nil
}

func copyRegularFile(src, dst string, modTime time.Time) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, errors.New("source is not a regular file")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".file-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	n, copyErr := io.Copy(tmp, in)
	if copyErr != nil {
		_ = tmp.Close()
		return 0, copyErr
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(tmpName, modTime, modTime); err != nil {
			return 0, err
		}
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return 0, err
	}
	return n, nil
}

func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			b.WriteRune('_')
			continue
		}
		if strings.ContainsRune(`<>:"/\\|?*`, r) {
			b.WriteRune('_')
			continue
		}
		b.WriteRune(r)
	}
	name = strings.TrimSpace(strings.TrimRight(b.String(), ". "))
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	upper := strings.ToUpper(strings.TrimSuffix(name, "."))
	base := strings.SplitN(upper, ".", 2)[0]
	reserved := base == "CON" || base == "PRN" || base == "AUX" || base == "NUL"
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		if n, err := strconv.Atoi(base[3:]); err == nil && n >= 1 && n <= 9 {
			reserved = true
		}
	}
	if reserved {
		name = "_" + name
	}
	return truncateUTF8(name, 255)
}

func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for len(s) > max {
		_, size := utf8.DecodeLastRuneInString(s)
		if size == 0 {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

func sanitizeDisplayPath(name string) (string, error) {
	name = filepath.ToSlash(name)
	name = path.Clean(name)
	if name == "." || name == "" || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
		return "", errors.New("unsafe display path")
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("unsafe display path component")
		}
		parts[i] = sanitizeFilename(part)
	}
	return strings.Join(parts, "/"), nil
}

func parseTTL(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("TTL cannot be empty")
	}
	if d, err := time.ParseDuration(value); err == nil {
		if d <= 0 {
			return 0, errors.New("TTL must be positive")
		}
		return d, nil
	}
	m := durationPattern.FindStringSubmatch(value)
	if m == nil {
		return 0, fmt.Errorf("invalid TTL %q", value)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("TTL must be positive")
	}
	var unit time.Duration
	switch m[2] {
	case "m":
		unit = time.Minute
	case "h":
		unit = time.Hour
	case "d":
		unit = 24 * time.Hour
	case "w":
		unit = 7 * 24 * time.Hour
	}
	if n > int64((1<<63-1)/unit) {
		return 0, errors.New("TTL is too large")
	}
	return time.Duration(n) * unit, nil
}

func parseSize(value string) (int64, error) {
	value = strings.TrimSpace(strings.ToUpper(value))
	m := sizePattern.FindStringSubmatch(value)
	if m == nil {
		return 0, fmt.Errorf("invalid size %q", value)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil || n <= 0 {
		return 0, errors.New("size must be positive")
	}
	unit := m[2]
	multiplier := float64(1)
	switch unit {
	case "KB":
		multiplier = 1000
	case "MB":
		multiplier = 1000 * 1000
	case "GB":
		multiplier = 1000 * 1000 * 1000
	case "TB":
		multiplier = 1000 * 1000 * 1000 * 1000
	case "KIB":
		multiplier = 1 << 10
	case "MIB":
		multiplier = 1 << 20
	case "GIB":
		multiplier = 1 << 30
	case "TIB":
		multiplier = 1 << 40
	}
	result := n * multiplier
	if result > float64(1<<63-1) {
		return 0, errors.New("size is too large")
	}
	return int64(result), nil
}

func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	value := float64(n)
	idx := -1
	for value >= 1024 && idx < len(units)-1 {
		value /= 1024
		idx++
	}
	return fmt.Sprintf("%.1f %s", value, units[idx])
}
