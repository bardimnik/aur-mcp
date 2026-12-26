package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// PkgInput is the input for tools that act on a single package base.
type PkgInput struct {
	PackageBase string `json:"pkgbase"`
}

// FlagInput is the input for flagging a package base out of date.
type FlagInput struct {
	PackageBase string `json:"pkgbase"`
	Comment     string `json:"comment"`
}

// SetKeywordsInput is the input for replacing a package base's keywords.
type SetKeywordsInput struct {
	PackageBase string   `json:"pkgbase"`
	Keywords    []string `json:"keywords"`
}

// SetComaintainersInput is the input for replacing a package base's
// co-maintainers.
type SetComaintainersInput struct {
	PackageBase string   `json:"pkgbase"`
	Usernames   []string `json:"usernames"`
}

// registerAccount registers the 11 account tools backed by a.
func registerAccount(s *mcp.Server, a Account) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_vote",
		Description: "Vote for a package base",
		Annotations: annotations("Vote", false, false, false),
	}, voteHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_unvote",
		Description: "Remove your vote from a package base",
		Annotations: annotations("Unvote", false, true, true),
	}, unvoteHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_flag",
		Description: "Flag a package base out-of-date with a comment of at least 3 characters",
		Annotations: annotations("Flag", false, false, false),
	}, flagHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_unflag",
		Description: "Clear the out-of-date flag on a package base",
		Annotations: annotations("Unflag", false, true, true),
	}, unflagHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_adopt",
		Description: "File an adoption request for an orphan package base; a package maintainer must grant it",
		Annotations: annotations("Adopt", false, false, false),
	}, adoptHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_disown",
		Description: "Remove yourself as maintainer; the first co-maintainer becomes maintainer if any",
		Annotations: annotations("Disown", false, true, true),
	}, disownHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_restore",
		Description: "Restore a deleted package base as an orphan",
		Annotations: annotations("Restore", false, true, false),
	}, restoreHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_set_keywords",
		Description: "Replace the entire keyword list for a package base; empty list clears it",
		Annotations: annotations("Set keywords", false, true, true),
	}, setKeywordsHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_set_comaintainers",
		Description: "Replace the entire co-maintainer list for a package base; empty list clears it",
		Annotations: annotations("Set co-maintainers", false, true, true),
	}, setComaintainersHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_list_repos",
		Description: "List package bases you maintain or co-maintain",
		Annotations: annotations("List repos", true, false, true),
	}, listReposHandler(a))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_help",
		Description: "Show AUR SSH command help",
		Annotations: annotations("Help", true, false, true),
	}, helpHandler(a))
}

func voteHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Vote(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func unvoteHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Unvote(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func flagHandler(a Account) func(context.Context, *mcp.CallToolRequest, FlagInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in FlagInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Flag(ctx, in.PackageBase, in.Comment)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func unflagHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Unflag(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func adoptHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Adopt(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func disownHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Disown(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func restoreHandler(a Account) func(context.Context, *mcp.CallToolRequest, PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in PkgInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Restore(ctx, in.PackageBase)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func setKeywordsHandler(a Account) func(context.Context, *mcp.CallToolRequest, SetKeywordsInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SetKeywordsInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.SetKeywords(ctx, in.PackageBase, in.Keywords)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func setComaintainersHandler(a Account) func(context.Context, *mcp.CallToolRequest, SetComaintainersInput) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SetComaintainersInput) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.SetComaintainers(ctx, in.PackageBase, in.Usernames)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func listReposHandler(a Account) func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.ListRepos(ctx)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}

func helpHandler(a Account) func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, CommandOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, CommandOutput, error) {
		res, err := a.Help(ctx)
		if err != nil {
			return nil, CommandOutput{}, err
		}
		return nil, CommandOutput{Output: commandText(res.Stdout, res.Stderr)}, nil
	}
}
