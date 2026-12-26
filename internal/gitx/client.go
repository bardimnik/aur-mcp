// Package gitx manages local AUR working copies with the git binary.
//
// Every invocation is an argv array passed to exec.CommandContext, never a
// shell string. Git is isolated from the user and system configuration and
// from hooks, and uses a non-interactive SSH command, so a clone cannot be
// influenced by local git config or by scripts in the repository.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bardimnik/aur-mcp/internal/validate"
)

// DefaultGitPath is the git binary used when Client.GitPath is empty.
const DefaultGitPath = "git"

// DefaultRemoteBase is the AUR remote base used when Client.RemoteBase is
// empty.
const DefaultRemoteBase = "ssh://aur@aur.archlinux.org/"

// defaultSSHCommand is the SSH command used for git transport.
const defaultSSHCommand = "ssh -o BatchMode=yes -o ConnectTimeout=15"

// Result holds the captured output of a completed git invocation.
type Result struct {
	Stdout string
	Stderr string
}

// CommandError describes a failed git invocation.
type CommandError struct {
	Command  string
	ExitCode int
	Stderr   string
	Err      error
}

// Error returns a human-readable description of the failure.
func (e *CommandError) Error() string {
	if e.Stderr != "" {
		return fmt.Sprintf("git %s failed (exit %d): %s", e.Command, e.ExitCode, e.Stderr)
	}
	if e.Err != nil {
		return fmt.Sprintf("git %s failed: %v", e.Command, e.Err)
	}
	return fmt.Sprintf("git %s failed (exit %d)", e.Command, e.ExitCode)
}

// Unwrap returns the underlying execution error.
func (e *CommandError) Unwrap() error {
	return e.Err
}

// Client manages AUR working copies rooted at Root.
type Client struct {
	Root       string
	GitPath    string
	RemoteBase string
}

// New returns a Client for root with the default git path and remote base.
func New(root string) *Client {
	return &Client{Root: root, GitPath: DefaultGitPath, RemoteBase: DefaultRemoteBase}
}

// Clone clones pkgbase into Root/<pkgbase>. It fails if the destination
// already exists, leaving any existing content untouched.
func (c *Client) Clone(ctx context.Context, pkgbase string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	path, err := c.workPath(pkgbase)
	if err != nil {
		return Result{}, err
	}
	if _, err := os.Lstat(path); err == nil {
		return Result{}, fmt.Errorf("working copy already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("stat working copy %s: %w", path, err)
	}
	if err := os.MkdirAll(c.Root, 0o755); err != nil {
		return Result{}, fmt.Errorf("create root %s: %w", c.Root, err)
	}
	return c.run(ctx, "", "-c", "init.defaultBranch=master", "clone", "--origin", "origin", c.remoteURL(pkgbase), path)
}

// List returns the sorted package base names of valid working copies under
// Root. A missing Root yields an empty, non-nil slice.
func (c *Client) List(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.Root == "" || !filepath.IsAbs(c.Root) {
		return nil, fmt.Errorf("root %q must be an absolute path", c.Root)
	}
	entries, err := os.ReadDir(c.Root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, err
	}
	result := []string{}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if err := validate.PackageBase(entry.Name()); err != nil {
			continue
		}
		info, err := os.Lstat(filepath.Join(c.Root, entry.Name(), ".git"))
		if err != nil {
			continue
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		result = append(result, entry.Name())
	}
	sort.Strings(result)
	return result, nil
}

// Pull fast-forwards an existing working copy from its verified origin
// remote. It refuses diverged histories and never falls back to a merge.
func (c *Client) Pull(ctx context.Context, pkgbase string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	path, _, err := c.existingWorkPath(ctx, pkgbase)
	if err != nil {
		return Result{}, err
	}
	// Pull through the verified origin remote so refs/remotes/origin/master
	// is refreshed; pulling by URL would leave the tracking branch stale.
	return c.run(ctx, "", "-C", path, "pull", "--ff-only", "origin", "master")
}

// Push pushes HEAD of an existing working copy to master of its verified
// origin remote. It never uses --force and never pushes tags.
func (c *Client) Push(ctx context.Context, pkgbase string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	path, url, err := c.existingWorkPath(ctx, pkgbase)
	if err != nil {
		return Result{}, err
	}
	return c.run(ctx, "", "-C", path, "push", url, "HEAD:refs/heads/master")
}

// existingWorkPath validates pkgbase and Root and returns the working copy
// path together with the expected origin URL, after verifying that the
// working copy exists and is not a symlink, that <path>/.git is a real
// directory and not a symlink, that the repository-local config contains
// no keys that could rewrite URLs or execute commands, and that both the
// fetch and push URLs of the origin remote still point at the expected
// URL.
func (c *Client) existingWorkPath(ctx context.Context, pkgbase string) (string, string, error) {
	path, err := c.workPath(pkgbase)
	if err != nil {
		return "", "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", "", fmt.Errorf("stat working copy %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", "", fmt.Errorf("working copy %q is a symlink", path)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("working copy %q is not a directory", path)
	}
	dotGit, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil {
		return "", "", fmt.Errorf("stat %s/.git: %w", path, err)
	}
	if dotGit.Mode()&os.ModeSymlink != 0 || !dotGit.IsDir() {
		return "", "", fmt.Errorf("%s/.git is not a real directory", path)
	}
	if err := c.rejectUnsafeLocalConfig(ctx, path); err != nil {
		return "", "", err
	}
	url := c.remoteURL(pkgbase)
	for _, args := range [][]string{
		{"remote", "get-url", "origin"},
		{"remote", "get-url", "--push", "origin"},
	} {
		res, err := c.run(ctx, "", append([]string{"-C", path}, args...)...)
		if err != nil {
			return "", "", fmt.Errorf("get origin remote for %s: %w", path, err)
		}
		if got := strings.TrimSpace(res.Stdout); got != url {
			return "", "", fmt.Errorf("origin remote mismatch: got %q, want %q", got, url)
		}
	}
	return path, url, nil
}

// rejectUnsafeLocalConfig rejects repository-local config keys that could
// rewrite remote URLs (url.*, include*, filter.*, credential.*, a push URL
// for origin) or cause git to execute commands (core.sshCommand and other
// command-valued keys). Checking the fetch URL alone is not enough: a
// local url.*.pushInsteadOf or include.path can redirect a push past the
// origin check, and command-valued keys run even on pull. The local config
// files are read directly with --no-includes so includes cannot hide keys.
// extensions.* is rejected because extensions.worktreeConfig would make
// git honour .git/config.worktree; that file is scanned as well whenever
// present, as layered defense.
func (c *Client) rejectUnsafeLocalConfig(ctx context.Context, path string) error {
	if err := c.scanLocalConfigFile(ctx, path, filepath.Join(path, ".git", "config")); err != nil {
		return err
	}
	worktreeConfig := filepath.Join(path, ".git", "config.worktree")
	info, err := os.Lstat(worktreeConfig)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", worktreeConfig, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("unsafe repository-local config file %s: not a regular file", worktreeConfig)
	}
	return c.scanLocalConfigFile(ctx, path, worktreeConfig)
}

func (c *Client) scanLocalConfigFile(ctx context.Context, path, file string) error {
	res, err := c.run(ctx, "", "-C", path, "config", "--file", file, "--list", "--name-only", "--no-includes")
	if err != nil {
		return fmt.Errorf("read repository-local config %s: %w", file, err)
	}
	for _, line := range strings.Split(res.Stdout, "\n") {
		key := strings.ToLower(strings.TrimSpace(line))
		if key == "" {
			continue
		}
		if isUnsafeLocalConfigKey(key) {
			return fmt.Errorf("unsafe repository-local git config key %q in %s", key, path)
		}
	}
	return nil
}

func isUnsafeLocalConfigKey(key string) bool {
	for _, prefix := range []string{"url.", "include.", "includeif.", "filter.", "credential.", "extensions."} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	switch key {
	case "remote.origin.pushurl",
		"core.sshcommand", "core.hookspath", "core.fsmonitor", "core.askpass",
		"core.gitproxy", "core.alternaterefscommand", "core.pager",
		"core.editor", "core.attributesfile":
		return true
	}
	return false
}

// remoteURL returns the clone URL for pkgbase, applying the default remote
// base when RemoteBase is empty.
func (c *Client) remoteURL(pkgbase string) string {
	base := c.RemoteBase
	if base == "" {
		base = DefaultRemoteBase
	}
	return strings.TrimRight(base, "/") + "/" + pkgbase + ".git"
}

// workPath validates pkgbase and Root and returns Root/<pkgbase>, ensuring
// the result stays inside Root.
func (c *Client) workPath(pkgbase string) (string, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return "", err
	}
	if c.Root == "" || !filepath.IsAbs(c.Root) {
		return "", fmt.Errorf("root %q must be an absolute path", c.Root)
	}
	path := filepath.Join(c.Root, pkgbase)
	cleanRoot := filepath.Clean(c.Root)
	prefix := cleanRoot
	if !strings.HasSuffix(prefix, string(os.PathSeparator)) {
		prefix += string(os.PathSeparator)
	}
	if !strings.HasPrefix(filepath.Clean(path), prefix) {
		return "", fmt.Errorf("working copy path %q escapes root %q", path, c.Root)
	}
	return path, nil
}

// run executes the git binary with args, prefixed by the hooks isolation
// flag, and returns the captured output together with any error. The
// Result is returned even when the invocation fails.
func (c *Client) run(ctx context.Context, dir string, args ...string) (Result, error) {
	gitPath := c.GitPath
	if gitPath == "" {
		gitPath = DefaultGitPath
	}
	fullArgs := append([]string{"-c", "core.hooksPath=/dev/null"}, args...)

	var out, errBuf bytes.Buffer
	cmd := exec.CommandContext(ctx, gitPath, fullArgs...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_SSH_COMMAND="+defaultSSHCommand,
	)
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	cmd.WaitDelay = 2 * time.Second

	if err := cmd.Run(); err != nil {
		return Result{Stdout: out.String(), Stderr: errBuf.String()}, &CommandError{
			Command:  strings.Join(fullArgs, " "),
			ExitCode: exitCode(err),
			Stderr:   strings.TrimSpace(errBuf.String()),
			Err:      err,
		}
	}
	return Result{Stdout: out.String(), Stderr: errBuf.String()}, nil
}

// exitCode returns the process exit code, or -1 for errors that are not
// *exec.ExitError (for example, a missing binary or a cancelled context).
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
