package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/server"
	"github.com/rom/plenum/internal/store"
)

// Standard input for `plenum user add -password`; tests replace them.
var (
	cliStdin        io.Reader = os.Stdin
	stdinIsTerminal           = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }              // #nosec G115 -- a file descriptor fits in int
	readHidden                = func() ([]byte, error) { return term.ReadPassword(int(os.Stdin.Fd())) } // #nosec G115 -- a file descriptor fits in int
	timeNow                   = time.Now
)

// passwordAttempts is how often a password typed on a terminal may be
// rejected before `user add -password` gives up.
const passwordAttempts = 3

// errPasswordValue explains why -password takes no value.
var errPasswordValue = errors.New("-password takes no value: it asks for the password, so it does not end up in the shell history or the process list. To pass one without a prompt, use -password-file FILE, $PLENUM_PASSWORD or standard input")

// promptFlag is a boolean flag that refuses a value other than true or
// false, so `-password=secret` gets a clear error instead of a parse error.
type promptFlag bool

func (p *promptFlag) IsBoolFlag() bool { return true }
func (p *promptFlag) String() string   { return "false" }
func (p *promptFlag) Set(s string) error {
	switch s {
	case "true":
		*p = true
	case "false":
		*p = false
	default:
		return errPasswordValue
	}
	return nil
}

func cmdUser(args []string, stdout, stderr io.Writer) error {
	sub, args, err := subcommand("user", args, stdout)
	if err != nil {
		return err
	}
	if sub == "add" {
		return cmdUserAdd(args, stdout, stderr)
	}
	return cmdUserList(args, stdout)
}

func cmdUserAdd(args []string, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("user add")
	email := fs.String("email", "", "e-mail `address` the user signs in with (required)")
	name := fs.String("name", "", "display `name`")
	role := fs.String("role", auth.RolePresenter, "account `role`: admin, presenter or analyst")
	var prompt promptFlag
	fs.Var(&prompt, "password", "ask for the password (typed twice, not shown); reads one line when input is not a terminal")
	pwFile := fs.String("password-file", "", "read the password from the first line of this `file`")
	generate := fs.Bool("generatepassword", false, "generate a random password and print it once")
	fs.alias("generatepassword", "genpw", "genpwd")
	for _, a := range args {
		if a == "--" {
			break
		}
		if v, ok := strings.CutPrefix(strings.TrimLeft(a, "-"), "password="); ok && strings.HasPrefix(a, "-") && v != "true" && v != "false" {
			return fmt.Errorf("user add: %w", errPasswordValue)
		}
	}
	if err := fs.parse(args, stdout); err != nil {
		return err
	}
	if fs.NArg() > 0 && bool(prompt) {
		return fmt.Errorf("user add: %w", errPasswordValue)
	}
	if err := fs.noArgs(); err != nil {
		return err
	}
	if strings.TrimSpace(*email) == "" {
		return errors.New(`user add: -email is required (run "plenum user add -help" for usage)`)
	}
	if !auth.ValidRole(*role) {
		return fmt.Errorf("user add: unknown role %q: use admin, presenter or analyst", *role)
	}
	chosen := 0
	for _, on := range []bool{bool(prompt), *pwFile != "", *generate} {
		if on {
			chosen++
		}
	}
	if chosen > 1 {
		return errors.New("user add: use only one of -password, -password-file and -generatepassword")
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	var pw string
	generated := false
	switch {
	case bool(prompt):
		if pw, err = askPassword(store.NormalizeEmail(*email), cfg, stderr); err != nil {
			return err
		}
	case *pwFile != "":
		b, err := os.ReadFile(*pwFile) // #nosec G304 -- operator supplied path
		if err != nil {
			return err
		}
		pw, _, _ = strings.Cut(string(b), "\n")
		pw = strings.TrimSpace(pw)
		if pw == "" {
			return fmt.Errorf("user add: %s holds no password", *pwFile)
		}
	case *generate:
		pw, generated = auth.RandomToken(15), true
	default:
		if pw = os.Getenv("PLENUM_PASSWORD"); pw == "" {
			pw, generated = auth.RandomToken(15), true
		}
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	u, err := server.CreateUser(ctx, st, cfg.Auth.PasswordMinLength, server.NewUserInput(*email, *name, *role, pw))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "created %s (%s)\n", u.Email, u.Role)
	if generated {
		fmt.Fprintf(stdout, "password: %s\n", pw)
		fmt.Fprintln(stderr, "Keep the password now: it is not shown again.")
	}
	return nil
}

// askPassword reads the new password: typed twice without echo on a
// terminal (checked against the password policy, with a few attempts), or
// the first line of standard input otherwise.
func askPassword(email string, cfg *config.Config, stderr io.Writer) (string, error) {
	minLen := cfg.Auth.PasswordMinLength
	if !stdinIsTerminal() {
		line, err := bufio.NewReader(cliStdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("user add: reading the password: %w", err)
		}
		pw := strings.TrimRight(line, "\r\n")
		if pw == "" {
			return "", errors.New("user add: -password: no password on standard input")
		}
		return pw, nil
	}
	for i := 0; i < passwordAttempts; i++ {
		fmt.Fprintf(stderr, "Password for %s: ", email)
		first, err := readHidden()
		fmt.Fprintln(stderr)
		if err != nil {
			return "", fmt.Errorf("user add: reading the password: %w", err)
		}
		if err := auth.CheckPolicy(string(first), minLen); err != nil {
			fmt.Fprintf(stderr, "%v. Try again.\n", err)
			continue
		}
		fmt.Fprint(stderr, "Repeat the password: ")
		again, err := readHidden()
		fmt.Fprintln(stderr)
		if err != nil {
			return "", fmt.Errorf("user add: reading the password: %w", err)
		}
		if string(again) != string(first) {
			fmt.Fprintln(stderr, "The passwords do not match. Try again.")
			continue
		}
		return string(first), nil
	}
	return "", errors.New("user add: no acceptable password entered")
}

// listedUser is one account in `plenum user list -json`.
type listedUser struct {
	Email     string `json:"email"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	MFA       bool   `json:"mfa"`
	Status    string `json:"status"`
	SSO       bool   `json:"sso"`
	CreatedAt string `json:"created_at"`
	LastLogin string `json:"last_login,omitempty"`
}

func cmdUserList(args []string, stdout io.Writer) error {
	fs, cfgPath := newFlags("user list")
	role := fs.String("role", "", "list only accounts with this `role` (admin, presenter or analyst)")
	asJSON := fs.Bool("json", false, "print a JSON array")
	if err := fs.parse(args, stdout); err != nil {
		return err
	}
	if err := fs.noArgs(); err != nil {
		return err
	}
	if *role != "" && !auth.ValidRole(*role) {
		return fmt.Errorf("user list: unknown role %q: use admin, presenter or analyst", *role)
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()
	users, err := st.ListUsers(ctx)
	if err != nil {
		return err
	}
	now := timeNow()
	stamp := func(ms int64) string {
		if ms <= 0 {
			return ""
		}
		return time.UnixMilli(ms).UTC().Format(time.RFC3339)
	}
	list := []listedUser{}
	for _, u := range users {
		if *role != "" && u.Role != *role {
			continue
		}
		status := "active"
		switch {
		case u.Disabled:
			status = "disabled"
		case u.LockedUntil > now.UnixMilli():
			status = "locked"
		}
		list = append(list, listedUser{Email: u.Email, Name: u.Name, Role: u.Role, MFA: u.MFAEnabled, Status: status,
			SSO: u.OIDCSubject != "", CreatedAt: stamp(u.CreatedAt), LastLogin: stamp(u.LastLogin)})
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(list)
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "no accounts")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "EMAIL\tNAME\tROLE\tMFA\tSTATUS\tLAST SIGN-IN")
	for _, u := range list {
		mfa := "no"
		if u.MFA {
			mfa = "yes"
		}
		last := "never"
		if u.LastLogin != "" {
			last = strings.Replace(strings.TrimSuffix(u.LastLogin, "Z"), "T", " ", 1) + " UTC"
		}
		name := u.Name
		if name == "" {
			name = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", u.Email, name, u.Role, mfa, u.Status, last)
	}
	return tw.Flush()
}
