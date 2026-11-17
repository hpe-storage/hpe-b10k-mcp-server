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
	"flag"
	"fmt"
	"os"
	"text/tabwriter"

	mcpserver "github.com/hpe-storage/hpe-b10k-mcp-server/mcp-server"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolconfig"
	"github.com/hpe-storage/hpe-b10k-mcp-server/toolregistry"
)

const toolsUsage = `Usage:
  hpe-b10k-mcp-server tools                     interactive tool enable/disable UI
  hpe-b10k-mcp-server tools list                 list all tools, tags, and enabled state
  hpe-b10k-mcp-server tools enable <name>        enable a single tool
  hpe-b10k-mcp-server tools disable <name>       disable a single tool
  hpe-b10k-mcp-server tools enable --tag <tag>   enable every tool in a tag
  hpe-b10k-mcp-server tools disable --tag <tag>  disable every tool in a tag
  hpe-b10k-mcp-server tools reset <name>         remove a tool's override (reverts to enabled)
  hpe-b10k-mcp-server tools reset --tag <tag>    remove a tag's override
`

func printToolsUsage() { _, _ = fmt.Fprint(os.Stderr, toolsUsage) }

// cmdTools dispatches the `tools` subcommand and its children.
func cmdTools(args []string) {
	if len(args) == 0 {
		runToolsTUI()
		return
	}

	switch args[0] {
	case "list":
		cmdToolsList()
	case "enable":
		cmdToolsSetEnabled(args[1:], true)
	case "disable":
		cmdToolsSetEnabled(args[1:], false)
	case "reset":
		cmdToolsReset(args[1:])
	case "-h", "--help", "help":
		printToolsUsage()
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown tools subcommand: %q\n\n", args[0])
		printToolsUsage()
		os.Exit(1)
	}
}

// buildCatalog constructs a throwaway MCP server purely to enumerate every
// tool's name, tag, and description. No network activity or credential
// loading is performed, and the server is never Run() — it exists only to
// walk the same registerTools() wiring the real server uses, so the CLI's
// view of available tools/tags can never drift from what actually gets
// registered. Unlike a full NewMCPServer, this does not start the
// tools-config.json fsnotify watcher or the idle-session cleanup goroutine,
// avoiding extra background goroutines and log output for a short-lived CLI
// invocation.
func buildCatalog() []toolregistry.Info {
	s := mcpserver.NewCatalogServer()
	return s.ToolCatalog()
}

func catalogNames(catalog []toolregistry.Info) map[string]bool {
	names := make(map[string]bool, len(catalog))
	for _, info := range catalog {
		names[info.Name] = true
	}
	return names
}

func catalogTags(catalog []toolregistry.Info) map[string]bool {
	tags := make(map[string]bool)
	for _, info := range catalog {
		tags[info.Tag] = true
	}
	return tags
}

func cmdToolsList() {
	catalog := buildCatalog()
	if len(catalog) == 0 {
		fmt.Println("No tools registered.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(w, "TAG\tNAME\tENABLED\tDESCRIPTION")
	for _, info := range catalog {
		enabled := "yes"
		if !info.Enabled {
			enabled = "no"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", info.Tag, info.Name, enabled, info.Description)
	}
	_ = w.Flush()
}

// cmdToolsSetEnabled implements `tools enable`/`tools disable`, applied to
// either a single tool by name or every tool in a tag via --tag.
func cmdToolsSetEnabled(args []string, enabled bool) {
	verb := "disable"
	if enabled {
		verb = "enable"
	}
	fs := flag.NewFlagSet("tools "+verb, flag.ContinueOnError)
	tag := fs.String("tag", "", "apply to every tool in this tag instead of a single tool by name")
	fs.Usage = printToolsUsage
	if err := fs.Parse(args); err != nil {
		// fs.Parse already invoked fs.Usage() (printToolsUsage) and printed
		// the parse error itself; just set our exit-code-1 convention.
		os.Exit(1)
	}

	catalog := buildCatalog()
	dir := credDir()
	cfg := loadToolConfigOrEmpty(dir)

	switch {
	case *tag != "" && fs.NArg() != 0:
		_, _ = fmt.Fprintln(os.Stderr, "error: specify either a tool name or --tag, not both")
		os.Exit(1)
	case *tag != "":
		if !catalogTags(catalog)[*tag] {
			_, _ = fmt.Fprintf(os.Stderr, "error: unknown tag %q (run 'tools list' to see valid tags)\n", *tag)
			os.Exit(1)
		}
		if cfg.Tags == nil {
			cfg.Tags = map[string]toolconfig.ToolOverride{}
		}
		cfg.Tags[*tag] = toolconfig.ToolOverride{Enabled: enabled}
		saveToolConfig(dir, cfg)
		fmt.Printf("%sd tag %q\n", verb, *tag)
	case fs.NArg() == 1:
		name := fs.Arg(0)
		if !catalogNames(catalog)[name] {
			_, _ = fmt.Fprintf(os.Stderr, "error: unknown tool %q (run 'tools list' to see valid tools)\n", name)
			os.Exit(1)
		}
		if cfg.Tools == nil {
			cfg.Tools = map[string]toolconfig.ToolOverride{}
		}
		cfg.Tools[name] = toolconfig.ToolOverride{Enabled: enabled}
		saveToolConfig(dir, cfg)
		fmt.Printf("%sd tool %q\n", verb, name)
	default:
		_, _ = fmt.Fprintln(os.Stderr, "error: specify a tool name or --tag <tag>")
		printToolsUsage()
		os.Exit(1)
	}
}

// cmdToolsReset removes a previously stored override, reverting a tool or
// tag to its default (enabled) state.
func cmdToolsReset(args []string) {
	// See cmdToolsSetEnabled's comment on ContinueOnError vs ExitOnError.
	fs := flag.NewFlagSet("tools reset", flag.ContinueOnError)
	tag := fs.String("tag", "", "reset a tag override instead of a single tool by name")
	fs.Usage = printToolsUsage
	if err := fs.Parse(args); err != nil {
		os.Exit(1)
	}

	dir := credDir()
	cfg := loadToolConfigOrEmpty(dir)
	catalog := buildCatalog()

	switch {
	case *tag != "" && fs.NArg() != 0:
		_, _ = fmt.Fprintln(os.Stderr, "error: specify either a tool name or --tag, not both")
		os.Exit(1)
	case *tag != "":
		if !catalogTags(catalog)[*tag] {
			_, _ = fmt.Fprintf(os.Stderr, "error: unknown tag %q (run 'tools list' to see valid tags)\n", *tag)
			os.Exit(1)
		}
		delete(cfg.Tags, *tag)
		saveToolConfig(dir, cfg)
		fmt.Printf("Reset tag %q to default (enabled)\n", *tag)
	case fs.NArg() == 1:
		name := fs.Arg(0)
		if !catalogNames(catalog)[name] {
			_, _ = fmt.Fprintf(os.Stderr, "error: unknown tool %q (run 'tools list' to see valid tools)\n", name)
			os.Exit(1)
		}
		delete(cfg.Tools, name)
		saveToolConfig(dir, cfg)
		fmt.Printf("Reset tool %q to default (enabled)\n", name)
	default:
		_, _ = fmt.Fprintln(os.Stderr, "error: specify a tool name or --tag <tag>")
		printToolsUsage()
		os.Exit(1)
	}
}

// loadToolConfigOrEmpty loads tools-config.json, treating any error as fatal
// (unlike credentials, a missing file is not an error here — LoadFromDir
// already returns an empty Config in that case).
func loadToolConfigOrEmpty(dir string) toolconfig.Config {
	cfg, err := toolconfig.LoadFromDir(dir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return cfg
}

func saveToolConfig(dir string, cfg toolconfig.Config) {
	if err := toolconfig.SaveToDir(dir, cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
