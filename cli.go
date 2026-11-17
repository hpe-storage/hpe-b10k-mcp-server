/*
 * Copyright (c) 2026, Hewlett Packard Enterprise Development LP.
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the “Software”), to
 * deal in the Software without restriction, including without limitation the
 * rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
 * sell copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in
 * all copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED “AS IS”, WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 * FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */

package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/hpe-storage/hpe-b10k-mcp-server/credentials"
	"github.com/hpe-storage/hpe-b10k-mcp-server/version"
	"golang.org/x/term"
)

const usage = `Usage:
  hpe-b10k-mcp-server                               run as MCP server (stdin/stdout)
  hpe-b10k-mcp-server list                          list configured arrays
  hpe-b10k-mcp-server add <name> <array> <username> add or update an array entry
  hpe-b10k-mcp-server remove <name> [<user>]        remove an array entry
  hpe-b10k-mcp-server tools [subcommand]            enable/disable tools individually or by tag (run 'tools help' for details)
  hpe-b10k-mcp-server version                       print the server version

Options for 'add':
  --verify-cert         enable TLS certificate verification (default: false)
  --ca-cert <path>      path to a PEM file containing a certificate or chain
                        to pin the array connection to (implies verification
                        against that certificate instead of --verify-cert)
  --stdin               read the password from stdin instead of an
                        interactive prompt (required when stdin is not a
                        terminal)
`

func printUsage() { _, _ = fmt.Fprint(os.Stderr, usage) }

// runCLI handles subcommands.  Returns false if no subcommand was given (caller
// should start the MCP server), true once a CLI command has been executed.
func runCLI(args []string) bool {
	if len(args) == 0 {
		return false
	}

	switch args[0] {
	case "list":
		cmdList()
	case "add":
		cmdAdd(args[1:])
	case "remove":
		cmdRemove(args[1:])
	case "tools":
		cmdTools(args[1:])
	case "version", "-v", "--version":
		fmt.Println(version.Version)
	case "-h", "--help", "help":
		printUsage()
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown command: %q\n\n", args[0])
		printUsage()
		os.Exit(1)
	}
	return true
}

func credDir() string {
	dir, err := credentials.BinaryDir()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return dir
}

// loadOrEmpty loads the configuration file, returning an empty config if the
// file does not yet exist.  Any other error (bad permissions, bad JSON, …)
// is fatal.
func loadOrEmpty(dir string) credentials.Config {
	cfg, err := credentials.LoadFromDir(dir)
	if err == nil {
		return cfg
	}
	if errors.Is(err, os.ErrNotExist) {
		return credentials.Config{Arrays: credentials.Store{}}
	}
	_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
	return credentials.Config{}
}

func cmdList() {
	dir := credDir()
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Printf("No configuration file found (%s). Use 'add' to create one.\n", credentials.ConfigFileName)
			return
		}
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if len(cfg.Arrays) == 0 {
		fmt.Println("No arrays configured.")
		return
	}

	names := make([]string, 0, len(cfg.Arrays))
	for name := range cfg.Arrays {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		return credentials.AliasBase(names[i]) < credentials.AliasBase(names[j])
	})

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tARRAY\tUSERNAME\tVERIFY CERT\tCA CERT PIN")
	for _, name := range names {
		cred := cfg.Arrays[name]
		verifyCert := "no"
		if cred.SSLConfiguration.VerifyHostCertificate {
			verifyCert = "yes"
		}
		caCertPin := "no"
		if cred.SSLConfiguration.CACertPEM != "" {
			caCertPin = "yes"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", credentials.AliasBase(name), cred.Array, cred.Username, verifyCert, caCertPin)
	}
	_ = w.Flush()
}

// reorderFlagsFirst splits args into recognized flag tokens and positional
// arguments, regardless of where the flags appear. flag.FlagSet.Parse stops
// scanning at the first non-flag argument, so a supported flag placed after
// the documented positional arguments (e.g. "add <name> <array> <user>
// --stdin" or "add <name> <array> <user> --ca-cert <path>", this repo's
// established convention -- see README.md) would otherwise be silently left
// as an extra positional argument instead of being parsed. Unrecognized
// hyphen-prefixed tokens remain positional so valid values like a username
// of "-alice" are preserved. valueFlags names the recognized flags (without
// leading dashes) that consume the next token as their value, unless given
// in "--flag=value" form.
func reorderFlagsFirst(args []string, knownFlags, valueFlags map[string]bool) (flagArgs, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			positional = append(positional, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		hasInlineValue := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			hasInlineValue = true
			name = name[:eq]
		}
		if !knownFlags[name] {
			positional = append(positional, a)
			continue
		}
		flagArgs = append(flagArgs, a)
		if hasInlineValue {
			continue // value already attached via --flag=value
		}
		if valueFlags[name] && i+1 < len(args) {
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}
	return flagArgs, positional
}

func cmdAdd(args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	verifyCert := fs.Bool("verify-cert", false, "enable TLS certificate verification")
	caCertPath := fs.String("ca-cert", "", "path to a PEM file with a certificate or chain to pin the array connection to")
	stdinPassword := fs.Bool("stdin", false, "read the password from stdin instead of an interactive prompt (required when stdin is not a terminal)")
	fs.Usage = func() { _, _ = fmt.Fprint(os.Stderr, usage) }

	flagArgs, positional := reorderFlagsFirst(args, map[string]bool{
		"stdin":       true,
		"verify-cert": true,
		"ca-cert":     true,
	}, map[string]bool{
		"ca-cert": true,
	})
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(1)
	}

	if len(positional) != 3 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: hpe-b10k-mcp-server add <name> <array> <user> [--verify-cert] [--ca-cert <path>] [--stdin]")
		os.Exit(1)
	}
	name, array, username := positional[0], positional[1], positional[2]

	if strings.Contains(name, "/") {
		_, _ = fmt.Fprintln(os.Stderr, "error: name must not contain '/'")
		os.Exit(1)
	}
	if strings.IndexFunc(name, unicode.IsSpace) >= 0 || strings.IndexFunc(username, unicode.IsSpace) >= 0 {
		_, _ = fmt.Fprintln(os.Stderr, "error: name and username must not contain whitespace")
		os.Exit(1)
	}
	if strings.Contains(username, "/") {
		_, _ = fmt.Fprintln(os.Stderr, "error: username must not contain '/'")
		os.Exit(1)
	}

	var caCertPEM string
	if *caCertPath != "" {
		data, err := os.ReadFile(*caCertPath)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "error reading CA certificate %s: %v\n", *caCertPath, err)
			os.Exit(1)
		}
		if _, err := credentials.ParseCACertPool(string(data)); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "error: %s does not contain a valid PEM certificate: %v\n", *caCertPath, err)
			os.Exit(1)
		}
		caCertPEM = string(data)
	}

	password, err := promptPassword(fmt.Sprintf("Password for %s@%s: ", username, array), *stdinPassword)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error reading password: %v\n", err)
		os.Exit(1)
	}
	if password == "" {
		_, _ = fmt.Fprintln(os.Stderr, "error: password must not be empty")
		os.Exit(1)
	}

	dir := credDir()
	cfg := loadOrEmpty(dir)
	if cfg.Arrays == nil {
		cfg.Arrays = credentials.Store{}
	}

	cfg.Arrays[name+"/"+username] = credentials.ArrayCredential{
		Array:    array,
		Username: username,
		Password: password,
		SSLConfiguration: credentials.SSLConfiguration{
			VerifyHostCertificate: *verifyCert,
			CACertPEM:             caCertPEM,
		},
	}

	if err := credentials.SaveToDir(dir, cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Added %q → %s\n", name, array)
}

func cmdRemove(args []string) {
	if len(args) < 1 || len(args) > 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: hpe-b10k-mcp-server remove <name> [<user>]")
		os.Exit(1)
	}
	name := args[0]
	username := ""
	if len(args) == 2 {
		username = args[1]
	}

	dir := credDir()
	cfg, err := credentials.LoadFromDir(dir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	// Build the composite key to look up.  If a username was given, try
	// "name/user" first, then fall back to scanning for a matching entry.
	var removeKey string
	if username != "" {
		composite := name + "/" + username
		if _, ok := cfg.Arrays[composite]; ok {
			removeKey = composite
		}
	}
	if removeKey == "" {
		// Try exact key match (handles both old "lab" and explicit "lab/alice").
		// When a username is given, only accept the exact-key match if it belongs to that user.
		if cred, ok := cfg.Arrays[name]; ok {
			if username == "" || strings.EqualFold(cred.Username, username) {
				removeKey = name
			}
		}
	}
	if removeKey == "" {
		// Scan for entries whose alias base matches, optionally filtered by username.
		var matches []string
		normName := strings.ToLower(name)
		for key, cred := range cfg.Arrays {
			if strings.ToLower(credentials.AliasBase(key)) == normName {
				if username == "" || strings.EqualFold(cred.Username, username) {
					matches = append(matches, key)
				}
			}
		}
		switch len(matches) {
		case 1:
			removeKey = matches[0]
		case 0:
			if username != "" {
				_, _ = fmt.Fprintf(os.Stderr, "error: no entry for user %q on %q\n", username, name)
			} else {
				_, _ = fmt.Fprintf(os.Stderr, "error: no entry named %q\n", name)
			}
			os.Exit(1)
		default:
			_, _ = fmt.Fprintf(os.Stderr, "error: multiple entries match %q — specify a username:\n", name)
			for _, key := range matches {
				_, _ = fmt.Fprintf(os.Stderr, "  hpe-b10k-mcp-server remove %s %s\n", name, cfg.Arrays[key].Username)
			}
			os.Exit(1)
		}
	}

	delete(cfg.Arrays, removeKey)

	if err := credentials.SaveToDir(dir, cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Removed %q\n", removeKey)
}

// promptPassword prints prompt and reads a password from the terminal without
// echo. If stdin is not a terminal, allowStdin must be true (via the --stdin
// flag) to explicitly opt into reading the password from stdin; otherwise it
// errors rather than silently consuming whatever data happens to be sitting
// in the stdin buffer.
func promptPassword(prompt string, allowStdin bool) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		pw, err := term.ReadPassword(fd)
		_, _ = fmt.Fprintln(os.Stderr) // newline after hidden input
		if err != nil {
			return "", err
		}
		return string(pw), nil
	}
	if !allowStdin {
		return "", errors.New("stdin is not a terminal; re-run with --stdin to read the password from stdin explicitly, or run 'add' from an interactive terminal")
	}
	// Explicit non-interactive path: read the full line (not just the first
	// whitespace-delimited token, unlike fmt.Fscanln) so passwords containing
	// spaces work, and confirm what was read without ever echoing the
	// password itself, so scripted/piped usage is auditable.
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw != "" {
		_, _ = fmt.Fprintf(os.Stderr, "Password accepted via non-interactive stdin, length %d\n", len(pw))
	}
	return pw, nil
}
