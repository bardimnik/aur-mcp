package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bardimnik/aur-mcp/internal/gitx"
	"github.com/bardimnik/aur-mcp/internal/rpc"
	"github.com/bardimnik/aur-mcp/internal/sshx"
)

// fakeAccount returns a canned result or error for every account method.
type fakeAccount struct {
	result sshx.Result
	err    error
}

func (f *fakeAccount) Vote(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Unvote(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Flag(context.Context, string, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Unflag(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Adopt(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Disown(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Restore(context.Context, string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) SetKeywords(context.Context, string, []string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) SetComaintainers(context.Context, string, []string) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) ListRepos(context.Context) (sshx.Result, error) {
	return f.result, f.err
}

func (f *fakeAccount) Help(context.Context) (sshx.Result, error) {
	return f.result, f.err
}

// fakePkgInfo returns canned results or an error for RPC tools.
type fakePkgInfo struct {
	results []rpc.Package
	err     error
}

func (f *fakePkgInfo) Search(context.Context, string, string) ([]rpc.Package, error) {
	return f.results, f.err
}

func (f *fakePkgInfo) Info(context.Context, []string) ([]rpc.Package, error) {
	return f.results, f.err
}

// fakeGitRepos returns canned results or an error for git tools.
type fakeGitRepos struct {
	result gitx.Result
	names  []string
	err    error
}

func (f *fakeGitRepos) Clone(context.Context, string) (gitx.Result, error) {
	return f.result, f.err
}

func (f *fakeGitRepos) Pull(context.Context, string) (gitx.Result, error) {
	return f.result, f.err
}

func (f *fakeGitRepos) Push(context.Context, string) (gitx.Result, error) {
	return f.result, f.err
}

func (f *fakeGitRepos) List(context.Context) ([]string, error) {
	return f.names, f.err
}

// connect builds a server with the given fakes and connects an in-memory
// client to it. The connection is closed via t.Cleanup.
func connect(t *testing.T, account *fakeAccount, pkgInfo *fakePkgInfo, git *fakeGitRepos) *mcp.ClientSession {
	t.Helper()

	srv := New(Deps{Account: account, RPC: pkgInfo, Git: git, Version: "v0"})
	ctx := context.Background()

	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server Connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client Connect: %v", err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Wait()
	})
	return cs
}

// resultText collects all human-readable payload of a CallToolResult:
// the JSON form of StructuredContent (if any) plus every TextContent.
func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	if res.StructuredContent != nil {
		if data, err := json.Marshal(res.StructuredContent); err == nil {
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func TestListsAllTools(t *testing.T) {
	cs := connect(t, &fakeAccount{}, &fakePkgInfo{}, &fakeGitRepos{})

	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	got := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		got = append(got, tool.Name)
	}
	sort.Strings(got)
	want := []string{
		"aur_adopt",
		"aur_disown",
		"aur_flag",
		"aur_help",
		"aur_info",
		"aur_list_repos",
		"aur_pkg_clone",
		"aur_pkg_list",
		"aur_pkg_pull",
		"aur_pkg_push",
		"aur_restore",
		"aur_search",
		"aur_set_comaintainers",
		"aur_set_keywords",
		"aur_unflag",
		"aur_unvote",
		"aur_vote",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("tool names = %v, want %v", got, want)
	}
}

func TestToolAnnotations(t *testing.T) {
	cs := connect(t, &fakeAccount{}, &fakePkgInfo{}, &fakeGitRepos{})

	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	type hints struct {
		readOnly    bool
		destructive bool
		idempotent  bool
	}
	want := map[string]hints{
		"aur_vote":              {false, false, false},
		"aur_unvote":            {false, true, true},
		"aur_flag":              {false, false, false},
		"aur_unflag":            {false, true, true},
		"aur_adopt":             {false, false, false},
		"aur_disown":            {false, true, true},
		"aur_restore":           {false, true, false},
		"aur_set_keywords":      {false, true, true},
		"aur_set_comaintainers": {false, true, true},
		"aur_list_repos":        {true, false, true},
		"aur_help":              {true, false, true},
		"aur_search":            {true, false, true},
		"aur_info":              {true, false, true},
		"aur_pkg_clone":         {false, false, false},
		"aur_pkg_pull":          {false, false, true},
		"aur_pkg_push":          {false, false, false},
		"aur_pkg_list":          {true, false, true},
	}
	if len(res.Tools) != len(want) {
		t.Fatalf("got %d tools, want %d", len(res.Tools), len(want))
	}
	for _, tool := range res.Tools {
		w, ok := want[tool.Name]
		if !ok {
			t.Errorf("unexpected tool %q", tool.Name)
			continue
		}
		if tool.Annotations == nil {
			t.Errorf("%s: Annotations is nil", tool.Name)
			continue
		}
		if tool.Annotations.DestructiveHint == nil {
			t.Errorf("%s: DestructiveHint is nil", tool.Name)
			continue
		}
		if tool.Annotations.ReadOnlyHint != w.readOnly {
			t.Errorf("%s: ReadOnlyHint = %v, want %v", tool.Name, tool.Annotations.ReadOnlyHint, w.readOnly)
		}
		if *tool.Annotations.DestructiveHint != w.destructive {
			t.Errorf("%s: DestructiveHint = %v, want %v", tool.Name, *tool.Annotations.DestructiveHint, w.destructive)
		}
		if tool.Annotations.IdempotentHint != w.idempotent {
			t.Errorf("%s: IdempotentHint = %v, want %v", tool.Name, tool.Annotations.IdempotentHint, w.idempotent)
		}
	}
}

func TestCallReadOnlyTool(t *testing.T) {
	account := &fakeAccount{result: sshx.Result{Stdout: "pkg-a\npkg-b\n"}}
	cs := connect(t, account, &fakePkgInfo{}, &fakeGitRepos{})

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "aur_list_repos"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Errorf("IsError = true, want false; text = %q", resultText(res))
	}
	if text := resultText(res); !strings.Contains(text, "pkg-a") {
		t.Errorf("result text = %q, want it to contain %q", text, "pkg-a")
	}
}

func TestCallFailingTool(t *testing.T) {
	account := &fakeAccount{err: errors.New("vote failed: boom")}
	cs := connect(t, account, &fakePkgInfo{}, &fakeGitRepos{})

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "aur_vote",
		Arguments: map[string]any{"pkgbase": "yay"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Errorf("IsError = false, want true; text = %q", resultText(res))
	}
	if text := resultText(res); !strings.Contains(text, "boom") {
		t.Errorf("result text = %q, want it to contain %q", text, "boom")
	}
}

func TestCallPkgListTool(t *testing.T) {
	git := &fakeGitRepos{names: []string{"pkg-a", "pkg-b"}}
	cs := connect(t, &fakeAccount{}, &fakePkgInfo{}, git)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "aur_pkg_list"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Errorf("IsError = true, want false; text = %q", resultText(res))
	}
	data, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("Marshal StructuredContent: %v", err)
	}
	if !strings.Contains(string(data), "pkg-a") {
		t.Errorf("StructuredContent = %s, want it to contain %q", data, "pkg-a")
	}
}
