package tools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/sshx"
)

// fakeAccount records calls and returns a canned result or error.
type fakeAccount struct {
	calls  []string
	result sshx.Result
	err    error
}

func (f *fakeAccount) Vote(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "vote "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) Unvote(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "unvote "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) Flag(_ context.Context, pkgbase, comment string) (sshx.Result, error) {
	f.calls = append(f.calls, "flag "+pkgbase+"|"+comment)
	return f.result, f.err
}

func (f *fakeAccount) Unflag(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "unflag "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) Adopt(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "adopt "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) Disown(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "disown "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) Restore(_ context.Context, pkgbase string) (sshx.Result, error) {
	f.calls = append(f.calls, "restore "+pkgbase)
	return f.result, f.err
}

func (f *fakeAccount) SetKeywords(_ context.Context, pkgbase string, keywords []string) (sshx.Result, error) {
	f.calls = append(f.calls, "set-keywords "+pkgbase+"|"+strings.Join(keywords, ","))
	return f.result, f.err
}

func (f *fakeAccount) SetComaintainers(_ context.Context, pkgbase string, usernames []string) (sshx.Result, error) {
	f.calls = append(f.calls, "set-comaintainers "+pkgbase+"|"+strings.Join(usernames, ","))
	return f.result, f.err
}

func (f *fakeAccount) ListRepos(_ context.Context) (sshx.Result, error) {
	f.calls = append(f.calls, "list-repos")
	return f.result, f.err
}

func (f *fakeAccount) Help(_ context.Context) (sshx.Result, error) {
	f.calls = append(f.calls, "help")
	return f.result, f.err
}

func TestCommandText(t *testing.T) {
	cases := []struct {
		name string
		in   sshx.Result
		want string
	}{
		{"empty", sshx.Result{}, "ok"},
		{"stdout only", sshx.Result{Stdout: "pkg-a\npkg-b\n"}, "pkg-a\npkg-b"},
		{"stderr only", sshx.Result{Stderr: "warning: filed\n"}, "warning: filed"},
		{"both", sshx.Result{Stdout: "out\n", Stderr: "warning: w\n"}, "out\nwarning: w"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandText(tc.in); got != tc.want {
				t.Errorf("commandText(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestAccountHandlers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		run  func(a Account) (*mcp.CallToolResult, CommandOutput, error)
		want string
	}{
		{"vote", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return voteHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "vote yay"},
		{"unvote", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return unvoteHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "unvote yay"},
		{"flag", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return flagHandler(a)(ctx, nil, FlagInput{PackageBase: "yay", Comment: "it's broken"})
		}, "flag yay|it's broken"},
		{"unflag", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return unflagHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "unflag yay"},
		{"adopt", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return adoptHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "adopt yay"},
		{"disown", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return disownHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "disown yay"},
		{"restore", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return restoreHandler(a)(ctx, nil, PkgInput{PackageBase: "yay"})
		}, "restore yay"},
		{"set_keywords", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return setKeywordsHandler(a)(ctx, nil, SetKeywordsInput{PackageBase: "yay", Keywords: []string{"audio", "music"}})
		}, "set-keywords yay|audio,music"},
		{"set_comaintainers", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return setComaintainersHandler(a)(ctx, nil, SetComaintainersInput{PackageBase: "yay", Usernames: []string{"alice", "bob"}})
		}, "set-comaintainers yay|alice,bob"},
		{"list_repos", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return listReposHandler(a)(ctx, nil, struct{}{})
		}, "list-repos"},
		{"help", func(a Account) (*mcp.CallToolResult, CommandOutput, error) {
			return helpHandler(a)(ctx, nil, struct{}{})
		}, "help"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAccount{result: sshx.Result{Stdout: "done\n"}}
			_, out, err := tc.run(fake)
			if err != nil {
				t.Fatalf("handler error: %v", err)
			}
			if out.Output != "done" {
				t.Errorf("Output = %q, want %q", out.Output, "done")
			}
			if len(fake.calls) != 1 || fake.calls[0] != tc.want {
				t.Errorf("calls = %v, want [%q]", fake.calls, tc.want)
			}
		})
	}
}

func TestAccountHandlerError(t *testing.T) {
	fake := &fakeAccount{err: errors.New("boom")}
	_, out, err := voteHandler(fake)(context.Background(), nil, PkgInput{PackageBase: "yay"})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("err = %v, want %q", err, "boom")
	}
	if out != (CommandOutput{}) {
		t.Errorf("out = %+v, want zero CommandOutput", out)
	}
}
