package main

import (
	"fmt"
	"strings"
)

func renderCLIReference() []byte {
	var b strings.Builder
	b.WriteString("# CLI reference\n\n")
	b.WriteString("Generated from the fileshare help registry. Do not edit manually.\n\n")
	b.WriteString("Current source version: `" + productVersion + "`.\n\n")
	renderMarkdownCommand(&b, "", commandSpecs[""])
	for _, command := range allCommandPaths() {
		renderMarkdownCommand(&b, command, commandSpecs[command])
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func allCommandPaths() []string {
	paths := make([]string, 0)
	for _, command := range commandOrder {
		paths = append(paths, command)
		for _, child := range commandSpecs[command].Children {
			paths = append(paths, command+" "+child)
		}
	}
	return paths
}

func renderMarkdownCommand(b *strings.Builder, command string, spec *commandSpec) {
	if spec == nil {
		return
	}
	title := "fileshare"
	if command != "" {
		title += " " + command
	}
	fmt.Fprintf(b, "## %s\n\n", title)
	fmt.Fprintf(b, "**%s**\n\n", spec.Summary)
	for _, paragraph := range spec.Description {
		fmt.Fprintf(b, "%s\n\n", paragraph)
	}
	if len(spec.Aliases) > 0 {
		b.WriteString("Aliases: ")
		for i, alias := range spec.Aliases {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "`%s`", alias)
		}
		b.WriteString("\n\n")
	}
	if len(spec.Usage) > 0 {
		b.WriteString("### Usage\n\n```text\n")
		for _, usage := range spec.Usage {
			fmt.Fprintf(b, "%s\n", usage)
		}
		b.WriteString("```\n\n")
	}
	if len(spec.Children) > 0 {
		b.WriteString("### Commands\n\n")
		for _, child := range spec.Children {
			path := child
			if command != "" {
				path = command + " " + child
			}
			childSpec := commandSpecs[path]
			if childSpec == nil {
				continue
			}
			fmt.Fprintf(b, "- `fileshare %s` - %s\n", path, childSpec.Summary)
		}
		b.WriteString("\n")
	}
	if command != "" || spec.Flags != nil || spec.GlobalOptions {
		rows := commandHelpOptions(command, spec)
		b.WriteString("### Options\n\n| Option | Description | Default |\n|---|---|---|\n")
		for _, row := range rows {
			description := strings.ReplaceAll(row.description, "|", `\|`)
			fmt.Fprintf(b, "| `%s` | %s | %s |\n", row.display, description, row.defaultText)
		}
		b.WriteString("\n")
	}
	if len(spec.Operands) > 0 {
		b.WriteString("### Operands\n\n")
		for _, operand := range spec.Operands {
			fmt.Fprintf(b, "- %s\n", operand)
		}
		b.WriteString("\n")
	}
	if len(spec.Environment) > 0 {
		b.WriteString("### Environment\n\n")
		for _, variable := range spec.Environment {
			fmt.Fprintf(b, "- `%s`\n", variable)
		}
		b.WriteString("\n")
	}
	if len(spec.Examples) > 0 {
		b.WriteString("### Examples\n\n")
		for _, example := range spec.Examples {
			fmt.Fprintf(b, "**%s**\n\n```sh\n%s\n```\n\n", example.Label, example.Command)
		}
	}
	if len(spec.Notes) > 0 {
		b.WriteString("### Notes\n\n")
		for _, note := range spec.Notes {
			fmt.Fprintf(b, "- %s\n", note)
		}
		b.WriteString("\n")
	}
}

func renderManPage() []byte {
	var b strings.Builder
	b.WriteString(".TH FILESHARE 1 \"\" \"fileshare " + roffEscape(productVersion) + "\" \"User Commands\"\n")
	b.WriteString(".SH NAME\n")
	b.WriteString("fileshare \\- credential-free private file sharing\n")
	b.WriteString(".SH SYNOPSIS\n.nf\n")
	for _, usage := range commandSpecs[""].Usage {
		fmt.Fprintf(&b, "%s\n", roffEscape(usage))
	}
	b.WriteString(".fi\n")
	b.WriteString(".SH DESCRIPTION\n")
	for _, paragraph := range commandSpecs[""].Description {
		b.WriteString(".PP\n")
		fmt.Fprintf(&b, "%s\n", roffEscape(paragraph))
	}
	b.WriteString(".SH COMMANDS\n")
	for _, command := range commandOrder {
		spec := commandSpecs[command]
		if spec == nil {
			continue
		}
		b.WriteString(".TP\n")
		fmt.Fprintf(&b, ".B %s\n", roffEscape(command))
		fmt.Fprintf(&b, "%s\n", roffEscape(spec.Summary))
	}
	b.WriteString(".SH \"COMMAND DETAILS\"\n")
	for _, command := range allCommandPaths() {
		spec := commandSpecs[command]
		if spec == nil {
			continue
		}
		fmt.Fprintf(&b, ".SS \"fileshare %s\"\n", roffEscape(command))
		fmt.Fprintf(&b, "%s\n", roffEscape(spec.Summary))
		for _, paragraph := range spec.Description {
			b.WriteString(".PP\n")
			fmt.Fprintf(&b, "%s\n", roffEscape(paragraph))
		}
		if len(spec.Usage) > 0 {
			b.WriteString(".PP\n.B Usage:\n.nf\n")
			for _, usage := range spec.Usage {
				fmt.Fprintf(&b, "%s\n", roffEscape(usage))
			}
			b.WriteString(".fi\n")
		}
		if len(spec.Children) > 0 {
			b.WriteString(".PP\n.B Commands:\n")
			for _, child := range spec.Children {
				path := child
				if command != "" {
					path = command + " " + child
				}
				childSpec := commandSpecs[path]
				if childSpec == nil {
					continue
				}
				b.WriteString(".TP\n")
				fmt.Fprintf(&b, ".B %s\n", roffEscape(path))
				fmt.Fprintf(&b, "%s\n", roffEscape(childSpec.Summary))
			}
		}
		if command != "" || spec.Flags != nil || spec.GlobalOptions {
			b.WriteString(".PP\n.B Options:\n")
			for _, row := range commandHelpOptions(command, spec) {
				b.WriteString(".TP\n")
				fmt.Fprintf(&b, ".B %s\n", roffEscape(row.display))
				fmt.Fprintf(&b, "%s", roffEscape(row.description))
				if row.defaultText != "" {
					fmt.Fprintf(&b, " (default: %s)", roffEscape(row.defaultText))
				}
				b.WriteString("\n")
			}
		}
		if len(spec.Operands) > 0 {
			b.WriteString(".PP\n.B Operands:\n")
			for _, operand := range spec.Operands {
				b.WriteString(".IP \"\" 2\n")
				fmt.Fprintf(&b, "%s\n", roffEscape(operand))
			}
		}
		if len(spec.Environment) > 0 {
			b.WriteString(".PP\n.B Environment:\n")
			for _, variable := range spec.Environment {
				b.WriteString(".IP \"\" 2\n")
				fmt.Fprintf(&b, "%s\n", roffEscape(variable))
			}
		}
		if len(spec.Examples) > 0 {
			b.WriteString(".PP\n.B Examples:\n")
			for _, example := range spec.Examples {
				fmt.Fprintf(&b, "%s:\n.nf\n", roffEscape(example.Label))
				fmt.Fprintf(&b, "%s\n.fi\n", roffEscape(example.Command))
			}
		}
		if len(spec.Notes) > 0 {
			b.WriteString(".PP\n.B Notes:\n")
			for _, note := range spec.Notes {
				b.WriteString(".IP \"\" 2\n")
				fmt.Fprintf(&b, "%s\n", roffEscape(note))
			}
		}
	}
	b.WriteString(".SH OPTIONS\n")
	b.WriteString(".TP\n.B -h, --help\nShow root or command-specific help.\n")
	b.WriteString(".TP\n.B --root DIR\nSet the data directory for download or upload commands. Must precede command-specific flags, subcommands, or operands.\n")
	b.WriteString(".TP\n.B --base-url URL\nSet the public base URL for download or upload creation. Must precede command-specific flags, subcommands, or operands.\n")
	b.WriteString(".SH ENVIRONMENT\n")
	b.WriteString(".TP\n.B NO_COLOR\nDisable color when present, including with an empty value.\n")
	b.WriteString(".TP\n.B CLICOLOR\nSet to 0 to disable color.\n")
	b.WriteString(".TP\n.B TERM\nSet to dumb to disable color.\n")
	b.WriteString(".TP\n.B FILESHARE_COLOR\nSet to auto, always, or never. Invalid values use auto.\n")
	b.WriteString(".TP\n.B FILESHARE_DOWNLOAD_ROOT, FILESHARE_UPLOAD_ROOT\nOverride the portable data roots for the corresponding mode.\n")
	b.WriteString(".TP\n.B FILESHARE_DOWNLOAD_BASE_URL, FILESHARE_UPLOAD_BASE_URL\nOverride the public base URL for the corresponding mode.\n")
	b.WriteString(".TP\n.B XDG_DATA_HOME, HOME\nUsed to construct portable data roots when mode-specific roots are unset.\n")
	b.WriteString(".SH EXAMPLES\n")
	for _, example := range commandSpecs[""].Examples {
		fmt.Fprintf(&b, "%s:\n.nf\n", roffEscape(example.Label))
		fmt.Fprintf(&b, "%s\n.fi\n", roffEscape(example.Command))
	}
	b.WriteString(".SH NOTES\n")
	for _, note := range commandSpecs[""].Notes {
		b.WriteString(".IP \"\" 2\n")
		fmt.Fprintf(&b, "%s\n", roffEscape(note))
	}
	b.WriteString(".SH SEE ALSO\n")
	b.WriteString("fileshare help, fileshare version\n")
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func roffEscape(text string) string {
	replacer := strings.NewReplacer(`\`, `\e`, `-`, `\-`)
	escaped := replacer.Replace(text)
	if strings.HasPrefix(escaped, ".") || strings.HasPrefix(escaped, "'") {
		escaped = `\&` + escaped
	}
	return escaped
}
