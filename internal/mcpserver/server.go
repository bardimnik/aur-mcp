// Package mcpserver wires the aur-mcp tools into an MCP server.
package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/tools"
)

// Deps holds the backends and version used to build the server.
type Deps struct {
	Account tools.Account
	RPC     tools.PkgInfo
	Git     tools.GitRepos
	Version string
}

// New returns an MCP server named "aur-mcp" with all tools registered.
func New(d Deps) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "aur-mcp", Version: d.Version}, nil)
	tools.Register(srv, tools.Deps{Account: d.Account, RPC: d.RPC, Git: d.Git})
	return srv
}
