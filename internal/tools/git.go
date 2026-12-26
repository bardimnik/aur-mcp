package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerGit(s *mcp.Server, g GitRepos) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_pkg_clone",
		Description: "Clone (or initialize an empty repository for a new package) <pkgbase> into the working-copy root",
		Annotations: annotations("Clone", false, false, false),
	}, cloneHandler(g))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_pkg_pull",
		Description: "Fast-forward pull of <pkgbase> from AUR into its working copy (fails on diverged history)",
		Annotations: annotations("Pull", false, false, true),
	}, pullHandler(g))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_pkg_push",
		Description: "Push local commits of <pkgbase> to AUR as master; pushing a new package base creates it in AUR; force-push and tags are not supported",
		Annotations: annotations("Push", false, false, false),
	}, pushHandler(g))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_pkg_list",
		Description: "List package working copies present under the configured root",
		Annotations: annotations("List packages", true, false, true),
	}, pkgListHandler(g))
}

func cloneHandler(g GitRepos) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := g.Clone(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func pullHandler(g GitRepos) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := g.Pull(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func pushHandler(g GitRepos) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := g.Push(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func pkgListHandler(g GitRepos) func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, PkgListOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, PkgListOutput, error) {
		names, err := g.List(ctx)
		if err != nil {
			return nil, PkgListOutput{}, err
		}
		if names == nil {
			names = []string{}
		}
		return nil, PkgListOutput{Repositories: names}, nil
	}
}
