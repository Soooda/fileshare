package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type Server struct {
	store       *Store
	uploadSlots chan struct{}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	err := runCommand(args)
	var request helpRequest
	if errors.As(err, &request) {
		if renderErr := renderHelp(os.Stdout, request.command); renderErr != nil {
			return renderErr
		}
		return nil
	}
	return err
}

func runCommand(args []string) error {
	if len(args) == 0 {
		return renderHelp(os.Stderr, "")
	}
	switch args[0] {
	case "serve":
		return serveCommand(args[1:])
	case "download":
		return downloadCLI(args[1:])
	case "upload":
		return uploadCLI(args[1:])
	case "list":
		return listCLI(args[1:])
	case "path":
		return pathCLI(args[1:])
	case "revoke":
		return revokeCLI(args[1:])
	case "purge-expired":
		return purgeCLI(args[1:])
	case "cleanup":
		return cleanupCLI(args[1:])
	case "version", "--version":
		if len(args) == 2 && isHelpFlag(args[1]) {
			return renderHelp(os.Stdout, "version")
		}
		if len(args) != 1 {
			return errors.New("usage: fileshare version")
		}
		fmt.Printf("fileshare %s\n", productVersion)
		return nil
	case "help":
		return helpCommand(args[1:])
	case "-h", "--help", "-help":
		if len(args) != 1 {
			return errors.New("usage: fileshare --help")
		}
		return renderHelp(os.Stdout, "")
	default:
		return fmt.Errorf("unknown command %q; run 'fileshare --help'", args[0])
	}
}

type serveFlagSet struct {
	fs   *flag.FlagSet
	mode *string
	root *string
	addr *string
}

func newServeFlagSet() *serveFlagSet {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	return &serveFlagSet{
		fs:   fs,
		mode: fs.String("mode", "download", "service mode: download or upload"),
		root: fs.String("root", "", "data directory (required)"),
		addr: fs.String("addr", ":8080", "listen address"),
	}
}

func serveCommand(args []string) error {
	flags := newServeFlagSet()
	if err := parseCommandFlags(flags.fs, args, "serve"); err != nil {
		return err
	}
	if *flags.root == "" {
		return errors.New("--root is required")
	}
	store, err := NewStore(*flags.root, *flags.mode)
	if err != nil {
		return err
	}
	server := &Server{store: store, uploadSlots: make(chan struct{}, 4)}
	if err := cleanupTemporary(store.Root); err != nil {
		log.Printf("startup cleanup: %v", err)
	}
	go server.janitorLoop()

	httpServer := &http.Server{
		Addr:              *flags.addr,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	log.Printf("mode=%s listening", store.Mode)
	err = httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) janitorLoop() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		if err := cleanupTemporary(s.store.Root); err != nil {
			log.Printf("cleanup: %v", err)
		}
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	if r.URL.Path == "/healthz" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			methodNotAllowed(w, http.MethodGet, http.MethodHead)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		return
	}
	if s.store.Mode == "download" && strings.HasPrefix(r.URL.Path, "/s/") {
		s.handleDownload(w, r)
		return
	}
	if s.store.Mode == "upload" && strings.HasPrefix(r.URL.Path, "/u/") {
		s.handleUpload(w, r)
		return
	}
	notFound(w)
}

func setSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-"+uploadScriptHash+"'; script-src-attr 'none'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte("Not Found\n"))
}

func methodNotAllowed(w http.ResponseWriter, allowed ...string) {
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusMethodNotAllowed)
	_, _ = w.Write([]byte("Method Not Allowed\n"))
}
