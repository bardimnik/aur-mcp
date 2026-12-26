// Command aur-mcp serves the AUR MCP tools over stdio.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/mcpserver"
	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/sshx"
)

// version is the build version, overridden at link time if needed.
var version = "dev"

func main() {
	fs := flag.NewFlagSet("aur-mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var showVersion bool
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(1)
	}
	if showVersion {
		fmt.Printf("aur-mcp %s\n", version)
		return
	}

	srv := mcpserver.New(mcpserver.Deps{
		Account: sshx.New(),
		RPC:     rpc.New(version),
		Version: version,
	})
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
