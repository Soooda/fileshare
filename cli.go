package main

import (
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const defaultBaseURL = "http://localhost:8080"

type cliConfig struct {
	root    string
	baseURL string
}

type globalOptions struct {
	root    string
	baseURL string
	rest    []string
}

type downloadFlagSet struct {
	fs       *flag.FlagSet
	ttl      *string
	maxTotal *string
}

type uploadFlagSet struct {
	fs       *flag.FlagSet
	ttl      *string
	maxFile  *string
	maxFiles *int
	maxTotal *string
	minFree  *string
}

type modeRootFlagSet struct {
	fs   *flag.FlagSet
	mode *string
	root *string
}

type purgeCLIFlagSet struct {
	fs             *flag.FlagSet
	mode           *string
	root           *string
	includeRevoked *bool
	apply          *bool
}

type cleanupFlagSet struct {
	fs   *flag.FlagSet
	root *string
}

func newDownloadFlagSet() *downloadFlagSet {
	fs := flag.NewFlagSet("share-download", flag.ContinueOnError)
	return &downloadFlagSet{
		fs:       fs,
		ttl:      fs.String("ttl", "24h", "share lifetime"),
		maxTotal: fs.String("max-total-size", "", "maximum total size"),
	}
}

func newUploadFlagSet() *uploadFlagSet {
	fs := flag.NewFlagSet("share-upload", flag.ContinueOnError)
	return &uploadFlagSet{
		fs:       fs,
		ttl:      fs.String("ttl", "24h", "share lifetime"),
		maxFile:  fs.String("max-file-size", "1GiB", "maximum size per file"),
		maxFiles: fs.Int("max-files", defaultMaxFiles, "maximum file count"),
		maxTotal: fs.String("max-total-size", "10GiB", "maximum total size"),
		minFree:  fs.String("min-free", "20GiB", "free-space reserve (0 disables)"),
	}
}

func newModeRootFlagSet(name, defaultMode string) *modeRootFlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	return &modeRootFlagSet{
		fs:   fs,
		mode: fs.String("mode", defaultMode, "share mode: download or upload"),
		root: fs.String("root", "", "data directory (defaults to the mode environment or portable path)"),
	}
}

func newPurgeCLIFlagSet() *purgeCLIFlagSet {
	fs := flag.NewFlagSet("purge-expired", flag.ContinueOnError)
	return &purgeCLIFlagSet{
		fs:             fs,
		mode:           fs.String("mode", "upload", "share mode: download or upload"),
		root:           fs.String("root", "", "data directory (defaults to the mode environment or portable path)"),
		includeRevoked: fs.Bool("include-revoked", false, "include non-expired revoked shares"),
		apply:          fs.Bool("apply", false, "permanently delete eligible shares"),
	}
}

func newCleanupFlagSet() *cleanupFlagSet {
	fs := flag.NewFlagSet("cleanup", flag.ContinueOnError)
	return &cleanupFlagSet{
		fs:   fs,
		root: fs.String("root", "", "data directory (required)"),
	}
}

func resolveCLIConfig(mode string) (cliConfig, error) {
	root, err := resolveRoot(mode)
	if err != nil {
		return cliConfig{}, err
	}
	baseURL, err := resolveBaseURL(mode)
	if err != nil {
		return cliConfig{}, err
	}
	return cliConfig{root: root, baseURL: baseURL}, nil
}

func resolveRoot(mode string) (string, error) {
	if mode != "download" && mode != "upload" {
		return "", errInvalidMode
	}
	if root := strings.TrimSpace(os.Getenv("FILESHARE_" + strings.ToUpper(mode) + "_ROOT")); root != "" {
		return root, nil
	}
	return defaultDataRoot(mode)
}

func resolveBaseURL(mode string) (string, error) {
	if mode != "download" && mode != "upload" {
		return "", errInvalidMode
	}
	value := strings.TrimSpace(os.Getenv("FILESHARE_" + strings.ToUpper(mode) + "_BASE_URL"))
	if value == "" {
		value = defaultBaseURL
	}
	return normalizeBaseURL(value)
}

func defaultDataRoot(mode string) (string, error) {
	if mode != "download" && mode != "upload" {
		return "", errInvalidMode
	}
	base := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if base == "" || !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if strings.TrimSpace(home) == "" {
			return "", errors.New("home directory is empty")
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "fileshare", mode+"s"), nil
}

func normalizeBaseURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	u, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid base URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("base URL must use http or https")
	}
	if u.Host == "" {
		return "", errors.New("base URL must include a host")
	}
	if u.User != nil {
		return "", errors.New("base URL must not include credentials")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("base URL must not include a query or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("base URL must not include a path")
	}
	return strings.TrimRight(value, "/"), nil
}

func parseGlobalOptions(args []string, mode string) (globalOptions, error) {
	if mode != "download" && mode != "upload" {
		return globalOptions{}, errInvalidMode
	}
	opts := globalOptions{}
	for len(args) > 0 {
		switch args[0] {
		case "--root":
			if len(args) < 2 {
				return opts, errors.New("--root requires a value")
			}
			if strings.TrimSpace(args[1]) == "" {
				return opts, errors.New("--root must not be empty")
			}
			opts.root = args[1]
			args = args[2:]
		case "--base-url":
			if len(args) < 2 {
				return opts, errors.New("--base-url requires a value")
			}
			if strings.TrimSpace(args[1]) == "" {
				return opts, errors.New("--base-url must not be empty")
			}
			opts.baseURL = args[1]
			args = args[2:]
		default:
			opts.rest = args
			args = nil
		}
	}
	if opts.root == "" {
		root, err := resolveRoot(mode)
		if err != nil {
			return opts, err
		}
		opts.root = root
	}
	if opts.baseURL != "" {
		baseURL, err := normalizeBaseURL(opts.baseURL)
		if err != nil {
			return opts, err
		}
		opts.baseURL = baseURL
	}
	return opts, nil
}

func (opts *globalOptions) ensureBaseURL(mode string) error {
	if opts.baseURL != "" {
		return nil
	}
	baseURL, err := resolveBaseURL(mode)
	if err != nil {
		return err
	}
	opts.baseURL = baseURL
	return nil
}

func downloadCLI(args []string) error {
	if request, ok := creationHelpRequest(args, "download"); ok {
		return request
	}
	opts, err := parseGlobalOptions(args, "download")
	if err != nil {
		return err
	}
	if len(opts.rest) > 0 {
		switch opts.rest[0] {
		case "list":
			if len(opts.rest) != 1 {
				return errors.New("usage: share-download list")
			}
			return listShares(opts.root, "download")
		case "revoke":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-download revoke TOKEN")
			}
			return revokeShare(opts.root, opts.rest[1])
		case "purge-expired":
			return purgeExpiredCLI(opts.root, "download", opts.rest[1:])
		}
	}
	if err := opts.ensureBaseURL("download"); err != nil {
		return err
	}
	return createDownloadCLI(opts)
}

func uploadCLI(args []string) error {
	if request, ok := creationHelpRequest(args, "upload"); ok {
		return request
	}
	opts, err := parseGlobalOptions(args, "upload")
	if err != nil {
		return err
	}
	if len(opts.rest) > 0 {
		switch opts.rest[0] {
		case "list":
			if len(opts.rest) != 1 {
				return errors.New("usage: share-upload list")
			}
			return listShares(opts.root, "upload")
		case "path":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload path TOKEN")
			}
			return printSharePath(opts.root, opts.rest[1])
		case "files":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload files TOKEN")
			}
			return listUploadFiles(opts.root, opts.rest[1])
		case "revoke":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload revoke TOKEN")
			}
			return revokeShare(opts.root, opts.rest[1])
		case "purge-expired":
			return purgeExpiredCLI(opts.root, "upload", opts.rest[1:])
		}
	}
	if err := opts.ensureBaseURL("upload"); err != nil {
		return err
	}
	return createUploadCLI(opts)
}

func createDownloadCLI(opts globalOptions) error {
	flags := newDownloadFlagSet()
	if err := parseCommandFlags(flags.fs, opts.rest, "download"); err != nil {
		return err
	}
	paths := flags.fs.Args()
	if len(paths) == 0 {
		return errors.New("usage: share-download [--root DIR] [--base-url URL] [--ttl DURATION] [--max-total-size SIZE] FILE_OR_DIR...")
	}
	ttl, err := parseTTL(*flags.ttl)
	if err != nil {
		return err
	}
	var maxTotal int64
	if *flags.maxTotal != "" {
		maxTotal, err = parseSize(*flags.maxTotal)
		if err != nil {
			return err
		}
	}
	shareURL, err := createDownloadShare(opts.root, opts.baseURL, ttl, maxTotal, paths)
	if err != nil {
		return err
	}
	fmt.Println(shareURL)
	return nil
}

func createUploadCLI(opts globalOptions) error {
	flags := newUploadFlagSet()
	if err := parseCommandFlags(flags.fs, opts.rest, "upload"); err != nil {
		return err
	}
	if flags.fs.NArg() != 0 {
		return errors.New("usage: share-upload [--root DIR] [--base-url URL] [--ttl DURATION] [--max-file-size SIZE] [--max-files COUNT] [--max-total-size SIZE] [--min-free SIZE]")
	}
	ttl, err := parseTTL(*flags.ttl)
	if err != nil {
		return err
	}
	maxFile, err := parseSize(*flags.maxFile)
	if err != nil {
		return err
	}
	maxTotal, err := parseSize(*flags.maxTotal)
	if err != nil {
		return err
	}
	minFree, err := parseSize(*flags.minFree)
	if *flags.minFree == "0" {
		minFree, err = 0, nil
	}
	if err != nil {
		return err
	}
	if *flags.maxFiles <= 0 || *flags.maxFiles > maxShareFiles {
		return fmt.Errorf("--max-files must be between 1 and %d", maxShareFiles)
	}
	if maxFile > maxTotal {
		return errors.New("--max-file-size cannot exceed --max-total-size")
	}
	shareURL, err := createUploadShare(opts.root, opts.baseURL, ttl, maxFile, *flags.maxFiles, maxTotal, minFree)
	if err != nil {
		return err
	}
	fmt.Println(shareURL)
	return nil
}

func listCLI(args []string) error {
	flags := newModeRootFlagSet("list", "download")
	if err := parseCommandFlags(flags.fs, args, "list"); err != nil {
		return err
	}
	if flags.fs.NArg() != 0 {
		return errors.New("usage: fileshare list [--mode download|upload] [--root DIR]")
	}
	if *flags.root == "" {
		resolved, err := resolveRoot(*flags.mode)
		if err != nil {
			return err
		}
		*flags.root = resolved
	}
	return listShares(*flags.root, *flags.mode)
}

func pathCLI(args []string) error {
	flags := newModeRootFlagSet("path", "upload")
	if err := parseCommandFlags(flags.fs, args, "path"); err != nil {
		return err
	}
	if flags.fs.NArg() != 1 {
		return errors.New("usage: fileshare path [--mode download|upload] [--root DIR] TOKEN")
	}
	if *flags.root == "" {
		resolved, err := resolveRoot(*flags.mode)
		if err != nil {
			return err
		}
		*flags.root = resolved
	}
	return printSharePath(*flags.root, flags.fs.Arg(0))
}

func revokeCLI(args []string) error {
	flags := newModeRootFlagSet("revoke", "upload")
	if err := parseCommandFlags(flags.fs, args, "revoke"); err != nil {
		return err
	}
	if flags.fs.NArg() != 1 {
		return errors.New("usage: fileshare revoke [--mode download|upload] [--root DIR] TOKEN")
	}
	if *flags.root == "" {
		resolved, err := resolveRoot(*flags.mode)
		if err != nil {
			return err
		}
		*flags.root = resolved
	}
	return revokeShare(*flags.root, flags.fs.Arg(0))
}

func purgeCLI(args []string) error {
	flags := newPurgeCLIFlagSet()
	if err := parseCommandFlags(flags.fs, args, "purge-expired"); err != nil {
		return err
	}
	if flags.fs.NArg() != 0 {
		return errors.New("usage: fileshare purge-expired [--mode download|upload] [--root DIR] [--include-revoked] [--apply]")
	}
	if *flags.root == "" {
		resolved, err := resolveRoot(*flags.mode)
		if err != nil {
			return err
		}
		*flags.root = resolved
	}
	return purgeExpired(*flags.root, *flags.mode, *flags.includeRevoked, *flags.apply)
}

func cleanupCLI(args []string) error {
	flags := newCleanupFlagSet()
	if err := parseCommandFlags(flags.fs, args, "cleanup"); err != nil {
		return err
	}
	if *flags.root == "" || flags.fs.NArg() != 0 {
		return errors.New("usage: fileshare cleanup --root DIR")
	}
	return cleanupTemporary(*flags.root)
}
