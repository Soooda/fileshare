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
	opts, err := parseGlobalOptions(args, "download")
	if err != nil {
		return err
	}
	if len(opts.rest) > 0 {
		switch opts.rest[0] {
		case "list":
			return listShares(opts.root, "download")
		case "revoke":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-download revoke <token>")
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
	opts, err := parseGlobalOptions(args, "upload")
	if err != nil {
		return err
	}
	if len(opts.rest) > 0 {
		switch opts.rest[0] {
		case "list":
			return listShares(opts.root, "upload")
		case "path":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload path <token>")
			}
			return printSharePath(opts.root, opts.rest[1])
		case "files":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload files <token>")
			}
			return listUploadFiles(opts.root, opts.rest[1])
		case "revoke":
			if len(opts.rest) != 2 {
				return errors.New("usage: share-upload revoke <token>")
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
	fs := flag.NewFlagSet("share-download", flag.ContinueOnError)
	ttlValue := fs.String("ttl", "24h", "share lifetime")
	maxTotalValue := fs.String("max-total-size", "", "optional maximum total size")
	if err := fs.Parse(opts.rest); err != nil {
		return err
	}
	paths := fs.Args()
	if len(paths) == 0 {
		return errors.New("usage: share-download [--root DIR] [--base-url URL] [--ttl 24h] [--max-total-size SIZE] file-or-directory...")
	}
	ttl, err := parseTTL(*ttlValue)
	if err != nil {
		return err
	}
	var maxTotal int64
	if *maxTotalValue != "" {
		maxTotal, err = parseSize(*maxTotalValue)
		if err != nil {
			return err
		}
	}
	url, err := createDownloadShare(opts.root, opts.baseURL, ttl, maxTotal, paths)
	if err != nil {
		return err
	}
	fmt.Println(url)
	return nil
}

func createUploadCLI(opts globalOptions) error {
	fs := flag.NewFlagSet("share-upload", flag.ContinueOnError)
	ttlValue := fs.String("ttl", "24h", "share lifetime")
	maxFileValue := fs.String("max-file-size", "1GiB", "maximum size per file")
	maxFiles := fs.Int("max-files", defaultMaxFiles, "maximum files per share")
	maxTotalValue := fs.String("max-total-size", "10GiB", "maximum total size per share")
	minFreeValue := fs.String("min-free", "20GiB", "free space reserve")
	if err := fs.Parse(opts.rest); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: share-upload [--root DIR] [--base-url URL] [--ttl 24h] [--max-file-size 1GiB] [--max-files 100] [--max-total-size 10GiB] [--min-free 20GiB]")
	}
	ttl, err := parseTTL(*ttlValue)
	if err != nil {
		return err
	}
	maxFile, err := parseSize(*maxFileValue)
	if err != nil {
		return err
	}
	maxTotal, err := parseSize(*maxTotalValue)
	if err != nil {
		return err
	}
	minFree, err := parseSize(*minFreeValue)
	if *minFreeValue == "0" {
		minFree, err = 0, nil
	}
	if err != nil {
		return err
	}
	if *maxFiles <= 0 || *maxFiles > maxShareFiles {
		return fmt.Errorf("--max-files must be between 1 and %d", maxShareFiles)
	}
	if maxFile > maxTotal {
		return errors.New("--max-file-size cannot exceed --max-total-size")
	}
	url, err := createUploadShare(opts.root, opts.baseURL, ttl, maxFile, *maxFiles, maxTotal, minFree)
	if err != nil {
		return err
	}
	fmt.Println(url)
	return nil
}

func listCLI(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	mode := fs.String("mode", "download", "download or upload")
	root := fs.String("root", "", "data root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: fileshare list [--mode download|upload] [--root DIR]")
	}
	if *root == "" {
		resolved, err := resolveRoot(*mode)
		if err != nil {
			return err
		}
		*root = resolved
	}
	return listShares(*root, *mode)
}

func pathCLI(args []string) error {
	fs := flag.NewFlagSet("path", flag.ContinueOnError)
	mode := fs.String("mode", "upload", "download or upload")
	root := fs.String("root", "", "data root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: fileshare path [--mode download|upload] [--root DIR] <token>")
	}
	if *root == "" {
		resolved, err := resolveRoot(*mode)
		if err != nil {
			return err
		}
		*root = resolved
	}
	return printSharePath(*root, fs.Arg(0))
}

func revokeCLI(args []string) error {
	fs := flag.NewFlagSet("revoke", flag.ContinueOnError)
	mode := fs.String("mode", "upload", "download or upload")
	root := fs.String("root", "", "data root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: fileshare revoke [--mode download|upload] [--root DIR] <token>")
	}
	if *root == "" {
		resolved, err := resolveRoot(*mode)
		if err != nil {
			return err
		}
		*root = resolved
	}
	return revokeShare(*root, fs.Arg(0))
}

func purgeCLI(args []string) error {
	fs := flag.NewFlagSet("purge-expired", flag.ContinueOnError)
	mode := fs.String("mode", "upload", "download or upload")
	root := fs.String("root", "", "data root")
	includeRevoked := fs.Bool("include-revoked", false, "include revoked shares")
	apply := fs.Bool("apply", false, "permanently delete eligible shares")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: fileshare purge-expired [--mode download|upload] [--root DIR] [--include-revoked] [--apply]")
	}
	if *root == "" {
		resolved, err := resolveRoot(*mode)
		if err != nil {
			return err
		}
		*root = resolved
	}
	return purgeExpired(*root, *mode, *includeRevoked, *apply)
}

func cleanupCLI(args []string) error {
	fs := flag.NewFlagSet("cleanup", flag.ContinueOnError)
	root := fs.String("root", "", "data root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *root == "" || fs.NArg() != 0 {
		return errors.New("usage: fileshare cleanup --root <data-root>")
	}
	return cleanupTemporary(*root)
}
