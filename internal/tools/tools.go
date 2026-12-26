// Package tools registers the MCP tools exposed by aur-mcp.
//
// Tools depend only on the Account, PkgInfo and GitRepos interfaces; the
// concrete implementations live in the sshx, rpc and gitx packages. This
// package never runs processes or HTTP requests itself.
package tools

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/gitx"
	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/sshx"
)

// Account performs AUR maintainer actions over SSH.
type Account interface {
	Vote(ctx context.Context, pkgbase string) (sshx.Result, error)
	Unvote(ctx context.Context, pkgbase string) (sshx.Result, error)
	Flag(ctx context.Context, pkgbase, comment string) (sshx.Result, error)
	Unflag(ctx context.Context, pkgbase string) (sshx.Result, error)
	Adopt(ctx context.Context, pkgbase string) (sshx.Result, error)
	Disown(ctx context.Context, pkgbase string) (sshx.Result, error)
	Restore(ctx context.Context, pkgbase string) (sshx.Result, error)
	SetKeywords(ctx context.Context, pkgbase string, keywords []string) (sshx.Result, error)
	SetComaintainers(ctx context.Context, pkgbase string, usernames []string) (sshx.Result, error)
	ListRepos(ctx context.Context) (sshx.Result, error)
	Help(ctx context.Context) (sshx.Result, error)
}

// PkgInfo queries the AUR RPC v5 API.
type PkgInfo interface {
	Search(ctx context.Context, keyword, by string) ([]rpc.Package, error)
	Info(ctx context.Context, names []string) ([]rpc.Package, error)
}

// GitRepos manages local AUR package working copies.
type GitRepos interface {
	Clone(ctx context.Context, pkgbase string) (gitx.Result, error)
	Pull(ctx context.Context, pkgbase string) (gitx.Result, error)
	Push(ctx context.Context, pkgbase string) (gitx.Result, error)
	List(ctx context.Context) ([]string, error)
}

// Deps holds the backends the tools are wired to.
type Deps struct {
	Account Account
	RPC     PkgInfo
	Git     GitRepos
}

// CommandOutput is the result of a command tool: the trimmed stdout,
// then the trimmed stderr joined with "\n", or "ok" when both are empty.
type CommandOutput struct {
	Output string `json:"output"`
}

// PkgListOutput is the result of aur_pkg_list.
type PkgListOutput struct {
	Repositories []string `json:"repositories"`
}

// Register adds all tools to s.
func Register(s *mcp.Server, d Deps) {
	registerAccount(s, d.Account)
	registerRPC(s, d.RPC)
	registerGit(s, d.Git)
}

// commandText renders a command result as a single string: the trimmed
// stdout followed by the trimmed stderr, joined with "\n". Empty parts
// are dropped; if both are empty the result is "ok".
func commandText(stdout, stderr string) string {
	parts := make([]string, 0, 2)
	for _, s := range []string{stdout, stderr} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "ok"
	}
	return strings.Join(parts, "\n")
}

// annotations builds tool hints: readOnly, destructive and idempotent
// flags for the given title.
func annotations(title string, readOnly, destructive, idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    readOnly,
		DestructiveHint: &destructive,
		IdempotentHint:  idempotent,
	}
}
