package app

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

// cliDoc describes one command for the help output.
type cliDoc struct {
	// path is the command as typed after "plenum", e.g. "user add".
	path string
	// synopsis follows the path in the usage line.
	synopsis string
	// summary is one line for the command list.
	summary string
	// details is shown below the usage line of the command's own help.
	details string
}

// cliDocs lists every command in the order of `plenum help`.
var cliDocs = []cliDoc{
	{path: "serve", synopsis: "[flags]", summary: "Run the server (the default when no command is given)",
		details: `Starts the HTTP server with the configuration file. Listen flags override
server.listen and server.public_url: -listen 0.0.0.0:8080, or -address 0.0.0.0
and/or -port 9000. When only the port changes and public_url points at
localhost, it follows the new port.`},
	{path: "user add", synopsis: "-email ADDRESS [-role ROLE] [-name NAME] [password option] [flags]", summary: "Create an operator account",
		details: `Creates an account that signs in with e-mail and password. Pick at most one
password option:

  -password            ask for the password (typed twice, not shown). When
                       input is not a terminal, one line is read from it:
                       printf '%s\n' "$PW" | plenum user add -email ... -password
  -password-file FILE  read the password from the first line of FILE
  -generatepassword    generate a random password and print it once
                       (aliases -genpw and -genpwd)

Without one, the password comes from $PLENUM_PASSWORD, else one is generated
and printed. The password must meet auth.password_min_length and must not be
too common. A password is never accepted as a command-line value, because
other users of the machine could see it in the process list.`},
	{path: "user list", synopsis: "[-role ROLE] [-json] [flags]", summary: "List operator accounts",
		details: `Lists every account with its e-mail address, name, role, whether multi-factor
authentication is on, whether it is active or disabled, and when it last
signed in. -json prints the same as a JSON array.`},
	{path: "migrate", synopsis: "[flags]", summary: "Apply database migrations and exit",
		details: `Opens the database, applies any pending migrations and prints the schema
version. The server also migrates when it starts.`},
	{path: "audit verify", synopsis: "FILE [-pubkey KEY] [-anchor HASH]", summary: "Verify a signed audit export (hash chain and Ed25519 signature)",
		details: `Checks the hash chain of an audit export and, with -pubkey, its Ed25519
signature. Exits with 1 when the export fails verification.`},
	{path: "audit keygen", synopsis: "-out FILE", summary: "Create an Ed25519 audit signing key",
		details: `Writes the private key to FILE (which must not exist) and the public key to
FILE.pub.`},
	{path: "config check", synopsis: "[flags]", summary: "Validate the configuration and exit"},
	{path: "config print", synopsis: "[flags]", summary: "Print the effective configuration (secrets redacted)"},
	{path: "settings list", synopsis: "[flags]", summary: "List the settings changed in the admin interface"},
	{path: "settings reset", synopsis: "[KEY...] [flags]", summary: "Drop admin-interface changes (all, or the keys named)",
		details: `Removes settings changed in Admin → Settings so the configuration file applies
again: all of them, or only the keys named (a key also resets the keys below
it, e.g. "auth" resets every auth.* setting). Running servers apply the reset
within seconds. Use it when a change locks administrators out.`},
	{path: "healthcheck", synopsis: "[-url URL] [-address HOST] [-port N]", summary: "Exit 0 if the server answers /healthz"},
	{path: "version", synopsis: "[-json]", summary: "Print version, source commit, build date and Go toolchain"},
	{path: "help", synopsis: "[COMMAND [SUBCOMMAND]]", summary: "Show help for a command"},
}

// cliGroups are the commands that take a subcommand.
var cliGroups = map[string]string{
	"user":     "Manage operator accounts (administrators, presenters and analysts).",
	"audit":    "Verify signed audit exports and create audit signing keys.",
	"config":   "Validate or print the configuration.",
	"settings": "Manage the settings changed in the admin interface (Admin → Settings).",
}

const cliFooter = `The configuration file is -config FILE, else $PLENUM_CONFIG, else ./plenum.yaml
if it exists, else built-in development defaults.
`

func findDoc(path string) (cliDoc, bool) {
	for _, d := range cliDocs {
		if d.path == path {
			return d, true
		}
	}
	return cliDoc{}, false
}

// usageText is the overview printed by `plenum help`.
func usageText() string {
	var b strings.Builder
	b.WriteString("Plenum — live polls, quizzes, word clouds and Q&A.\n\nUsage:\n  plenum [COMMAND] [SUBCOMMAND] [flags]\n\nCommands:\n")
	for _, d := range cliDocs {
		fmt.Fprintf(&b, "  %-16s %s\n", d.path, d.summary)
	}
	b.WriteString("\nRun \"plenum help COMMAND\" or \"plenum COMMAND -help\" for its flags,\n" +
		"for example \"plenum user add -help\".\n\n")
	b.WriteString(cliFooter)
	return b.String()
}

// groupHelp is the help for a command that takes a subcommand.
func groupHelp(group string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: plenum %s SUBCOMMAND [flags]\n\n%s\n\nSubcommands:\n", group, cliGroups[group])
	for _, d := range cliDocs {
		if sub, ok := strings.CutPrefix(d.path, group+" "); ok {
			fmt.Fprintf(&b, "  %-10s %s\n", sub, d.summary)
		}
	}
	fmt.Fprintf(&b, "\nRun \"plenum %s SUBCOMMAND -help\" for its flags.\n", group)
	return b.String()
}

// isHelpArg reports whether a is a request for help.
func isHelpArg(a string) bool {
	switch a {
	case "-h", "-help", "--help", "help":
		return true
	}
	return false
}

// subcommand picks the subcommand of a group. It answers a help request
// (printed to stdout, flag.ErrHelp) and rejects a missing or unknown
// subcommand before any configuration is loaded.
func subcommand(group string, args []string, stdout io.Writer) (string, []string, error) {
	if len(args) == 0 {
		return "", nil, fmt.Errorf("%s: expected a subcommand\n\n%s", group, groupHelp(group))
	}
	if isHelpArg(args[0]) {
		fmt.Fprint(stdout, groupHelp(group))
		return "", nil, flag.ErrHelp
	}
	if _, ok := findDoc(group + " " + args[0]); !ok {
		return "", nil, fmt.Errorf("%s: unknown subcommand %q\n\n%s", group, args[0], groupHelp(group))
	}
	return args[0], args[1:], nil
}

// cmdHelp implements `plenum help [COMMAND [SUBCOMMAND]]`.
func cmdHelp(args []string, stdout io.Writer) error {
	path := strings.Join(args, " ")
	switch {
	case path == "" || path == "help" || isHelpArg(path):
		fmt.Fprint(stdout, usageText())
		return nil
	case cliGroups[path] != "":
		fmt.Fprint(stdout, groupHelp(path))
		return nil
	}
	if _, ok := findDoc(path); !ok {
		return &usageError{fmt.Errorf("help: unknown command %q\n\n%s", path, usageText())}
	}
	// Each command prints its own help, flags included.
	return runCommand(append(args, "-help"), "", stdout, io.Discard)
}

// usageError makes Main exit with 2 (a command line that cannot work).
type usageError struct{ error }

func (e *usageError) Unwrap() error { return e.error }

// cmdFlags is a flag set with help output for one command.
type cmdFlags struct {
	*flag.FlagSet
	path    string
	aliases map[string]string // alias -> flag it stands for
}

func newCmd(path string) *cmdFlags {
	return &cmdFlags{FlagSet: flag.NewFlagSet(path, flag.ContinueOnError), path: path, aliases: map[string]string{}}
}

// alias makes each name another spelling of the flag primary.
func (c *cmdFlags) alias(primary string, names ...string) {
	f := c.Lookup(primary)
	for _, n := range names {
		c.Var(f.Value, n, "alias for -"+primary)
		c.aliases[n] = primary
	}
}

// parse parses args. A help request (-h, -help, --help, or "help" as the
// first argument) prints the command's help to stdout and returns
// flag.ErrHelp; a mistake returns the error with a hint, and
// the usual flag-package output (the whole flag list on stderr) is dropped.
func (c *cmdFlags) parse(args []string, stdout io.Writer) error {
	if len(args) > 0 && args[0] == "help" {
		c.writeHelp(stdout)
		return flag.ErrHelp
	}
	var buf bytes.Buffer
	c.SetOutput(&buf)
	c.Usage = func() {}
	err := c.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		c.writeHelp(stdout)
		return err
	}
	if err != nil {
		return fmt.Errorf("%s: %w (run \"plenum %s -help\" for usage)", c.path, err, c.path)
	}
	return nil
}

// noArgs rejects arguments left over after the flags.
func (c *cmdFlags) noArgs() error {
	if c.NArg() > 0 {
		return fmt.Errorf("%s: unexpected argument %q (run \"plenum %s -help\" for usage)", c.path, c.Arg(0), c.path)
	}
	return nil
}

func (c *cmdFlags) writeHelp(w io.Writer) {
	d, _ := findDoc(c.path)
	fmt.Fprintf(w, "Usage: plenum %s %s\n\n%s.\n", c.path, d.synopsis, d.summary)
	if d.details != "" {
		fmt.Fprintf(w, "\n%s\n", d.details)
	}
	byPrimary := map[string][]string{}
	for a, p := range c.aliases {
		byPrimary[p] = append(byPrimary[p], a)
	}
	var names []string
	c.VisitAll(func(f *flag.Flag) {
		if _, isAlias := c.aliases[f.Name]; !isAlias {
			names = append(names, f.Name)
		}
	})
	if len(names) > 0 {
		fmt.Fprint(w, "\nFlags:\n")
	}
	for _, n := range names {
		f := c.Lookup(n)
		value, usage := flag.UnquoteUsage(f)
		line := "  -" + n
		if a := byPrimary[n]; len(a) > 0 {
			sort.Strings(a)
			line += ", -" + strings.Join(a, ", -")
		}
		if value != "" {
			line += " " + strings.ToUpper(value)
		}
		if def := f.DefValue; def != "" && def != "0" && def != "false" {
			usage += fmt.Sprintf(" (default %s)", def)
		}
		fmt.Fprintf(w, "%s\n      %s\n", line, strings.ReplaceAll(usage, "\n", "\n      "))
	}
	if c.Lookup("config") != nil {
		fmt.Fprintf(w, "\n%s", cliFooter)
	}
}
