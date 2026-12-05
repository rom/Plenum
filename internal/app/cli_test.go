package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

// TestHelp_EveryCommand asks for help in every way for every command:
// each prints the command's usage to stdout and exits 0, without loading
// a configuration or touching a database.
func TestHelp_EveryCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PLENUM_CONFIG", "/does/not/exist.yaml")
	for _, d := range cliDocs {
		words := strings.Fields(d.path)
		want := "Usage: plenum " + d.path + " "
		if d.path == "help" {
			want = "Plenum — live polls"
		}
		forms := [][]string{
			append([]string{"help"}, words...),
			append(append([]string{}, words...), "-h"),
			append(append([]string{}, words...), "-help"),
			append(append([]string{}, words...), "--help"),
			append(append([]string{}, words...), "help"),
		}
		for _, args := range forms {
			code, out, errs := run(args...)
			if code != 0 || !strings.HasPrefix(out, want) || errs != "" {
				t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, firstLine(out), errs)
			}
			if !strings.Contains(out, d.summary) {
				t.Errorf("%q: help lacks the summary %q", args, d.summary)
			}
		}
	}
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// TestHelp_FlagsListed checks that a command's help lists every flag it
// accepts, aliases on the line of the flag they stand for.
func TestHelp_FlagsListed(t *testing.T) {
	cases := map[string][]string{
		"serve":        {"-config FILE", "-dev", "-listen ADDRESS", "-address HOST", "-port PORT", "-public-url URL"},
		"user add":     {"-email ADDRESS", "-name NAME", "-role ROLE", "-password\n", "-password-file FILE", "-generatepassword, -genpw, -genpwd\n", "(default presenter)"},
		"user list":    {"-role ROLE", "-json"},
		"audit verify": {"-pubkey KEY", "-anchor HASH"},
		"audit keygen": {"-out FILE"},
		"healthcheck":  {"-url URL", "(default http://127.0.0.1:8080/healthz)", "-address HOST", "-port PORT"},
		"version":      {"-json"},
		"config print": {"-config FILE", "-listen ADDRESS"},
	}
	for path, wants := range cases {
		_, out, _ := run(append(strings.Fields(path), "-help")...)
		for _, w := range wants {
			prefix := "  "
			if strings.HasPrefix(w, "(") {
				prefix = " "
			}
			if !strings.Contains(out, prefix+w) {
				t.Errorf("%s -help lacks %q:\n%s", path, w, out)
			}
		}
		if strings.Contains(out, "alias for") {
			t.Errorf("%s -help lists an alias as a flag of its own", path)
		}
	}
}

func TestHelp_Overview(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"-help"}, {"h"}} {
		code, out, _ := run(args...)
		if code != 0 || !strings.HasPrefix(out, "Plenum — ") {
			t.Fatalf("%q: %d %q", args, code, out)
		}
		for _, d := range cliDocs {
			if !strings.Contains(out, "  "+d.path+" ") {
				t.Errorf("%q: overview lacks %q", args, d.path)
			}
		}
	}
	for group := range cliGroups {
		for _, args := range [][]string{{"help", group}, {group, "-h"}, {group, "--help"}, {group, "help"}} {
			code, out, _ := run(args...)
			if code != 0 || !strings.HasPrefix(out, "Usage: plenum "+group+" SUBCOMMAND") || !strings.Contains(out, "Subcommands:") {
				t.Errorf("%q: %d %q", args, code, out)
			}
		}
		code, _, errs := run(group)
		if code != 1 || !strings.Contains(errs, "expected a subcommand") || !strings.Contains(errs, "Subcommands:") {
			t.Errorf("%s alone: %d %q", group, code, errs)
		}
		code, _, errs = run(group, "frob")
		if code != 1 || !strings.Contains(errs, `unknown subcommand "frob"`) || !strings.Contains(errs, "Subcommands:") {
			t.Errorf("%s frob: %d %q", group, code, errs)
		}
	}
	if code, _, errs := run("help", "frob"); code != 2 || !strings.Contains(errs, `unknown command "frob"`) {
		t.Fatal(code, errs)
	}
	if code, _, errs := run("help", "user", "frob"); code != 2 || !strings.Contains(errs, `unknown command "user frob"`) {
		t.Fatal(code, errs)
	}
}

// TestHelp_DocsMatchCommands keeps the help in step with the dispatcher:
// every documented command runs (it answers -help), and every group's
// subcommands are documented.
func TestHelp_DocsMatchCommands(t *testing.T) {
	for _, d := range cliDocs {
		if err := runCommand(append(strings.Fields(d.path), "-help"), "t", io.Discard, io.Discard); err != nil && !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%s: %v", d.path, err)
		}
	}
	for group := range cliGroups {
		if !strings.Contains(groupHelp(group), "  ") {
			t.Errorf("%s has no subcommands", group)
		}
	}
}

func TestFlagErrors_OneLineWithHint(t *testing.T) {
	cases := [][]string{
		{"user", "add", "-bogus"}, {"user", "list", "-x"}, {"config", "check", "-x"}, {"settings", "list", "-x"},
		{"audit", "keygen", "-x"}, {"healthcheck", "-x"}, {"version", "-x"}, {"migrate", "-x"}, {"serve", "-x"},
	}
	for _, args := range cases {
		code, out, errs := run(args...)
		if code != 1 || out != "" || strings.Count(errs, "\n") != 1 || !strings.Contains(errs, "-help\" for usage") {
			t.Errorf("%q: %d %q %q", args, code, out, errs)
		}
	}
	for _, args := range [][]string{{"migrate", "extra"}, {"version", "extra"}, {"healthcheck", "extra"}, {"user", "list", "extra"},
		{"audit", "keygen", "-out", "k", "extra"}, {"settings", "list", "extra"}, {"config", "check", "extra"}, {"serve", "extra"}} {
		if code, _, errs := run(args...); code != 1 || !strings.Contains(errs, `unexpected argument "extra"`) {
			t.Errorf("%q: %d %q", args, code, errs)
		}
	}
}

// stubStdin makes `user add -password` read from lines, as from a pipe,
// or with terminal set as typed on a terminal.
func stubStdin(t *testing.T, terminal bool, lines ...string) {
	t.Helper()
	oldIn, oldTerm, oldRead := cliStdin, stdinIsTerminal, readHidden
	t.Cleanup(func() { cliStdin, stdinIsTerminal, readHidden = oldIn, oldTerm, oldRead })
	cliStdin = strings.NewReader(strings.Join(lines, "\n"))
	stdinIsTerminal = func() bool { return terminal }
	next := 0
	readHidden = func() ([]byte, error) {
		if next >= len(lines) {
			return nil, errors.New("end of input")
		}
		next++
		return []byte(lines[next-1]), nil
	}
}

func userByEmail(t *testing.T, path, email string) *store.User {
	t.Helper()
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := openStore(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := st.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestUserAdd_PasswordOptions(t *testing.T) {
	path, dir := writeConfig(t, "")
	t.Setenv("PLENUM_PASSWORD", "")
	const good = "correct horse battery"

	// Generated, under each spelling.
	for i, flag := range []string{"-generatepassword", "-genpw", "-genpwd", "--genpw"} {
		email := []string{"g1@example.com", "g2@example.com", "g3@example.com", "g4@example.com"}[i]
		code, out, errs := run("user", "add", "-config", path, "-email", email, flag)
		pw, ok := strings.CutPrefix(strings.Split(out, "\n")[1], "password: ")
		if code != 0 || !ok || len(pw) < 20 || !strings.Contains(errs, "not shown again") {
			t.Fatalf("%s: %d %q %q", flag, code, out, errs)
		}
		if !auth.VerifyPassword(userByEmail(t, path, email).PasswordHash, pw) {
			t.Fatalf("%s: printed password does not sign in", flag)
		}
	}
	// -genpw wins over $PLENUM_PASSWORD.
	t.Setenv("PLENUM_PASSWORD", good)
	if code, out, _ := run("user", "add", "-config", path, "-email", "g5@example.com", "-genpw"); code != 0 || !strings.Contains(out, "password: ") {
		t.Fatal(code, out)
	}
	t.Setenv("PLENUM_PASSWORD", "")

	// Piped into -password: one line, kept as typed (inner spaces too).
	stubStdin(t, false, good, "ignored second line")
	if code, out, errs := run("user", "add", "-config", path, "-email", "p1@example.com", "-password"); code != 0 || strings.Contains(out, "password:") {
		t.Fatal(code, out, errs)
	}
	if !auth.VerifyPassword(userByEmail(t, path, "p1@example.com").PasswordHash, good) {
		t.Fatal("piped password not stored")
	}
	stubStdin(t, false, good+"\r")
	if code, _, errs := run("user", "add", "-config", path, "-email", "p2@example.com", "-password"); code != 0 {
		t.Fatal(code, errs)
	}
	if !auth.VerifyPassword(userByEmail(t, path, "p2@example.com").PasswordHash, good) {
		t.Fatal("CRLF not trimmed")
	}
	stubStdin(t, false)
	if code, _, errs := run("user", "add", "-config", path, "-email", "p3@example.com", "-password"); code != 1 || !strings.Contains(errs, "no password on standard input") {
		t.Fatal(code, errs)
	}
	stubStdin(t, false, "password")
	if code, _, errs := run("user", "add", "-config", path, "-email", "p3@example.com", "-password"); code != 1 || !strings.Contains(errs, "policy") {
		t.Fatal(code, errs)
	}

	// Typed on a terminal: a mismatch and a weak password are retried.
	stubStdin(t, true, "too short", good, "something else", good, good)
	code, out, errs := run("user", "add", "-config", path, "-email", "Tty@Example.com", "-password")
	if code != 0 || !strings.Contains(out, "created tty@example.com") || strings.Contains(out, good) {
		t.Fatal(code, out, errs)
	}
	for _, w := range []string{"Password for tty@example.com: ", "at least 12 characters", "do not match", "Repeat the password: "} {
		if !strings.Contains(errs, w) {
			t.Errorf("prompt output lacks %q: %q", w, errs)
		}
	}
	if strings.Contains(errs, good) {
		t.Fatal("the password was echoed")
	}
	if !auth.VerifyPassword(userByEmail(t, path, "tty@example.com").PasswordHash, good) {
		t.Fatal("typed password not stored")
	}
	stubStdin(t, true, "a", "b", "c")
	if code, _, errs := run("user", "add", "-config", path, "-email", "t2@example.com", "-password"); code != 1 || !strings.Contains(errs, "no acceptable password") {
		t.Fatal(code, errs)
	}
	stubStdin(t, true)
	if code, _, errs := run("user", "add", "-config", path, "-email", "t2@example.com", "-password"); code != 1 || !strings.Contains(errs, "reading the password") {
		t.Fatal(code, errs)
	}
	stubStdin(t, true, good)
	if code, _, errs := run("user", "add", "-config", path, "-email", "t2@example.com", "-password"); code != 1 || !strings.Contains(errs, "reading the password") {
		t.Fatal("repeat read error", code, errs)
	}

	// A password is never taken from the command line.
	for _, args := range [][]string{
		{"-password", "hunter2hunter2"}, {"-password=hunter2hunter2"}, {"--password=hunter2hunter2"},
	} {
		code, _, errs := run(append([]string{"user", "add", "-config", path, "-email", "x@example.com"}, args...)...)
		if code != 1 || !strings.Contains(errs, "-password takes no value") || strings.Contains(errs, "invalid boolean") {
			t.Errorf("%q: %d %q", args, code, errs)
		}
	}
	stubStdin(t, false, good)
	if code, _, errs := run("user", "add", "-config", path, "-email", "pt@example.com", "-password=true"); code != 0 {
		t.Fatal("-password=true", code, errs)
	}

	// Mistakes caught before anything is opened.
	pwFile := filepath.Join(dir, "pw")
	os.WriteFile(pwFile, []byte(good+"\nsecond line\n"), 0o600)
	empty := filepath.Join(dir, "empty")
	os.WriteFile(empty, []byte("\n"), 0o600)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-email", "x@example.com", "-password", "-genpw"}, "only one of"},
		{[]string{"-email", "x@example.com", "-password-file", pwFile, "-genpwd"}, "only one of"},
		{[]string{"-email", "x@example.com", "-password", "-password-file", pwFile}, "only one of"},
		{[]string{"-genpw"}, "-email is required"},
		{[]string{"-email", " ", "-genpw"}, "-email is required"},
		{[]string{"-email", "x@example.com", "-role", "owner"}, `unknown role "owner"`},
		{[]string{"-email", "x@example.com", "-password-file", empty}, "holds no password"},
	} {
		code, _, errs := run(append([]string{"user", "add", "-config", "/does/not/exist.yaml"}, c.args...)...)
		if c.want == "holds no password" {
			code, _, errs = run(append([]string{"user", "add", "-config", path}, c.args...)...)
		}
		if code != 1 || !strings.Contains(errs, c.want) {
			t.Errorf("%q: %d %q, want %q", c.args, code, errs, c.want)
		}
	}
	if code, _, errs := run("user", "add", "-config", path, "-email", "f@example.com", "-password-file", pwFile); code != 0 {
		t.Fatal(code, errs)
	}
	if !auth.VerifyPassword(userByEmail(t, path, "f@example.com").PasswordHash, good) {
		t.Fatal("-password-file should use the first line")
	}
}

func TestUserList(t *testing.T) {
	path, _ := writeConfig(t, "")
	if code, out, _ := run("user", "list", "-config", path); code != 0 || out != "no accounts\n" {
		t.Fatal(code, out)
	}
	if code, out, _ := run("user", "list", "-config", path, "-json"); code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatal(code, out)
	}
	t.Setenv("PLENUM_PASSWORD", "correct horse battery")
	for _, u := range [][]string{
		{"-email", "ada@example.com", "-role", "admin", "-name", "Ada Lovelace"},
		{"-email", "bo@example.com"}, {"-email", "cy@example.com", "-role", "analyst"}, {"-email", "di@example.com"},
	} {
		if code, _, errs := run(append([]string{"user", "add", "-config", path}, u...)...); code != 0 {
			t.Fatal(code, errs)
		}
	}
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	old := timeNow
	timeNow = func() time.Time { return now }
	t.Cleanup(func() { timeNow = old })
	cfg, _ := loadConfig(path)
	st, err := openStore(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(email string, f func(*store.User)) {
		u, err := st.GetUserByEmail(context.Background(), email)
		if err != nil {
			t.Fatal(err)
		}
		f(u)
		if err := st.UpdateUser(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	edit("ada@example.com", func(u *store.User) { u.MFAEnabled, u.LastLogin = true, now.Add(-time.Hour).UnixMilli() })
	edit("bo@example.com", func(u *store.User) { u.Disabled = true })
	edit("cy@example.com", func(u *store.User) { u.LockedUntil = now.Add(time.Minute).UnixMilli() })
	edit("di@example.com", func(u *store.User) { u.LockedUntil, u.OIDCSubject = now.Add(-time.Minute).UnixMilli(), "sub-1" })
	st.Close()

	code, out, _ := run("user", "list", "-config", path)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 5 || !strings.HasPrefix(lines[0], "EMAIL ") || !strings.Contains(lines[0], "LAST SIGN-IN") {
		t.Fatal(code, out)
	}
	want := map[string][]string{
		"ada@example.com": {"Ada Lovelace", "admin", "yes", "active", "2026-03-04 04:06:07 UTC"},
		"bo@example.com":  {" - ", "presenter", " no ", "disabled", "never"},
		"cy@example.com":  {"analyst", "locked"},
		"di@example.com":  {"presenter", "active"},
	}
	for _, l := range lines[1:] {
		email := strings.Fields(l)[0]
		for _, w := range want[email] {
			if !strings.Contains(l, w) {
				t.Errorf("%s line lacks %q: %q", email, w, l)
			}
		}
	}
	// Columns line up.
	col := strings.Index(lines[0], "ROLE")
	for _, l := range lines[1:] {
		if r := l[col:]; !strings.HasPrefix(r, "admin") && !strings.HasPrefix(r, "presenter") && !strings.HasPrefix(r, "analyst") {
			t.Errorf("ROLE column misaligned: %q", l)
		}
	}

	code, out, _ = run("user", "list", "-config", path, "-role", "presenter", "-json")
	var got []listedUser
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || len(got) != 2 {
		t.Fatal(code, out)
	}
	if got[0].Email != "bo@example.com" || got[0].Status != "disabled" || got[0].LastLogin != "" || got[1].Email != "di@example.com" || !got[1].SSO || got[0].CreatedAt == "" {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(out, "password") || strings.Contains(out, "totp") {
		t.Fatal("list leaks secrets:", out)
	}
	code, out, _ = run("user", "list", "-config", path, "-role", "admin", "-json")
	if code != 0 || !strings.Contains(out, `"last_login": "2026-03-04T04:06:07Z"`) || !strings.Contains(out, `"mfa": true`) {
		t.Fatal(code, out)
	}
	if code, _, errs := run("user", "list", "-config", path, "-role", "owner"); code != 1 || !strings.Contains(errs, `unknown role "owner"`) {
		t.Fatal(code, errs)
	}
}
