// Command plenum is the Plenum server and administration CLI.
//
//	plenum serve   -config /etc/plenum/plenum.yaml
//	plenum migrate -config ...
//	plenum user create -email a@b.c -role admin   (password read from stdin)
//	plenum import -owner a@b.c examples/retrospective.yaml
//	plenum audit verify
//	plenum config check
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rom/plenum/internal/audit"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/hardening"
	"github.com/rom/plenum/internal/server"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/version"
	"github.com/rom/plenum/internal/webui"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "plenum:", err)
		os.Exit(1)
	}
}

const usage = `Plenum — live polls, quizzes, word clouds and Q&A for any room.

Usage:
  plenum <command> [flags]

Commands:
  serve            Run the server
  migrate          Apply database migrations and exit
  user create      Create a user (password from stdin; empty = SSO only)
  user list        List users
  user set-role    Change a user's role
  user reset-mfa   Disable MFA for a user (lost phone)
  import           Import a deck (YAML/JSON) for a user
  audit verify     Verify the audit trail hash chain
  config check     Validate a configuration file
  version          Print version

Every command accepts -config <file> (default: $PLENUM_CONFIG or ./plenum.yaml if present).
`

func defaultConfigPath() string {
	if p := os.Getenv("PLENUM_CONFIG"); p != "" {
		return p
	}
	if _, err := os.Stat("plenum.yaml"); err == nil {
		return "plenum.yaml"
	}
	return ""
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	cmd := args[0]
	rest := args[1:]
	if (cmd == "user" || cmd == "audit" || cmd == "config") && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		cmd += " " + rest[0]
		rest = rest[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfigPath(), "path to YAML configuration")
	email := fs.String("email", "", "user email")
	name := fs.String("name", "", "display name")
	role := fs.String("role", "presenter", "role: admin | presenter | auditor")
	owner := fs.String("owner", "", "owner email for import")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if cmd == "version" {
		fmt.Fprintf(stdout, "plenum %s (commit %s, built %s)\n", version.Version, version.Commit, version.Date)
		return nil
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if cmd == "config check" {
		fmt.Fprintf(stdout, "configuration OK (database: %s, listen: %s)\n", cfg.Database.Driver, cfg.Server.Listen)
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := server.NewLogger(cfg.Logging)
	st, err := store.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	if cfg.Database.AutoMigrate || cmd == "migrate" {
		n, err := st.Migrate(ctx)
		if err != nil {
			return err
		}
		if n > 0 || cmd == "migrate" {
			log.Info("database migrated", "applied", n, "schema", store.LatestSchemaVersion())
		}
	}
	switch cmd {
	case "migrate":
		return nil
	case "serve":
		return serve(ctx, cfg, log, st, *cfgPath)
	case "user create":
		return userCreate(ctx, cfg, st, stdin, stdout, *email, *name, *role)
	case "user list":
		users, err := st.ListUsers(ctx)
		if err != nil {
			return err
		}
		for _, u := range users {
			fmt.Fprintf(stdout, "%-36s %-10s mfa=%-5t disabled=%-5t %s\n", u.Email, u.Role, u.TOTPEnabled, u.Disabled, u.ID)
		}
		return nil
	case "user set-role":
		if !config.ValidRoles[*role] {
			return fmt.Errorf("invalid role %q", *role)
		}
		u, err := st.UserByEmail(ctx, *email)
		if err != nil {
			return fmt.Errorf("user %s: %w", *email, err)
		}
		u.Role = *role
		if err := st.UpdateUser(ctx, u); err != nil {
			return err
		}
		_ = st.DeleteUserSessionsForUser(ctx, u.ID)
		recordCLI(ctx, cfg, st, log, "user.update", u.ID, map[string]any{"role": *role})
		fmt.Fprintf(stdout, "%s is now %s\n", u.Email, u.Role)
		return nil
	case "user reset-mfa":
		u, err := st.UserByEmail(ctx, *email)
		if err != nil {
			return fmt.Errorf("user %s: %w", *email, err)
		}
		u.TOTPEnabled, u.TOTPSecret, u.RecoveryCodes = false, "", ""
		if err := st.UpdateUser(ctx, u); err != nil {
			return err
		}
		_ = st.DeleteUserSessionsForUser(ctx, u.ID)
		recordCLI(ctx, cfg, st, log, "user.mfa_reset", u.ID, nil)
		fmt.Fprintf(stdout, "MFA reset for %s\n", u.Email)
		return nil
	case "import":
		return importDeck(ctx, cfg, st, log, stdout, *owner, fs.Args())
	case "audit verify":
		res, err := audit.Verify(ctx, st)
		if err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("audit chain BROKEN at entry %d after %d valid entries: %s", res.BrokenAt, res.Checked, res.Reason)
		}
		fmt.Fprintf(stdout, "audit chain OK (%d entries)\n", res.Checked)
		return nil
	}
	fmt.Fprint(stderr, usage)
	return fmt.Errorf("unknown command %q", cmd)
}

func recordCLI(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger, action, target string, d map[string]any) {
	l := audit.New(st, log, cfg.Audit.Enabled, cfg.Audit.HashChain, false)
	_ = l.Record(ctx, audit.Event{Actor: "cli:" + currentUser(), Action: action, TargetType: "user", TargetID: target, Details: d})
}

func currentUser() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return fmt.Sprint(os.Getuid())
}

func userCreate(ctx context.Context, cfg *config.Config, st *store.Store, stdin io.Reader, stdout io.Writer, email, name, role string) error {
	if email == "" {
		return errors.New("-email is required")
	}
	if !config.ValidRoles[role] {
		return fmt.Errorf("invalid role %q", role)
	}
	pw, err := bufio.NewReader(io.LimitReader(stdin, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	pw = strings.TrimRight(pw, "\r\n")
	u := &store.User{Email: email, Name: name, Role: role}
	if pw != "" {
		if err := auth.CheckPasswordPolicy(pw, cfg.Auth.PasswordMinLength); err != nil {
			return err
		}
		if u.PasswordHash, err = auth.HashPassword(pw); err != nil {
			return err
		}
	}
	if err := st.CreateUser(ctx, u); err != nil {
		return err
	}
	recordCLI(ctx, cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)), "user.create", u.ID, map[string]any{"email": u.Email, "role": role})
	fmt.Fprintf(stdout, "created %s (%s) id=%s\n", u.Email, u.Role, u.ID)
	return nil
}

func importDeck(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger, stdout io.Writer, ownerEmail string, files []string) error {
	if ownerEmail == "" || len(files) == 0 {
		return errors.New("usage: plenum import -owner <email> deck.yaml [...]")
	}
	u, err := st.UserByEmail(ctx, ownerEmail)
	if err != nil {
		return fmt.Errorf("owner %s: %w", ownerEmail, err)
	}
	srv, err := server.New(ctx, cfg, log, st, nil)
	if err != nil {
		return err
	}
	defer srv.Close()
	for _, f := range files {
		data, err := os.ReadFile(filepath.Clean(f))
		if err != nil {
			return err
		}
		d, err := slides.ParseDeck(data)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		p, err := srv.ImportDeck(ctx, u.ID, d)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "imported %q (%d slides) id=%s\n", d.Title, len(d.Slides), p.ID)
	}
	return nil
}

func serve(ctx context.Context, cfg *config.Config, log *slog.Logger, st *store.Store, cfgPath string) error {
	if err := os.MkdirAll(cfg.Storage.DataDir, 0o750); err != nil {
		return err
	}
	tmp, err := hardening.PrepareTempDir(cfg.Storage.DataDir)
	if err != nil {
		return err
	}
	srv, err := server.New(ctx, cfg, log, st, webui.FS())
	if err != nil {
		return err
	}
	ln, err := srv.Listen()
	if err != nil {
		return err
	}
	if addr := cfg.Monitoring.PprofListen; addr != "" {
		// Profiling on a loopback-only listener (validated in config), never on the public mux.
		pl, err := net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("pprof listener: %w", err)
		}
		go func() { _ = (&http.Server{Handler: pprofMux(), ReadHeaderTimeout: 5 * time.Second}).Serve(pl) }()
		log.Info("pprof listening (loopback only)", "addr", pl.Addr().String())
	}
	// Sandbox only after the socket, database and files are open.
	paths := hardening.Paths{ReadWriteDirs: []string{cfg.Storage.DataDir, tmp}}
	for _, f := range []string{cfgPath, cfg.Server.TLSCert, cfg.Server.TLSKey} {
		if f != "" {
			if abs, err := filepath.Abs(f); err == nil {
				paths.ReadOnlyFiles = append(paths.ReadOnlyFiles, abs)
			}
		}
	}
	if cfg.Database.Driver == "sqlite" {
		if d := hardening.SQLiteDir(cfg.Database.DSN); d != "" {
			paths.ReadWriteDirs = append(paths.ReadWriteDirs, d)
		}
	}
	status, err := hardening.Apply(cfg.Hardening, paths)
	if err != nil {
		return fmt.Errorf("hardening (strict mode): %w", err)
	}
	server.SetHardeningStatus(status)
	log.Info("hardening applied", "status", status)
	start := time.Now()
	err = srv.Serve(ctx, ln)
	log.Info("stopped", "uptime", time.Since(start).Round(time.Second).String())
	return err
}

func pprofMux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/debug/pprof/", pprof.Index)
	m.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	m.HandleFunc("/debug/pprof/profile", pprof.Profile)
	m.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	m.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return m
}
