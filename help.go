package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type helpExample struct {
	Label   string
	Command string
}

type commandSpec struct {
	Summary       string
	Description   []string
	Usage         []string
	Aliases       []string
	Children      []string
	Operands      []string
	Environment   []string
	Notes         []string
	Examples      []helpExample
	Flags         func() *flag.FlagSet
	GlobalOptions bool
	Management    bool
	DefaultLabels map[string]string
}

type helpRequest struct {
	command string
}

func (h helpRequest) Error() string {
	return "help requested"
}

var commandOrder = []string{
	"serve",
	"download",
	"upload",
	"list",
	"path",
	"revoke",
	"purge-expired",
	"cleanup",
	"version",
	"help",
}

var commandSpecs = map[string]*commandSpec{
	"": {
		Summary: "fileshare " + productVersion + " - credential-free private file sharing",
		Description: []string{
			"Create private download links or upload-only collection pages with cryptographically random capability URLs.",
		},
		Usage: []string{
			"fileshare <command> [options]",
			"fileshare help <command> [<subcommand>]",
			"fileshare --help",
		},
		Children: commandOrder,
		Notes: []string{
			"Share URLs are bearer secrets. Send them only to intended recipients and use HTTPS outside local development.",
			"Upload pages expose no listing, preview, download, deletion, or management routes.",
			"purge-expired is a dry run unless --apply is supplied.",
			"Help uses automatic terminal color. Set FILESHARE_COLOR=never to disable it or FILESHARE_COLOR=always to force it.",
		},
		Examples: []helpExample{
			{Label: "Create a download share", Command: "fileshare download ./report.pdf"},
			{Label: "Create an upload-only share", Command: "fileshare upload --ttl 2d"},
			{Label: "Show nested command help", Command: "fileshare help upload files"},
		},
	},
	"serve": {
		Summary: "Run a private download or upload service",
		Description: []string{
			"Start the HTTP service in the foreground. Download and upload modes must use separate data roots.",
		},
		Usage: []string{
			"fileshare serve [--mode download|upload] --root DIR [--addr ADDR]",
		},
		Flags: func() *flag.FlagSet { return newServeFlagSet().fs },
		Notes: []string{
			"--root is required and is not resolved from the mode environment variable.",
			"The default listen address :8080 binds all interfaces; prefer 127.0.0.1 for local or proxied deployments.",
			"GET /healthz returns ok. There is no built-in TLS; use a TLS reverse proxy for non-local deployments.",
		},
		Examples: []helpExample{
			{Label: "Serve download shares locally", Command: "fileshare serve --mode download --root ./data/downloads --addr 127.0.0.1:8080"},
			{Label: "Serve upload shares behind a private listener", Command: "fileshare serve --mode upload --root ./data/uploads --addr 127.0.0.1:8081"},
		},
	},
	"download": {
		Summary: "Create a private download share",
		Description: []string{
			"Copy one or more files or directory trees into a new download share and print its capability URL.",
			"Directories are collected recursively. Symlinks and special files are rejected.",
		},
		Usage: []string{
			"fileshare download [--root DIR] [--base-url URL] [--ttl DURATION] [--max-total-size SIZE] FILE_OR_DIR...",
			"share-download [--root DIR] [--base-url URL] [--ttl DURATION] [--max-total-size SIZE] FILE_OR_DIR...",
		},
		Aliases:       []string{"share-download"},
		Children:      []string{"list", "revoke", "purge-expired"},
		Operands:      []string{"One or more regular files or directories.", "A maximum of 10,000 files may be included in one share."},
		Environment:   []string{"FILESHARE_DOWNLOAD_ROOT", "FILESHARE_DOWNLOAD_BASE_URL", "XDG_DATA_HOME or HOME for the portable default root"},
		Flags:         func() *flag.FlagSet { return newDownloadFlagSet().fs },
		GlobalOptions: true,
		DefaultLabels: map[string]string{"max-total-size": "unlimited"},
		Notes: []string{
			"Files are copied before the URL is returned. The URL is a bearer secret.",
			"TTL accepts positive Go durations such as 90m or 1h30m, or compact values such as 2d and 1w.",
			"Sizes accept decimal or binary units such as 500MB or 5GiB; a missing unit means bytes.",
			"A file named list, revoke, or purge-expired can be passed as ./list, ./revoke, or ./purge-expired.",
		},
		Examples: []helpExample{
			{Label: "Share a single file", Command: "share-download ./report.pdf"},
			{Label: "Share a directory for two days", Command: "fileshare download --ttl 2d ./photos"},
			{Label: "Set an explicit root and public URL", Command: "share-download --root ./data/downloads --base-url https://download.example.test ./report.pdf"},
		},
	},
	"download list": {
		Summary: "List local download shares",
		Usage: []string{
			"fileshare download [--root DIR] list",
			"share-download [--root DIR] list",
		},
		GlobalOptions: true,
		Management:    true,
		Environment:   []string{"FILESHARE_DOWNLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.",
			"States include active, expired, revoked, busy, and invalid. --base-url is not used.",
		},
		Examples: []helpExample{{Label: "List download shares", Command: "share-download list"}},
	},
	"download revoke": {
		Summary: "Revoke a download share while retaining its data",
		Usage: []string{
			"fileshare download [--root DIR] revoke TOKEN",
			"share-download [--root DIR] revoke TOKEN",
		},
		GlobalOptions: true,
		Management:    true,
		Operands:      []string{"TOKEN is the 43-character capability token from a download URL."},
		Environment:   []string{"FILESHARE_DOWNLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Revocation disables access immediately but retains all data. Repeating it is harmless.",
			"--base-url is not used.",
		},
		Examples: []helpExample{{Label: "Revoke a download share", Command: "share-download revoke \"$TOKEN\""}},
	},
	"download purge-expired": {
		Summary: "Preview or permanently purge eligible download shares",
		Usage: []string{
			"fileshare download [--root DIR] purge-expired [--include-revoked] [--apply]",
			"share-download [--root DIR] purge-expired [--include-revoked] [--apply]",
		},
		GlobalOptions: true,
		Management:    true,
		Flags:         func() *flag.FlagSet { return newPurgeFlagSet().fs },
		Environment:   []string{"FILESHARE_DOWNLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.",
			"--apply permanently deletes eligible shares. --base-url is not used.",
		},
		Examples: []helpExample{
			{Label: "Preview expired download shares", Command: "share-download purge-expired"},
			{Label: "Permanently delete expired and revoked download shares", Command: "share-download purge-expired --include-revoked --apply"},
		},
	},
	"upload": {
		Summary: "Create a private upload-only share",
		Description: []string{
			"Create a collection page that accepts files but exposes no listing, preview, download, deletion, or management routes.",
		},
		Usage: []string{
			"fileshare upload [--root DIR] [--base-url URL] [--ttl DURATION] [--max-file-size SIZE] [--max-files COUNT] [--max-total-size SIZE] [--min-free SIZE]",
			"share-upload [--root DIR] [--base-url URL] [--ttl DURATION] [--max-file-size SIZE] [--max-files COUNT] [--max-total-size SIZE] [--min-free SIZE]",
		},
		Aliases:       []string{"share-upload"},
		Children:      []string{"list", "path", "files", "revoke", "purge-expired"},
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "FILESHARE_UPLOAD_BASE_URL", "XDG_DATA_HOME or HOME for the portable default root"},
		Flags:         func() *flag.FlagSet { return newUploadFlagSet().fs },
		GlobalOptions: true,
		Notes: []string{
			"No positional arguments are accepted. Running without options creates an upload share.",
			"--max-files must be between 1 and 10,000. --max-file-size cannot exceed --max-total-size.",
			"Exactly --min-free 0 disables the free-space reserve for the link.",
			"TTL and size syntax match the download command. The printed URL is a bearer secret.",
		},
		Examples: []helpExample{
			{Label: "Create an upload-only share", Command: "share-upload"},
			{Label: "Allow larger files for two days", Command: "share-upload --ttl 2d --max-file-size 5GiB"},
			{Label: "Set an explicit root and public URL", Command: "fileshare upload --root ./data/uploads --base-url https://upload.example.test"},
		},
	},
	"upload list": {
		Summary: "List local upload shares",
		Usage: []string{
			"fileshare upload [--root DIR] list",
			"share-upload [--root DIR] list",
		},
		GlobalOptions: true,
		Management:    true,
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.",
			"States include active, expired, revoked, busy, and invalid. --base-url is not used.",
		},
		Examples: []helpExample{{Label: "List upload shares", Command: "share-upload list"}},
	},
	"upload path": {
		Summary: "Print the local directory for an upload share",
		Usage: []string{
			"fileshare upload [--root DIR] path TOKEN",
			"share-upload [--root DIR] path TOKEN",
		},
		GlobalOptions: true,
		Management:    true,
		Operands:      []string{"TOKEN is the 43-character capability token from an upload URL."},
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Prints the absolute share directory and works for expired or revoked shares. --base-url is not used.",
		},
		Examples: []helpExample{{Label: "Print an upload share directory", Command: "share-upload path \"$TOKEN\""}},
	},
	"upload files": {
		Summary: "List retained payloads inside an upload share",
		Usage: []string{
			"fileshare upload [--root DIR] files TOKEN",
			"share-upload [--root DIR] files TOKEN",
		},
		GlobalOptions: true,
		Management:    true,
		Operands:      []string{"TOKEN is the 43-character capability token from an upload URL."},
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Output is TSV with KIND, PATH, and SIZE columns. KIND is batch or legacy.",
			"Paths are relative to the share directory. Expired and revoked shares remain listable. --base-url is not used.",
		},
		Examples: []helpExample{{Label: "List uploaded payload paths", Command: "share-upload files \"$TOKEN\""}},
	},
	"upload revoke": {
		Summary: "Revoke an upload share while retaining its data",
		Usage: []string{
			"fileshare upload [--root DIR] revoke TOKEN",
			"share-upload [--root DIR] revoke TOKEN",
		},
		GlobalOptions: true,
		Management:    true,
		Operands:      []string{"TOKEN is the 43-character capability token from an upload URL."},
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Revocation disables access immediately but retains all data. Repeating it is harmless.",
			"--base-url is not used.",
		},
		Examples: []helpExample{{Label: "Revoke an upload share", Command: "share-upload revoke \"$TOKEN\""}},
	},
	"upload purge-expired": {
		Summary: "Preview or permanently purge eligible upload shares",
		Usage: []string{
			"fileshare upload [--root DIR] purge-expired [--include-revoked] [--apply]",
			"share-upload [--root DIR] purge-expired [--include-revoked] [--apply]",
		},
		GlobalOptions: true,
		Management:    true,
		Flags:         func() *flag.FlagSet { return newPurgeFlagSet().fs },
		Environment:   []string{"FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.",
			"--apply permanently deletes eligible shares. --base-url is not used.",
		},
		Examples: []helpExample{
			{Label: "Preview expired upload shares", Command: "share-upload purge-expired"},
			{Label: "Permanently delete expired and revoked upload shares", Command: "share-upload purge-expired --include-revoked --apply"},
		},
	},
	"list": {
		Summary: "List local shares",
		Usage: []string{
			"fileshare list [--mode download|upload] [--root DIR]",
		},
		Flags:       func() *flag.FlagSet { return newModeRootFlagSet("list", "download").fs },
		Environment: []string{"FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Output is TSV with TOKEN, STATE, EXPIRES, FILES, and SIZE columns.",
			"Wrapper equivalents are share-download list and share-upload list.",
		},
		Examples: []helpExample{{Label: "List upload shares", Command: "fileshare list --mode upload --root ./data/uploads"}},
	},
	"path": {
		Summary: "Print the local directory for a share",
		Usage: []string{
			"fileshare path [--mode download|upload] [--root DIR] TOKEN",
		},
		Operands:    []string{"TOKEN is the 43-character capability token from a share URL."},
		Flags:       func() *flag.FlagSet { return newModeRootFlagSet("path", "upload").fs },
		Environment: []string{"FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Prints the absolute share directory and works for expired or revoked shares.",
			"The upload-only wrapper equivalent is share-upload path TOKEN.",
		},
		Examples: []helpExample{{Label: "Print an upload share directory", Command: "fileshare path --mode upload \"$TOKEN\""}},
	},
	"revoke": {
		Summary: "Revoke a share while retaining its data",
		Usage: []string{
			"fileshare revoke [--mode download|upload] [--root DIR] TOKEN",
		},
		Operands:    []string{"TOKEN is the 43-character capability token from a share URL."},
		Flags:       func() *flag.FlagSet { return newModeRootFlagSet("revoke", "upload").fs },
		Environment: []string{"FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Revocation disables access immediately but retains all data. Repeating it is harmless.",
			"Wrapper equivalents are share-download revoke TOKEN and share-upload revoke TOKEN.",
		},
		Examples: []helpExample{{Label: "Revoke a download share", Command: "fileshare revoke --mode download \"$TOKEN\""}},
	},
	"purge-expired": {
		Summary: "Preview or permanently purge eligible shares",
		Usage: []string{
			"fileshare purge-expired [--mode download|upload] [--root DIR] [--include-revoked] [--apply]",
		},
		Flags:       func() *flag.FlagSet { return newPurgeCLIFlagSet().fs },
		Environment: []string{"FILESHARE_DOWNLOAD_ROOT or FILESHARE_UPLOAD_ROOT", "XDG_DATA_HOME or HOME for the portable default root"},
		Notes: []string{
			"Dry run by default. Expired shares are eligible; --include-revoked also includes non-expired revoked shares.",
			"--apply permanently deletes eligible shares.",
			"Wrapper equivalents are share-download purge-expired and share-upload purge-expired.",
		},
		Examples: []helpExample{
			{Label: "Preview expired upload shares", Command: "fileshare purge-expired --mode upload --include-revoked"},
			{Label: "Permanently delete eligible upload shares", Command: "fileshare purge-expired --mode upload --include-revoked --apply"},
		},
	},
	"cleanup": {
		Summary: "Remove stale temporary and incomplete upload data",
		Usage: []string{
			"fileshare cleanup --root DIR",
		},
		Flags:    func() *flag.FlagSet { return newCleanupFlagSet().fs },
		Operands: []string{"None."},
		Notes: []string{
			"--root is required. There is no --mode option.",
			"Removes stale objects/.tmp-* directories, files/.tmp-* staging trees, unreferenced batch directories, and incomplete shares after the grace period.",
			"Committed shares are never removed.",
		},
		Examples: []helpExample{{Label: "Clean stale upload data", Command: "fileshare cleanup --root ./data/uploads"}},
	},
	"version": {
		Summary: "Print the product version (" + productVersion + ")",
		Usage: []string{
			"fileshare version",
			"fileshare --version",
		},
		Notes: []string{
			"Prints fileshare followed by the product version. Extra arguments are rejected.",
		},
		Examples: []helpExample{{Label: "Show the version", Command: "fileshare version"}},
	},
	"help": {
		Summary: "Show root or command-specific help",
		Usage: []string{
			"fileshare help [COMMAND [SUBCOMMAND]]",
			"fileshare --help",
			"fileshare -h",
		},
		Operands: []string{"Optional command and subcommand names."},
		Notes: []string{
			"Explicit help is written to standard output. Unknown topics and extra topics are errors.",
			"Use -- before a filename that would otherwise be interpreted as a help flag.",
		},
		Examples: []helpExample{
			{Label: "Show root help", Command: "fileshare help"},
			{Label: "Show upload creation help", Command: "fileshare help upload"},
			{Label: "Show nested upload file-listing help", Command: "fileshare help upload files"},
		},
	},
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "-help"
}

func hasHelpFlag(args []string, fs *flag.FlagSet) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return false
		}
		if isHelpFlag(arg) {
			return true
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			continue
		}
		name := strings.TrimPrefix(arg, "-")
		name = strings.TrimPrefix(name, "-")
		if name == "" || strings.HasPrefix(name, "-") {
			return false
		}
		hasValue := false
		if index := strings.IndexByte(name, '='); index >= 0 {
			name = name[:index]
			hasValue = true
		}
		option := fs.Lookup(name)
		if option == nil {
			return false
		}
		if !hasValue && !isBoolFlag(option) {
			i++
		}
	}
	return false
}

func isBoolFlag(option *flag.Flag) bool {
	type boolFlag interface{ IsBoolFlag() bool }
	value, ok := option.Value.(boolFlag)
	return ok && value.IsBoolFlag()
}

func skipCreationGlobalOptions(args []string) []string {
	for len(args) > 0 {
		if args[0] != "--root" && args[0] != "--base-url" {
			return args
		}
		if len(args) < 2 {
			return nil
		}
		args = args[2:]
	}
	return nil
}

func creationHelpRequest(args []string, mode string) (helpRequest, bool) {
	rest := skipCreationGlobalOptions(args)
	if len(rest) == 0 {
		return helpRequest{}, false
	}
	if isHelpFlag(rest[0]) {
		return helpRequest{command: mode}, true
	}
	if len(rest) > 1 {
		var nestedFlags *flag.FlagSet
		switch rest[0] {
		case "list", "revoke":
			nestedFlags = flag.NewFlagSet("nested", flag.ContinueOnError)
		case "purge-expired":
			nestedFlags = newPurgeFlagSet().fs
		case "path", "files":
			if mode == "upload" {
				nestedFlags = flag.NewFlagSet("nested", flag.ContinueOnError)
			}
		}
		if nestedFlags != nil && hasHelpFlag(rest[1:], nestedFlags) {
			return helpRequest{command: mode + " " + rest[0]}, true
		}
	}
	var fs *flag.FlagSet
	if mode == "download" {
		fs = newDownloadFlagSet().fs
	} else {
		fs = newUploadFlagSet().fs
	}
	if hasHelpFlag(rest, fs) {
		return helpRequest{command: mode}, true
	}
	return helpRequest{}, false
}

func parseCommandFlags(fs *flag.FlagSet, args []string, command string) error {
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	if hasHelpFlag(args, fs) {
		return helpRequest{command: command}
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return helpRequest{command: command}
		}
		return err
	}
	return nil
}

func helpCommand(args []string) error {
	if len(args) == 0 {
		return renderHelp(os.Stdout, "")
	}
	if len(args) == 1 && isHelpFlag(args[0]) {
		return renderHelp(os.Stdout, "help")
	}
	command := strings.Join(args, " ")
	if _, ok := commandSpecs[command]; !ok {
		return fmt.Errorf("unknown help topic %q; run 'fileshare --help'", command)
	}
	return renderHelp(os.Stdout, command)
}

func renderHelp(w io.Writer, command string) error {
	text, err := renderHelpText(command, w)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}

func renderHelpText(command string, w io.Writer) (string, error) {
	spec, ok := commandSpecs[command]
	if !ok {
		return "", fmt.Errorf("unknown help topic %q; run 'fileshare --help'", command)
	}
	style := styleForWriter(w)
	var b strings.Builder
	b.WriteString(style.heading(spec.Summary))
	b.WriteString("\n\n")
	for _, paragraph := range spec.Description {
		b.WriteString(paragraph)
		b.WriteString("\n")
	}
	if len(spec.Description) > 0 {
		b.WriteString("\n")
	}
	if len(spec.Aliases) > 0 {
		b.WriteString(style.heading("Aliases"))
		b.WriteString("\n")
		for _, alias := range spec.Aliases {
			fmt.Fprintf(&b, "  %s\n", style.command(alias))
		}
		b.WriteString("\n")
	}
	if len(spec.Usage) > 0 {
		b.WriteString(style.heading("Usage"))
		b.WriteString("\n")
		for _, usage := range spec.Usage {
			fmt.Fprintf(&b, "  %s\n", style.command(usage))
		}
		b.WriteString("\n")
	}
	if len(spec.Children) > 0 {
		b.WriteString(style.heading("Commands"))
		b.WriteString("\n")
		width := 0
		for _, child := range spec.Children {
			path := child
			if command != "" {
				path = command + " " + child
			}
			if len("fileshare "+path) > width {
				width = len("fileshare " + path)
			}
		}
		for _, child := range spec.Children {
			path := child
			if command != "" {
				path = command + " " + child
			}
			childSpec := commandSpecs[path]
			if childSpec == nil {
				continue
			}
			display := "fileshare " + path
			padding := strings.Repeat(" ", width-len(display))
			fmt.Fprintf(&b, "  %s%s  %s\n", style.command(display), padding, childSpec.Summary)
		}
		b.WriteString("\n")
	}
	if command != "" || spec.Flags != nil || spec.GlobalOptions {
		renderOptions(&b, command, spec, style)
	}
	if len(spec.Operands) > 0 {
		b.WriteString(style.heading("Operands"))
		b.WriteString("\n")
		for _, operand := range spec.Operands {
			fmt.Fprintf(&b, "  - %s\n", operand)
		}
		b.WriteString("\n")
	}
	if len(spec.Environment) > 0 {
		b.WriteString(style.heading("Environment"))
		b.WriteString("\n")
		for _, variable := range spec.Environment {
			fmt.Fprintf(&b, "  %s\n", style.command(variable))
		}
		b.WriteString("\n")
	}
	if len(spec.Examples) > 0 {
		b.WriteString(style.heading("Examples"))
		b.WriteString("\n")
		for _, example := range spec.Examples {
			b.WriteString("  " + style.note(example.Label) + "\n")
			b.WriteString("  " + style.example("$ "+example.Command) + "\n\n")
		}
	}
	if len(spec.Notes) > 0 {
		b.WriteString(style.heading("Notes"))
		b.WriteString("\n")
		for _, note := range spec.Notes {
			fmt.Fprintf(&b, "  - %s\n", note)
		}
		b.WriteString("\n")
	}
	if command == "" {
		b.WriteString(style.note("Run 'fileshare help <command>' for command-specific help."))
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "%s\n", style.note("Run 'fileshare help "+command+"' for the canonical reference."))
	}
	return b.String(), nil
}

type helpOption struct {
	display     string
	description string
	defaultText string
}

func renderOptions(b *strings.Builder, command string, spec *commandSpec, style helpStyle) {
	rows := commandHelpOptions(command, spec)
	b.WriteString(style.heading("Options"))
	b.WriteString("\n")
	width := 0
	for _, row := range rows {
		if len(row.display) > width {
			width = len(row.display)
		}
	}
	for _, row := range rows {
		padding := strings.Repeat(" ", width-len(row.display))
		fmt.Fprintf(b, "  %s%s  %s", style.flag(row.display), padding, row.description)
		if row.defaultText != "" {
			fmt.Fprintf(b, " %s", style.note("(default: "+row.defaultText+")"))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func commandHelpOptions(command string, spec *commandSpec) []helpOption {
	rows := make([]helpOption, 0)
	if spec.GlobalOptions {
		rows = append(rows, globalHelpOptions(command, spec.Management)...)
	}
	if spec.Flags != nil {
		fs := spec.Flags()
		fs.VisitAll(func(option *flag.Flag) {
			display := "--" + option.Name
			if metavar := flagMetavar(option.Name); metavar != "" {
				display += " " + metavar
			}
			defaultText := option.DefValue
			if label, ok := spec.DefaultLabels[option.Name]; ok {
				defaultText = label
			}
			rows = append(rows, helpOption{display: display, description: option.Usage, defaultText: defaultText})
		})
	}
	rows = append(rows, helpOption{display: "-h, --help", description: "show this help"})
	return rows
}

func flagMetavar(name string) string {
	switch name {
	case "root":
		return "DIR"
	case "base-url":
		return "URL"
	case "mode":
		return "MODE"
	case "addr":
		return "ADDR"
	case "ttl":
		return "DURATION"
	case "max-file-size", "max-total-size", "min-free":
		return "SIZE"
	case "max-files":
		return "COUNT"
	default:
		return ""
	}
}

func globalHelpOptions(command string, management bool) []helpOption {
	mode := "download"
	if strings.HasPrefix(command, "upload") {
		mode = "upload"
	}
	prefix := "FILESHARE_" + strings.ToUpper(mode)
	rows := []helpOption{{
		display:     "--root DIR",
		description: "data directory; defaults to " + prefix + "_ROOT, then the portable XDG/HOME path",
	}}
	if !management {
		rows = append(rows, helpOption{
			display:     "--base-url URL",
			description: "public base URL; defaults to " + prefix + "_BASE_URL, then http://localhost:8080",
		})
	}
	return rows
}
