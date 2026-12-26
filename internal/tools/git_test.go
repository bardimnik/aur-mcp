package tools

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/gitx"
)

// fakeGitRepos records calls and returns a canned result, names, or error.
type fakeGitRepos struct {
	calls  []string
	result gitx.Result
	names  []string
	err    error
}

func (f *fakeGitRepos) Clone(_ context.Context, pkgbase string) (gitx.Result, error) {
	f.calls = append(f.calls, "clone "+pkgbase)
	return f.result, f.err
}

func (f *fakeGitRepos) Pull(_ context.Context, pkgbase string) (gitx.Result, error) {
	f.calls = append(f.calls, "pull "+pkgbase)
	return f.result, f.err
}

func (f *fakeGitRepos) Push(_ context.Context, pkgbase string) (gitx.Result, error) {
	f.calls = append(f.calls, "push "+pkgbase)
	return f.result, f.err
}

func (f *fakeGitRepos) List(_ context.Context) ([]string, error) {
	f.calls = append(f.calls, "list")
	return f.names, f.err
}

func TestGitHandlers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		run  func(g GitRepos) (*mcp.CallToolResult, CommandOutput, error)
		want string
	}{
		{"clone", func(g GitRepos) (*mcp.CallToolResult, CommandOutput, error) {
			return cloneHandler(g)(ctx, nil, PkgInput{PackageBase: "pkg-a"})
		}, "clone pkg-a"},
		{"pull", func(g GitRepos) (*mcp.CallToolResult, CommandOutput, error) {
			return pullHandler(g)(ctx, nil, PkgInput{PackageBase: "pkg-a"})
		}, "pull pkg-a"},
		{"push", func(g GitRepos) (*mcp.CallToolResult, CommandOutput, error) {
			return pushHandler(g)(ctx, nil, PkgInput{PackageBase: "pkg-a"})
		}, "push pkg-a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeGitRepos{}
			_, out, err := tc.run(fake)
			if err != nil {
				t.Fatalf("handler error: %v", err)
			}
			if out.Output != "ok" {
				t.Errorf("Output = %q, want %q", out.Output, "ok")
			}
			if len(fake.calls) != 1 || fake.calls[0] != tc.want {
				t.Errorf("calls = %v, want [%q]", fake.calls, tc.want)
			}
		})
	}

	t.Run("list", func(t *testing.T) {
		fake := &fakeGitRepos{names: []string{"pkg-a", "pkg-b"}}
		_, out, err := pkgListHandler(fake)(ctx, nil, struct{}{})
		if err != nil {
			t.Fatalf("handler error: %v", err)
		}
		want := PkgListOutput{Repositories: []string{"pkg-a", "pkg-b"}}
		if !reflect.DeepEqual(out, want) {
			t.Errorf("out = %+v, want %+v", out, want)
		}
		if len(fake.calls) != 1 || fake.calls[0] != "list" {
			t.Errorf("calls = %v, want [\"list\"]", fake.calls)
		}
	})
}

func TestPkgListNilBecomesEmpty(t *testing.T) {
	fake := &fakeGitRepos{names: nil}
	_, out, err := pkgListHandler(fake)(context.Background(), nil, struct{}{})
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if out.Repositories == nil {
		t.Fatalf("Repositories = nil, want empty non-nil slice")
	}
	if len(out.Repositories) != 0 {
		t.Errorf("Repositories = %v, want empty", out.Repositories)
	}
}

func TestGitHandlerError(t *testing.T) {
	ctx := context.Background()
	fake := &fakeGitRepos{err: errors.New("boom")}

	_, out, err := cloneHandler(fake)(ctx, nil, PkgInput{PackageBase: "pkg-a"})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("clone err = %v, want %q", err, "boom")
	}
	if out != (CommandOutput{}) {
		t.Errorf("clone out = %+v, want zero CommandOutput", out)
	}

	_, listOut, err := pkgListHandler(fake)(ctx, nil, struct{}{})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("list err = %v, want %q", err, "boom")
	}
	if !reflect.DeepEqual(listOut, PkgListOutput{}) {
		t.Errorf("list out = %+v, want zero PkgListOutput", listOut)
	}
}

func TestCommandTextGitOutput(t *testing.T) {
	res := gitx.Result{Stdout: "out\n", Stderr: "warning\n"}
	if got, want := commandText(res.Stdout, res.Stderr), "out\nwarning"; got != want {
		t.Errorf("commandText(%q, %q) = %q, want %q", res.Stdout, res.Stderr, got, want)
	}
}
