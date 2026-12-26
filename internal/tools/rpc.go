package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/validate"
)

// SearchInput is the input for the aur_search tool.
type SearchInput struct {
	Keyword string `json:"keyword"`
	By      string `json:"by,omitempty"`
}

// SearchOutput is the result of the aur_search tool.
type SearchOutput struct {
	ResultCount int           `json:"resultCount"`
	Results     []rpc.Package `json:"results"`
}

// InfoInput is the input for the aur_info tool.
type InfoInput struct {
	Names []string `json:"names"`
}

// InfoOutput is the result of the aur_info tool.
type InfoOutput struct {
	ResultCount int           `json:"resultCount"`
	Results     []rpc.Package `json:"results"`
}

func registerRPC(s *mcp.Server, p PkgInfo) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_search",
		Description: "Search AUR packages by keyword",
		Annotations: annotations("Search", true, false, true),
	}, searchHandler(p))
	mcp.AddTool(s, &mcp.Tool{
		Name:        "aur_info",
		Description: "Get information about AUR packages",
		Annotations: annotations("Info", true, false, true),
	}, infoHandler(p))
}

func searchHandler(p PkgInfo) func(context.Context, *mcp.CallToolRequest, SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
		by := in.By
		if by == "" {
			by = "name-desc"
		}
		if err := validate.SearchKeyword(in.Keyword); err != nil {
			return nil, SearchOutput{}, err
		}
		if err := validate.SearchField(by); err != nil {
			return nil, SearchOutput{}, err
		}
		res, err := p.Search(ctx, in.Keyword, by)
		if err != nil {
			return nil, SearchOutput{}, err
		}
		if res == nil {
			res = []rpc.Package{}
		}
		return nil, SearchOutput{ResultCount: len(res), Results: res}, nil
	}
}

func infoHandler(p PkgInfo) func(context.Context, *mcp.CallToolRequest, InfoInput) (*mcp.CallToolResult, InfoOutput, error) {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in InfoInput) (*mcp.CallToolResult, InfoOutput, error) {
		if len(in.Names) < 1 || len(in.Names) > 100 {
			return nil, InfoOutput{}, fmt.Errorf("%w: names must contain 1..100 entries, got %d", validate.ErrInvalid, len(in.Names))
		}
		for _, name := range in.Names {
			if err := validate.PackageBase(name); err != nil {
				return nil, InfoOutput{}, err
			}
		}
		res, err := p.Info(ctx, in.Names)
		if err != nil {
			return nil, InfoOutput{}, err
		}
		if res == nil {
			res = []rpc.Package{}
		}
		return nil, InfoOutput{ResultCount: len(res), Results: res}, nil
	}
}
