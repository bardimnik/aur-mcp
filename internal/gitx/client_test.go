package gitx

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bardimnik/aur-mcp/internal/validate"
)

// realGit runs the system git binary in dir (when dir is not empty) with
// fixed author identity, and returns its trimmed stdout.
func realGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := []string{
		"-c", "user.name=Test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false",
	}
	full = append(full, args...)
	cmd := exec.CommandContext(context.Background(), "git", full...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			t.Fatalf("git %s in %q failed: %v\nstderr: %s", strings.Join(full, " "), dir, err, exitErr.Stderr)
		}
		t.Fatalf("git %s in %q failed: %v", strings.Join(full, " "), dir, err)
	}
	return strings.TrimSpace(string(out))
}

// seedBare creates a bare repository at base/<pkgbase>.git on branch master
// with one commit containing files, and returns "file://"+base+"/".
func seedBare(t *testing.T, base, pkgbase string, files map[string]string) string {
	t.Helper()
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir bare base %q: %v", base, err)
	}
	bare := filepath.Join(base, pkgbase+".git")
	realGit(t, "", "init", "--bare", "-b", "master", bare)

	work := t.TempDir()
	realGit(t, work, "init", "-b", "master")
	for name, content := range files {
		full := filepath.Join(work, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir for %q: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %q: %v", name, err)
		}
	}
	realGit(t, work, "add", ".")
	realGit(t, work, "commit", "-m", "initial")
	realGit(t, work, "remote", "add", "origin", bare)
	realGit(t, work, "push", "origin", "master")
	return "file://" + base + "/"
}

// emptyBare creates an empty bare repository at base/<pkgbase>.git on master.
func emptyBare(t *testing.T, base, pkgbase string) {
	t.Helper()
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir bare base %q: %v", base, err)
	}
	realGit(t, "", "init", "--bare", "-b", "master", filepath.Join(base, pkgbase+".git"))
}

// fakeGit writes a shell script as an executable named git and returns its path.
func fakeGit(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("write fake git: %v", err)
	}
	return path
}

func TestCloneExisting(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}

	cloned := filepath.Join(root, "pkg-a")
	if _, err := os.Stat(filepath.Join(cloned, "PKGBUILD")); err != nil {
		t.Errorf("PKGBUILD missing after clone: %v", err)
	}
	if got := realGit(t, cloned, "symbolic-ref", "--short", "HEAD"); got != "master" {
		t.Errorf("HEAD = %q, want %q", got, "master")
	}
	if got := realGit(t, cloned, "remote", "get-url", "origin"); got != fileURL+"pkg-a.git" {
		t.Errorf("origin URL = %q, want %q", got, fileURL+"pkg-a.git")
	}
}

func TestCloneEmptyCreatesMaster(t *testing.T) {
	base := t.TempDir()
	emptyBare(t, base, "newpkg")
	fileURL := "file://" + base + "/"

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "newpkg"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}

	cloned := filepath.Join(root, "newpkg")
	if got := realGit(t, cloned, "symbolic-ref", "--short", "HEAD"); got != "master" {
		t.Errorf("HEAD = %q, want %q", got, "master")
	}
	if got := realGit(t, cloned, "remote", "get-url", "origin"); got != fileURL+"newpkg.git" {
		t.Errorf("origin URL = %q, want %q", got, fileURL+"newpkg.git")
	}
	// Commit in the working copy; Push is not part of this task, only the
	// branch and origin above are required.
	if err := os.WriteFile(filepath.Join(cloned, "PKGBUILD"), []byte("pkgname=newpkg\n"), 0o644); err != nil {
		t.Fatalf("write PKGBUILD: %v", err)
	}
	realGit(t, cloned, "add", ".")
	realGit(t, cloned, "commit", "-m", "initial")
	if got := realGit(t, cloned, "symbolic-ref", "--short", "HEAD"); got != "master" {
		t.Errorf("HEAD after commit = %q, want %q", got, "master")
	}
}

func TestCloneRejectsExistingDir(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "pkg-a")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatalf("mkdir existing: %v", err)
	}
	sentinel := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	c := &Client{Root: root, GitPath: "git", RemoteBase: "file:///nonexistent/"}
	if _, err := c.Clone(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Clone returned nil error for existing directory")
	}
	data, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatalf("read sentinel: %v", err)
	}
	if string(data) != "keep me" {
		t.Errorf("sentinel content = %q, want %q", data, "keep me")
	}
}

func TestCloneRejectsBadPkgbase(t *testing.T) {
	for _, bad := range []string{"../evil", "a/b", "-x", "", "Bad"} {
		t.Run(bad, func(t *testing.T) {
			root := t.TempDir()
			c := &Client{Root: root, GitPath: "git", RemoteBase: "file:///nonexistent/"}
			_, err := c.Clone(context.Background(), bad)
			if err == nil {
				t.Fatalf("Clone(%q) returned nil error", bad)
			}
			if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("Clone(%q) error %v does not wrap validate.ErrInvalid", bad, err)
			}
			entries, readErr := os.ReadDir(root)
			if readErr != nil {
				t.Fatalf("ReadDir(%q): %v", root, readErr)
			}
			if len(entries) != 0 {
				t.Errorf("root %q not empty after rejected Clone(%q): %v", root, bad, entries)
			}
		})
	}
}

func TestCloneRejectsRelativeRoot(t *testing.T) {
	c := &Client{Root: "relative/root", GitPath: "git", RemoteBase: "file:///nonexistent/"}
	if _, err := c.Clone(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Clone returned nil error for relative root")
	}
}

func TestCloneRejectsEmptyRoot(t *testing.T) {
	c := &Client{Root: "", GitPath: "git", RemoteBase: "file:///nonexistent/"}
	if _, err := c.Clone(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Clone returned nil error for empty root")
	}
}

func TestCloneMissingGit(t *testing.T) {
	c := &Client{
		Root:       t.TempDir(),
		GitPath:    filepath.Join(t.TempDir(), "no-git"),
		RemoteBase: "file:///nonexistent/",
	}
	_, err := c.Clone(context.Background(), "pkg-a")
	if err == nil {
		t.Fatal("Clone returned nil error for missing git binary")
	}
	var ce *CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("error is %T, want *CommandError: %v", err, err)
	}
	if ce.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1", ce.ExitCode)
	}
}

func TestCloneContextCancel(t *testing.T) {
	c := &Client{Root: t.TempDir(), GitPath: fakeGit(t, "sleep 5; exit 0"), RemoteBase: "file:///nonexistent/"}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.Clone(ctx, "pkg-a")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Clone returned nil error for cancelled context")
	}
	if elapsed >= 3*time.Second {
		t.Errorf("Clone took %v, want < 3s", elapsed)
	}
}

func TestList(t *testing.T) {
	// Missing root returns an empty, non-nil slice.
	missing := &Client{Root: filepath.Join(t.TempDir(), "missing")}
	got, err := missing.List(context.Background())
	if err != nil {
		t.Fatalf("List with missing root returned error: %v", err)
	}
	if got == nil {
		t.Error("List with missing root returned nil slice, want non-nil")
	}
	if len(got) != 0 {
		t.Errorf("List with missing root = %v, want empty", got)
	}

	root := t.TempDir()
	for _, name := range []string{"pkg-b", "pkg-a", "notgit", "BadName"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
	}
	for _, name := range []string{"pkg-b", "pkg-a", "BadName"} {
		if err := os.MkdirAll(filepath.Join(root, name, ".git"), 0o755); err != nil {
			t.Fatalf("mkdir %s/.git: %v", name, err)
		}
	}
	// pkg-c has a .git symlink, not a real directory.
	target := filepath.Join(root, "pkg-a", ".git")
	if err := os.MkdirAll(filepath.Join(root, "pkg-c"), 0o755); err != nil {
		t.Fatalf("mkdir pkg-c: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(root, "pkg-c", ".git")); err != nil {
		t.Fatalf("symlink pkg-c/.git: %v", err)
	}
	// pkg-d has a .git regular file.
	if err := os.MkdirAll(filepath.Join(root, "pkg-d"), 0o755); err != nil {
		t.Fatalf("mkdir pkg-d: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "pkg-d", ".git"), []byte(""), 0o644); err != nil {
		t.Fatalf("write pkg-d/.git: %v", err)
	}
	// link is a symlink to a valid working copy.
	if err := os.Symlink(filepath.Join(root, "pkg-a"), filepath.Join(root, "link")); err != nil {
		t.Fatalf("symlink link: %v", err)
	}

	c := &Client{Root: root}
	got, err = c.List(context.Background())
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	want := []string{"pkg-a", "pkg-b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List = %v, want %v", got, want)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.List(ctx); err == nil {
		t.Error("List returned nil error for cancelled context")
	}
}

func TestListRejectsRelativeRoot(t *testing.T) {
	c := &Client{Root: "relative/root"}
	if _, err := c.List(context.Background()); err == nil {
		t.Fatal("List returned nil error for relative root")
	}
}

func TestRemoteURL(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"ssh://aur@aur.archlinux.org/", "ssh://aur@aur.archlinux.org/pkg.git"},
		{"ssh://aur@aur.archlinux.org", "ssh://aur@aur.archlinux.org/pkg.git"},
		{"ssh://aur@aur.archlinux.org///", "ssh://aur@aur.archlinux.org/pkg.git"},
		{"file:///remotes/", "file:///remotes/pkg.git"},
		{"", DefaultRemoteBase + "pkg.git"},
	}
	for _, tc := range cases {
		if got := (&Client{RemoteBase: tc.base}).remoteURL("pkg"); got != tc.want {
			t.Errorf("RemoteBase %q: remoteURL = %q, want %q", tc.base, got, tc.want)
		}
	}
	if DefaultRemoteBase != "ssh://aur@aur.archlinux.org/" {
		t.Errorf("DefaultRemoteBase = %q, want %q", DefaultRemoteBase, "ssh://aur@aur.archlinux.org/")
	}
	if DefaultGitPath != "git" {
		t.Errorf("DefaultGitPath = %q, want %q", DefaultGitPath, "git")
	}
	if defaultSSHCommand != "ssh -o BatchMode=yes -o ConnectTimeout=15" {
		t.Errorf("defaultSSHCommand = %q, want %q", defaultSSHCommand, "ssh -o BatchMode=yes -o ConnectTimeout=15")
	}
}

func TestNewDefaults(t *testing.T) {
	c := New("/some/root")
	if c.Root != "/some/root" || c.GitPath != DefaultGitPath || c.RemoteBase != DefaultRemoteBase {
		t.Errorf("New = %+v, want Root /some/root, GitPath %q, RemoteBase %q", c, DefaultGitPath, DefaultRemoteBase)
	}
	if got := c.remoteURL("pkg"); got != "ssh://aur@aur.archlinux.org/pkg.git" {
		t.Errorf("New().remoteURL = %q, want %q", got, "ssh://aur@aur.archlinux.org/pkg.git")
	}
}

func TestInvocationIsolated(t *testing.T) {
	script := "printf '%s\\n' \"$GIT_CONFIG_GLOBAL\" \"$GIT_CONFIG_SYSTEM\" \"$GIT_CONFIG_NOSYSTEM\" \"$GIT_TERMINAL_PROMPT\" \"$GIT_SSH_COMMAND\"\n" +
		"printf '%s\\n' \"$@\"\n"
	root := t.TempDir()
	c := &Client{Root: root, GitPath: fakeGit(t, script), RemoteBase: "file:///remotes/"}
	res, err := c.Clone(context.Background(), "pkg-a")
	if err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	if len(lines) < 5 {
		t.Fatalf("stdout has %d lines, want at least 5 (env): %q", len(lines), res.Stdout)
	}
	wantEnv := []string{"/dev/null", "/dev/null", "1", "0", defaultSSHCommand}
	if got := lines[:5]; !reflect.DeepEqual(got, wantEnv) {
		t.Errorf("env lines = %q, want %q", got, wantEnv)
	}
	wantArgs := []string{
		"-c", "core.hooksPath=/dev/null",
		"-c", "init.defaultBranch=master",
		"clone", "--origin", "origin",
		"file:///remotes/pkg-a.git",
		filepath.Join(root, "pkg-a"),
	}
	if got := lines[5:]; !reflect.DeepEqual(got, wantArgs) {
		t.Errorf("argv = %q, want %q", got, wantArgs)
	}
}

func TestPullFastForward(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}

	// Add a new commit to the bare repository via a temporary clone.
	dest := filepath.Join(t.TempDir(), "work")
	realGit(t, "", "clone", filepath.Join(base, "pkg-a.git"), dest)
	if err := os.WriteFile(filepath.Join(dest, "newfile.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatalf("write newfile.txt: %v", err)
	}
	realGit(t, dest, "add", ".")
	realGit(t, dest, "commit", "-m", "second")
	realGit(t, dest, "push", "origin", "master")

	if _, err := c.Pull(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Pull returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "pkg-a", "newfile.txt")); err != nil {
		t.Errorf("newfile.txt missing after Pull: %v", err)
	}
	if got := realGit(t, filepath.Join(root, "pkg-a"), "log", "-1", "--format=%s"); got != "second" {
		t.Errorf("HEAD subject after Pull = %q, want %q", got, "second")
	}
	if status := realGit(t, filepath.Join(root, "pkg-a"), "status", "-sb"); strings.Contains(status, "[ahead") {
		t.Errorf("status after Pull = %q, want no [ahead ...]", status)
	}
	if got := realGit(t, filepath.Join(root, "pkg-a"), "rev-list", "--count", "origin/master..HEAD"); got != "0" {
		t.Errorf("rev-list origin/master..HEAD after Pull = %q, want %q", got, "0")
	}
}

func TestPullRejectsDiverged(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")

	// Local commit in the working copy.
	if err := os.WriteFile(filepath.Join(cloned, "local.txt"), []byte("local\n"), 0o644); err != nil {
		t.Fatalf("write local.txt: %v", err)
	}
	realGit(t, cloned, "add", ".")
	realGit(t, cloned, "commit", "-m", "local change")

	// Divergent commit in the bare repository via a temporary clone.
	dest := filepath.Join(t.TempDir(), "work")
	realGit(t, "", "clone", filepath.Join(base, "pkg-a.git"), dest)
	if err := os.WriteFile(filepath.Join(dest, "remote.txt"), []byte("remote\n"), 0o644); err != nil {
		t.Fatalf("write remote.txt: %v", err)
	}
	realGit(t, dest, "add", ".")
	realGit(t, dest, "commit", "-m", "remote change")
	realGit(t, dest, "push", "origin", "master")

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Pull returned nil error for diverged history")
	}
	if got := realGit(t, cloned, "log", "-1", "--format=%s"); got != "local change" {
		t.Errorf("HEAD subject after rejected Pull = %q, want %q", got, "local change")
	}
}

func TestPushNewCommits(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	if err := os.WriteFile(filepath.Join(cloned, "update.txt"), []byte("update\n"), 0o644); err != nil {
		t.Fatalf("write update.txt: %v", err)
	}
	realGit(t, cloned, "add", ".")
	realGit(t, cloned, "commit", "-m", "push this commit")

	if _, err := c.Push(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}
	if got := realGit(t, "", "--git-dir="+filepath.Join(base, "pkg-a.git"), "log", "-1", "--format=%s"); got != "push this commit" {
		t.Errorf("bare HEAD subject after Push = %q, want %q", got, "push this commit")
	}
}

func TestPushCreatesNewPackage(t *testing.T) {
	base := t.TempDir()
	emptyBare(t, base, "newpkg")
	fileURL := "file://" + base + "/"

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "newpkg"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "newpkg")
	if err := os.WriteFile(filepath.Join(cloned, "PKGBUILD"), []byte("pkgname=newpkg\n"), 0o644); err != nil {
		t.Fatalf("write PKGBUILD: %v", err)
	}
	realGit(t, cloned, "add", ".")
	realGit(t, cloned, "commit", "-m", "initial")

	if _, err := c.Push(context.Background(), "newpkg"); err != nil {
		t.Fatalf("Push returned error: %v", err)
	}
	if got := realGit(t, "", "--git-dir="+filepath.Join(base, "newpkg.git"), "rev-parse", "--verify", "refs/heads/master"); got == "" {
		t.Error("refs/heads/master not present in bare repository after Push")
	}
}

func TestPullPushRejectTamperedOrigin(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	bare := filepath.Join(base, "pkg-a.git")
	before := realGit(t, "", "--git-dir="+bare, "rev-parse", "refs/heads/master")

	realGit(t, cloned, "remote", "set-url", "origin", "ssh://evil.example/x.git")

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Pull returned nil error for tampered origin")
	} else if !strings.Contains(err.Error(), "origin") {
		t.Errorf("Pull error %q does not mention %q", err, "origin")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Push returned nil error for tampered origin")
	} else if !strings.Contains(err.Error(), "origin") {
		t.Errorf("Push error %q does not mention %q", err, "origin")
	}
	if got := realGit(t, "", "--git-dir="+bare, "rev-parse", "refs/heads/master"); got != before {
		t.Errorf("bare master = %q after rejected operations, want unchanged %q", got, before)
	}
}

func TestPullPushRejectSymlink(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "pkg-a"), filepath.Join(root, "pkg-link")); err != nil {
		t.Fatalf("symlink pkg-link: %v", err)
	}

	if _, err := c.Pull(context.Background(), "pkg-link"); err == nil {
		t.Error("Pull returned nil error for symlinked working copy")
	}
	if _, err := c.Push(context.Background(), "pkg-link"); err == nil {
		t.Error("Push returned nil error for symlinked working copy")
	}
}

func TestPullPushRejectMissingWorkCopy(t *testing.T) {
	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: "file:///nonexistent/"}

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for missing working copy")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for missing working copy")
	}

	// Directory exists but has no .git.
	if err := os.MkdirAll(filepath.Join(root, "pkg-a"), 0o755); err != nil {
		t.Fatalf("mkdir pkg-a: %v", err)
	}
	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for working copy without .git")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for working copy without .git")
	}
}

func TestPushHasNoForceOrTags(t *testing.T) {
	script := `case "$*" in
  *get-url*) printf '%s\n' 'ssh://aur@aur.archlinux.org/pkg-a.git' ;;
  *) printf '%s\n' "$@" ;;
esac`
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pkg-a", ".git"), 0o755); err != nil {
		t.Fatalf("mkdir pkg-a/.git: %v", err)
	}
	c := &Client{Root: root, GitPath: fakeGit(t, script), RemoteBase: "ssh://aur@aur.archlinux.org/"}

	contains := func(lines []string, want string) bool {
		for _, line := range lines {
			if line == want {
				return true
			}
		}
		return false
	}

	res, err := c.Push(context.Background(), "pkg-a")
	if err != nil {
		t.Fatalf("Push returned error: %v", err)
	}
	pushArgs := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	for _, want := range []string{"push", "ssh://aur@aur.archlinux.org/pkg-a.git", "HEAD:refs/heads/master"} {
		if !contains(pushArgs, want) {
			t.Errorf("push argv %q missing %q", pushArgs, want)
		}
	}
	for _, forbidden := range []string{"--force", "-f", "--tags"} {
		if contains(pushArgs, forbidden) {
			t.Errorf("push argv %q contains forbidden %q", pushArgs, forbidden)
		}
	}

	res, err = c.Pull(context.Background(), "pkg-a")
	if err != nil {
		t.Fatalf("Pull returned error: %v", err)
	}
	pullArgs := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	for _, want := range []string{"pull", "--ff-only", "origin", "master"} {
		if !contains(pullArgs, want) {
			t.Errorf("pull argv %q missing %q", pullArgs, want)
		}
	}
}

func TestPullPushRejectBadPkgbase(t *testing.T) {
	for _, bad := range []string{"../evil", "a/b", "-x", "", "Bad"} {
		t.Run(bad, func(t *testing.T) {
			root := t.TempDir()
			c := &Client{Root: root, GitPath: fakeGit(t, "exit 99"), RemoteBase: "file:///nonexistent/"}
			if _, err := c.Pull(context.Background(), bad); err == nil {
				t.Errorf("Pull(%q) returned nil error", bad)
			} else if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("Pull(%q) error %v does not wrap validate.ErrInvalid", bad, err)
			}
			if _, err := c.Push(context.Background(), bad); err == nil {
				t.Errorf("Push(%q) returned nil error", bad)
			} else if !errors.Is(err, validate.ErrInvalid) {
				t.Errorf("Push(%q) error %v does not wrap validate.ErrInvalid", bad, err)
			}
		})
	}
}

func TestPushRejectsPushInsteadOfRedirect(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	bare := filepath.Join(base, "pkg-a.git")
	before := realGit(t, "", "--git-dir="+bare, "rev-parse", "refs/heads/master")

	// Local pushInsteadOf rewrites pushes to ssh://aur@... to a local
	// evil directory without changing `remote get-url origin`.
	evil := t.TempDir()
	realGit(t, cloned, "config", "url.file://"+evil+"/.pushInsteadOf", "ssh://aur@aur.archlinux.org/")
	// Make a local commit that Push would otherwise send.
	if err := os.WriteFile(filepath.Join(cloned, "update.txt"), []byte("update\n"), 0o644); err != nil {
		t.Fatalf("write update.txt: %v", err)
	}
	realGit(t, cloned, "add", ".")
	realGit(t, cloned, "commit", "-m", "push this commit")

	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Push returned nil error for pushInsteadOf redirect")
	}
	if got := realGit(t, "", "--git-dir="+bare, "rev-parse", "refs/heads/master"); got != before {
		t.Errorf("bare master = %q after rejected Push, want unchanged %q", got, before)
	}
	if _, err := os.Stat(filepath.Join(evil, "pkg-a.git")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("evil directory gained a repository (stat err = %v), want none", err)
	}
}

func TestPullPushRejectIncludePath(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	included := filepath.Join(t.TempDir(), "included.conf")
	if err := os.WriteFile(included, []byte(""), 0o644); err != nil {
		t.Fatalf("write included config: %v", err)
	}
	realGit(t, cloned, "config", "include.path", included)

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for include.path in local config")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for include.path in local config")
	}
}

func TestPullPushRejectCommandConfig(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	marker := filepath.Join(t.TempDir(), "marker")
	realGit(t, cloned, "config", "core.sshCommand", "touch "+marker)

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for core.sshCommand in local config")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for core.sshCommand in local config")
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("marker file exists (stat err = %v), command config was executed", err)
	}
}

func TestPullPushRejectWorktreeConfig(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	marker := filepath.Join(t.TempDir(), "marker")
	// Enable worktree config and place a command-valued key in
	// .git/config.worktree, where the plain .git/config scan would miss it.
	realGit(t, cloned, "config", "extensions.worktreeConfig", "true")
	realGit(t, cloned, "config", "--worktree", "core.sshCommand", "touch "+marker)
	if _, err := os.Stat(filepath.Join(cloned, ".git", "config.worktree")); err != nil {
		t.Fatalf("config.worktree not created: %v", err)
	}

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for core.sshCommand in config.worktree")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for core.sshCommand in config.worktree")
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("marker file exists (stat err = %v), command config was executed", err)
	}
}

func TestPullPushRejectWorktreeConfigWithoutExtension(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	marker := filepath.Join(t.TempDir(), "marker")
	// A present config.worktree is scanned even without
	// extensions.worktreeConfig, as layered defense.
	if err := os.WriteFile(filepath.Join(cloned, ".git", "config.worktree"),
		[]byte("[core]\n\tsshCommand = touch "+marker+"\n"), 0o644); err != nil {
		t.Fatalf("write config.worktree: %v", err)
	}

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for core.sshCommand in config.worktree")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for core.sshCommand in config.worktree")
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("marker file exists (stat err = %v), command config was executed", err)
	}
}

func TestPullPushRejectWorktreeConfigSymlink(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	target := filepath.Join(t.TempDir(), "target.conf")
	if err := os.WriteFile(target, []byte(""), 0o644); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(cloned, ".git", "config.worktree")); err != nil {
		t.Fatalf("symlink config.worktree: %v", err)
	}

	if _, err := c.Pull(context.Background(), "pkg-a"); err == nil {
		t.Error("Pull returned nil error for symlinked config.worktree")
	}
	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Error("Push returned nil error for symlinked config.worktree")
	}
}

func TestPushRejectsPushURLMismatch(t *testing.T) {
	base := t.TempDir()
	fileURL := seedBare(t, base, "pkg-a", map[string]string{"PKGBUILD": "pkgname=pkg-a\n"})

	root := t.TempDir()
	c := &Client{Root: root, GitPath: "git", RemoteBase: fileURL}
	if _, err := c.Clone(context.Background(), "pkg-a"); err != nil {
		t.Fatalf("Clone returned error: %v", err)
	}
	cloned := filepath.Join(root, "pkg-a")
	realGit(t, cloned, "remote", "set-url", "--push", "origin", "ssh://evil.example/x.git")

	if _, err := c.Push(context.Background(), "pkg-a"); err == nil {
		t.Fatal("Push returned nil error for push URL mismatch")
	} else if !strings.Contains(err.Error(), "origin") {
		t.Errorf("Push error %q does not mention %q", err, "origin")
	}
}

func TestCloneCancelledContextCreatesNoRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nonexistent-root")
	c := &Client{Root: root, GitPath: "git", RemoteBase: "file:///nonexistent/"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.Clone(ctx, "pkg-a"); err == nil {
		t.Fatal("Clone returned nil error for cancelled context")
	} else if !errors.Is(err, context.Canceled) {
		t.Errorf("Clone error %v does not wrap context.Canceled", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("root %q was created (stat err = %v) despite cancelled context", root, err)
	}
}

func TestCommandError(t *testing.T) {
	c := &Client{
		Root:       t.TempDir(),
		GitPath:    fakeGit(t, `echo "fatal: nope" >&2; exit 128`),
		RemoteBase: "file:///nonexistent/",
	}
	res, err := c.Clone(context.Background(), "pkg-a")
	if err == nil {
		t.Fatal("Clone returned nil error")
	}
	var ce *CommandError
	if !errors.As(err, &ce) {
		t.Fatalf("errors.As(*CommandError) failed for %T: %v", err, err)
	}
	if ce.ExitCode != 128 {
		t.Errorf("ExitCode = %d, want 128", ce.ExitCode)
	}
	if !strings.Contains(ce.Stderr, "nope") {
		t.Errorf("CommandError.Stderr = %q, want it to contain %q", ce.Stderr, "nope")
	}
	if !strings.Contains(res.Stderr, "nope") {
		t.Errorf("Result.Stderr = %q, want it to contain %q", res.Stderr, "nope")
	}
	if ce.Unwrap() == nil {
		t.Error("CommandError.Unwrap() returned nil")
	}
}
