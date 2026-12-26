// Command aur-mcp serves the AUR MCP tools over stdio.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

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

	srv := mcpserver.New(mcpserver.Deps{
		Account: sshx.New(),
		RPC:     rpc.New(version),
		Version: version,
	})
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
