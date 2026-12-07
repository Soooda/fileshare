package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

type purgeFlagSet struct {
	fs             *flag.FlagSet
	includeRevoked *bool
	apply          *bool
}

func newPurgeFlagSet() *purgeFlagSet {
	fs := flag.NewFlagSet("purge-expired", flag.ContinueOnError)
	return &purgeFlagSet{
		fs:             fs,
		includeRevoked: fs.Bool("include-revoked", false, "include non-expired revoked shares"),
		apply:          fs.Bool("apply", false, "permanently delete eligible shares"),
	}
}

func purgeExpiredCLI(root, mode string, args []string) error {
	flags := newPurgeFlagSet()
	command := mode + " purge-expired"
	if err := parseCommandFlags(flags.fs, args, command); err != nil {
		return err
	}
	if flags.fs.NArg() != 0 {
		return errors.New("usage: purge-expired [--include-revoked] [--apply]")
	}
	return purgeExpired(root, mode, *flags.includeRevoked, *flags.apply)
}

func listShares(root, mode string) error {
	if mode != "download" && mode != "upload" {
		return errInvalidMode
	}
	store, err := NewStore(root, mode)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(store.sharesDir())
	if err != nil {
		return err
	}
	tokens := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && validToken(entry.Name()) {
			tokens = append(tokens, entry.Name())
		}
	}
	sort.Strings(tokens)
	now := time.Now().UTC()
	fmt.Printf("TOKEN\tSTATE\tEXPIRES\tFILES\tSIZE\n")
	for _, token := range tokens {
		dir := filepath.Join(store.sharesDir(), token)
		lock, locked, err := tryLockShare(dir, false)
		if err != nil {
			fmt.Printf("%s\tbusy\t-\t-\t-\n", token)
			continue
		}
		if !locked {
			fmt.Printf("%s\tbusy\t-\t-\t-\n", token)
			continue
		}
		meta, err := loadMeta(dir)
		unlockShare(lock)
		if err != nil {
			fmt.Printf("%s\tinvalid\t-\t-\t-\n", token)
			continue
		}
		fmt.Printf("%s\t%s\t%s\t%d\t%s\n", token, shareState(meta, now), meta.ExpiresAt.Format(time.RFC3339), len(meta.Files), humanBytes(totalSize(meta.Files)))
	}
	return nil
}

func printSharePath(root, token string) error {
	if !validToken(token) {
		return errInvalidToken
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	fmt.Println(filepath.Join(abs, "shares", token))
	return nil
}

func listUploadFiles(root, token string) error {
	if !validToken(token) {
		return errInvalidToken
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(abs, "shares", token)
	lock, locked, err := tryLockShare(dir, false)
	if err != nil {
		return err
	}
	if !locked {
		return errShareBusy
	}
	defer unlockShare(lock)
	meta, err := loadMeta(dir)
	if err != nil {
		return err
	}
	if meta.Mode != "upload" {
		return errInvalidMode
	}
	fmt.Printf("KIND\tPATH\tSIZE\n")
	for _, file := range meta.Files {
		payload, err := uploadPayloadPath(dir, file)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(dir, payload)
		if err != nil {
			return err
		}
		kind := "legacy"
		if file.Batch != "" {
			kind = "batch"
		}
		fmt.Printf("%s\t%s\t%s\n", kind, escapeTerminalPath(filepath.ToSlash(relative)), humanBytes(file.Size))
	}
	return nil
}

func escapeTerminalPath(value string) string {
	var escaped strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			fmt.Fprintf(&escaped, `\u%04x`, r)
			continue
		}
		escaped.WriteRune(r)
	}
	return escaped.String()
}

func revokeShare(root, token string) error {
	if !validToken(token) {
		return errInvalidToken
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	store := &Store{Root: abs}
	dir := filepath.Join(store.sharesDir(), token)
	lock, locked, err := tryLockShare(dir, true)
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("share is busy; retry after the active transfer finishes")
	}
	defer unlockShare(lock)
	meta, err := loadMeta(dir)
	if err != nil {
		return err
	}
	if meta.RevokedAt != nil {
		fmt.Println("already revoked")
		return nil
	}
	now := time.Now().UTC()
	meta.RevokedAt = &now
	if err := writeMetaAtomic(dir, meta); err != nil {
		return err
	}
	fmt.Println("revoked")
	return nil
}

func purgeExpired(root, mode string, includeRevoked, apply bool) error {
	if mode != "download" && mode != "upload" {
		return errInvalidMode
	}
	store, err := NewStore(root, mode)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(store.sharesDir())
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, entry := range entries {
		if !entry.IsDir() || !validToken(entry.Name()) {
			continue
		}
		dir := filepath.Join(store.sharesDir(), entry.Name())
		lock, locked, err := tryLockShare(dir, true)
		if err != nil {
			fmt.Printf("%s\tbusy\n", entry.Name())
			continue
		}
		if !locked {
			fmt.Printf("%s\tbusy\n", entry.Name())
			continue
		}
		meta, err := loadMeta(dir)
		if err != nil {
			unlockShare(lock)
			fmt.Printf("%s\tinvalid\n", entry.Name())
			continue
		}
		eligible := !now.Before(meta.ExpiresAt) || (includeRevoked && meta.RevokedAt != nil)
		if !eligible {
			unlockShare(lock)
			continue
		}
		if !apply {
			fmt.Printf("%s\twould purge\n", entry.Name())
			unlockShare(lock)
			continue
		}
		trashRoot := filepath.Join(store.Root, ".trash")
		if err := os.MkdirAll(trashRoot, 0o700); err != nil {
			unlockShare(lock)
			return err
		}
		trash := filepath.Join(trashRoot, fmt.Sprintf("%s-%d", entry.Name(), time.Now().UTC().UnixNano()))
		if err := os.Rename(dir, trash); err != nil {
			unlockShare(lock)
			fmt.Printf("%s\trename failed: %v\n", entry.Name(), err)
			continue
		}
		unlockShare(lock)
		if err := os.RemoveAll(trash); err != nil {
			fmt.Printf("%s\tpurge cleanup failed: %v\n", entry.Name(), err)
			continue
		}
		fmt.Printf("%s\tpurged\n", entry.Name())
	}
	return nil
}

func cleanupTemporary(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	sharesDir := filepath.Join(abs, "shares")
	entries, err := os.ReadDir(sharesDir)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-time.Hour)
	var firstErr error
	recordError := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(sharesDir, entry.Name())
		if !validToken(entry.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); err == nil {
			lock, locked, err := tryLockShare(dir, true)
			if err != nil {
				recordError(err)
				continue
			}
			if locked {
				err = cleanupShareTemps(dir, cutoff)
				unlockShare(lock)
				recordError(err)
			}
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		lock, locked, err := tryLockShare(dir, true)
		if err != nil {
			recordError(err)
			continue
		}
		if !locked {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); os.IsNotExist(err) {
			_ = os.RemoveAll(dir)
		}
		unlockShare(lock)
	}
	return firstErr
}

func cleanupShareTemps(shareDir string, cutoff time.Time) error {
	meta, err := loadMeta(shareDir)
	if err != nil {
		return err
	}
	if err := cleanupObjectTemps(shareDir, cutoff); err != nil {
		return err
	}
	return cleanupBatchTemps(shareDir, meta, cutoff)
}

func cleanupObjectTemps(shareDir string, cutoff time.Time) error {
	objectsDir := filepath.Join(shareDir, "objects")
	entries, err := os.ReadDir(objectsDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".tmp-") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(objectsDir, entry.Name()))
	}
	return nil
}

func cleanupBatchTemps(shareDir string, meta ShareMeta, cutoff time.Time) error {
	filesRoot := filepath.Join(shareDir, "files")
	entries, err := os.ReadDir(filesRoot)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	referenced := make(map[string]struct{})
	for _, file := range meta.Files {
		if file.Batch != "" {
			referenced[file.Batch] = struct{}{}
		}
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		temporary := strings.HasPrefix(name, ".tmp-")
		_, inUse := referenced[name]
		if !temporary && (!validObjectID(name) || inUse) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(filesRoot, name))
	}
	return nil
}
