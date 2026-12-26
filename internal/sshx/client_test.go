package sshx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bardimnik/aur-mcp/internal/validate"
)

func fakeSSH(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ssh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("write fake ssh: %v", err)
	}
	return path
}

func TestQuote(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"yay", "'yay'"},
		{"it's broken", `'it'\''s broken'`},
		{"", "''"},
	}
	for _, tc := range cases {
		if got := quote(tc.in); got != tc.want {
			t.Errorf("quote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNewDefaults(t *testing.T) {
	c := New()
	if c.Path != DefaultPath || c.Host != DefaultHost {
		t.Errorf("New() = %+v, want Path %q Host %q", c, DefaultPath, DefaultHost)
	}
	if DefaultPath != "ssh" || DefaultHost != "aur.archlinux.org" {
		t.Errorf("defaults = %q/%q, want ssh/aur.archlinux.org", DefaultPath, DefaultHost)
	}
}

func TestArgs(t *testing.T) {
	want := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ClearAllForwardings=yes",
		"-o", "ConnectTimeout=15",
		"aur.archlinux.org",
		"x",
	}
	if got := (&Client{}).args("x"); !reflect.DeepEqual(got, want) {
		t.Errorf("args(x) = %q, want %q", got, want)
	}
}

func TestMethodsBuildCommands(t *testing.T) {
	client := &Client{Path: fakeSSH(t, `printf '%s\n' "$@"`), Host: DefaultHost}
	ctx := context.Background()

	cases := []struct {
		name string
		call func() (Result, error)
		want string
	}{
		{"Vote", func() (Result, error) { return client.Vote(ctx, "yay") }, `'vote' 'yay'`},
		{"Unvote", func() (Result, error) { return client.Unvote(ctx, "yay") }, `'unvote' 'yay'`},
		{"Flag", func() (Result, error) { return client.Flag(ctx, "yay", "it's broken") }, `'flag' 'yay' 'it'\''s broken'`},
		{"Unflag", func() (Result, error) { return client.Unflag(ctx, "yay") }, `'unflag' 'yay'`},
		{"Adopt", func() (Result, error) { return client.Adopt(ctx, "yay") }, `'adopt' 'yay'`},
		{"Disown", func() (Result, error) { return client.Disown(ctx, "yay") }, `'disown' 'yay'`},
		{"Restore", func() (Result, error) { return client.Restore(ctx, "yay") }, `'restore' 'yay'`},
		{"SetKeywords", func() (Result, error) {
			return client.SetKeywords(ctx, "yay", []string{"audio", "it's"})
		}, `'set-keywords' 'yay' 'audio' 'it'\''s'`},
		{"SetKeywordsNil", func() (Result, error) {
			return client.SetKeywords(ctx, "yay", nil)
		}, `'set-keywords' 'yay'`},
		{"SetComaintainers", func() (Result, error) {
			return client.SetComaintainers(ctx, "yay", []string{"alice"})
		}, `'set-comaintainers' 'yay' 'alice'`},
		{"ListRepos", func() (Result, error) { return client.ListRepos(ctx) }, `'list-repos'`},
		{"Help", func() (Result, error) { return client.Help(ctx) }, `'help'`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.call()
			if err != nil {
				t.Fatalf("%s returned error: %v", tc.name, err)
			}
			lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
			if lines[len(lines)-1] != tc.want {
				t.Errorf("%s last arg = %q, want %q (stdout %q)", tc.name, lines[len(lines)-1], tc.want, res.Stdout)
			}
			if !strings.Contains(res.Stdout, tc.want) {
				t.Errorf("%s stdout %q does not contain %q", tc.name, res.Stdout, tc.want)
			}
		})
	}
}

func TestStderrWarningOnSuccess(t *testing.T) {
	client := &Client{Path: fakeSSH(t, `echo "warning: filed" >&2; exit 0`), Host: DefaultHost}
	res, err := client.Help(context.Background())
	if err != nil {
		t.Fatalf("Help returned error: %v", err)
	}
	if res.Stderr != "warning: filed\n" {
		t.Errorf("Stderr = %q, want %q", res.Stderr, "warning: filed\n")
	}
}

func TestCommandError(t *testing.T) {
	client := &Client{Path: fakeSSH(t, `echo "vote: Package base not found" >&2; exit 1`), Host: DefaultHost}
	res, err := client.Vote(context.Background(), "yay")
	if err == nil {
		t.Fatal("Vote returned nil error")
	}
	var ce *CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("errors.As(*CommandError) failed for %T: %v", err, err)
	}
	if ce.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", ce.ExitCode)
	}
	if !strings.Contains(ce.Stderr, "not found") {
		t.Errorf("CommandError.Stderr = %q, want it to contain %q", ce.Stderr, "not found")
	}
	if ce.Command != `'vote' 'yay'` {
		t.Errorf("Command = %q, want %q", ce.Command, `'vote' 'yay'`)
	}
	if !strings.Contains(res.Stderr, "not found") {
		t.Errorf("Result.Stderr = %q, want it to contain %q", res.Stderr, "not found")
	}
}

func TestValidationBeforeExec(t *testing.T) {
	client := &Client{Path: "/nonexistent/ssh", Host: DefaultHost}
	ctx := context.Background()

	calls := []struct {
		name string
		call func() (Result, error)
	}{
		{"Vote", func() (Result, error) { return client.Vote(ctx, "yay; id") }},
		{"Flag", func() (Result, error) { return client.Flag(ctx, "yay", "ab") }},
		{"SetKeywords", func() (Result, error) {
			return client.SetKeywords(ctx, "yay", []string{"bad key"})
		}},
		{"SetComaintainers", func() (Result, error) {
			return client.SetComaintainers(ctx, "yay", []string{"-x"})
		}},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.call()
			if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("%s error %v does not wrap validate.ErrInvalid", tc.name, err)
			}
			var ce *CommandError
			if errors.As(err, &ce) {
				t.Errorf("%s error is a CommandError (process ran): %v", tc.name, err)
			}
		})
	}
}

func TestSSHBinaryMissing(t *testing.T) {
	client := &Client{Path: filepath.Join(t.TempDir(), "no-such-ssh"), Host: DefaultHost}
	res, err := client.Help(context.Background())
	if err == nil {
		t.Fatal("Help returned nil error for missing ssh binary")
	}
	var ce *CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("error is %T, want *CommandError", err)
	}
	if ce.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1 for non-ExitError", ce.ExitCode)
	}
	_ = res
}

func TestContextCancelKillsSSH(t *testing.T) {
	client := &Client{Path: fakeSSH(t, `sleep 5`), Host: DefaultHost}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.Help(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Help returned nil error for cancelled context")
	}
	if elapsed >= 3*time.Second {
		t.Errorf("Help took %v, want < 3s", elapsed)
	}
}
