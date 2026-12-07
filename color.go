package main

import (
	"io"
	"os"
	"strings"
)

type helpStyle struct {
	enabled bool
}

func styleForWriter(w io.Writer) helpStyle {
	return helpStyle{enabled: colorEnabled(w)}
}

func (s helpStyle) wrap(code, text string) string {
	if !s.enabled || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s helpStyle) heading(text string) string {
	return s.wrap("1;4", text)
}

func (s helpStyle) command(text string) string {
	return s.wrap("36", text)
}

func (s helpStyle) flag(text string) string {
	return s.wrap("33", text)
}

func (s helpStyle) metavar(text string) string {
	return s.wrap("2", text)
}

func (s helpStyle) example(text string) string {
	return s.wrap("32", text)
}

func (s helpStyle) note(text string) string {
	return s.wrap("2", text)
}

func colorEnabled(w io.Writer) bool {
	if _, present := os.LookupEnv("NO_COLOR"); present {
		return false
	}
	if strings.TrimSpace(os.Getenv("CLICOLOR")) == "0" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("FILESHARE_COLOR"))) {
	case "never":
		return false
	case "always":
		return true
	}
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	return isTerminalFile(file)
}
