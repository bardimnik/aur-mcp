// Command aur-mcp serves the AUR MCP tools over stdio.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/gitx"
	"github.com/bardimnik/aur-mcp/internal/mcpserver"
	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/sshx"
)

// version is the build version, overridden at link time if needed.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses args and either prints the version or serves MCP over
// stdio. It returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("aur-mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var showVersion bool
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	var root string
	fs.StringVar(&root, "root", "", "root directory for AUR package working copies (default: ~/aur-pkgs)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "aur-mcp: unexpected argument %q\n", fs.Arg(0))
		return 1
	}
	if showVersion {
		fmt.Fprintf(stdout, "aur-mcp %s\n", version)
		return 0
	}
	if root != "" && !filepath.IsAbs(root) {
		fmt.Fprintf(stderr, "aur-mcp: --root must be an absolute path: %q\n", root)
		return 1
	}
	if root == "" {
		root = defaultRoot()
	}

	srv := mcpserver.New(mcpserver.Deps{
		Account: sshx.New(),
		RPC:     rpc.New(version),
		Git:     gitx.New(root),
		Version: version,
	})
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// defaultRoot returns ~/aur-pkgs, or "" when the home directory cannot be
// determined; gitx then reports the error when a tool is called.
func defaultRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "aur-pkgs")
}
