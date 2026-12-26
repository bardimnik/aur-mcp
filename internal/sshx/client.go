// Package sshx runs AUR maintainer commands over SSH.
//
// The host and the ssh binary path are fixed defaults on Client and are
// never taken from tool arguments or the environment. Each remote
// command is a whitelist verb followed by validated arguments, each
// token POSIX single-quote escaped and joined into one string, since
// the AUR server splits the remote command with shlex.split.
package sshx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/bardimnik/aur-mcp/internal/validate"
)

// DefaultPath is the ssh binary used when Client.Path is empty.
const DefaultPath = "ssh"

// DefaultHost is the AUR host used when Client.Host is empty.
const DefaultHost = "aur.archlinux.org"

// Result holds the captured output of a completed ssh invocation.
type Result struct {
	Stdout string
	Stderr string
}

// CommandError describes a failed ssh invocation.
type CommandError struct {
	Command  string
	ExitCode int
	Stderr   string
	Err      error
}

// Error returns a human-readable description of the failure.
func (e *CommandError) Error() string {
	if e.Stderr != "" {
		return fmt.Sprintf("aur %s failed (exit %d): %s", e.Command, e.ExitCode, e.Stderr)
	}
	if e.Err != nil {
		return fmt.Sprintf("aur %s failed: %v", e.Command, e.Err)
	}
	return fmt.Sprintf("aur %s failed (exit %d)", e.Command, e.ExitCode)
}

// Unwrap returns the underlying execution error.
func (e *CommandError) Unwrap() error {
	return e.Err
}

// Client runs AUR commands over SSH.
type Client struct {
	Path string
	Host string
}

// New returns a Client with the default ssh path and AUR host.
func New() *Client {
	return &Client{Path: DefaultPath, Host: DefaultHost}
}

// Vote votes for a package base.
func (c *Client) Vote(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"vote", pkgbase})
}

// Unvote removes a vote for a package base.
func (c *Client) Unvote(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"unvote", pkgbase})
}

// Flag flags a package base as out of date with a comment.
func (c *Client) Flag(ctx context.Context, pkgbase, comment string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	if err := validate.Comment(comment); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"flag", pkgbase, comment})
}

// Unflag clears the out-of-date flag on a package base.
func (c *Client) Unflag(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"unflag", pkgbase})
}

// Adopt adopts an orphan package base.
func (c *Client) Adopt(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"adopt", pkgbase})
}

// Disown disowns a package base.
func (c *Client) Disown(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"disown", pkgbase})
}

// Restore restores a package base from the trash.
func (c *Client) Restore(ctx context.Context, pkgbase string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	return c.run(ctx, []string{"restore", pkgbase})
}

// SetKeywords replaces the keywords of a package base.
func (c *Client) SetKeywords(ctx context.Context, pkgbase string, keywords []string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	if err := validate.Keywords(keywords); err != nil {
		return Result{}, err
	}
	tokens := []string{"set-keywords", pkgbase}
	tokens = append(tokens, keywords...)
	return c.run(ctx, tokens)
}

// SetComaintainers replaces the comaintainers of a package base.
func (c *Client) SetComaintainers(ctx context.Context, pkgbase string, usernames []string) (Result, error) {
	if err := validate.PackageBase(pkgbase); err != nil {
		return Result{}, err
	}
	if err := validate.Usernames(usernames); err != nil {
		return Result{}, err
	}
	tokens := []string{"set-comaintainers", pkgbase}
	tokens = append(tokens, usernames...)
	return c.run(ctx, tokens)
}

// ListRepos lists the AUR repositories.
func (c *Client) ListRepos(ctx context.Context) (Result, error) {
	return c.run(ctx, []string{"list-repos"})
}

// Help shows the AUR SSH command help.
func (c *Client) Help(ctx context.Context) (Result, error) {
	return c.run(ctx, []string{"help"})
}

// quote returns s wrapped in POSIX single quotes, with embedded
// single quotes escaped as:
//
//	'\''
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// args builds the ssh argv for a remote command, applying the default
// host for an empty Host field.
func (c *Client) args(remoteCommand string) []string {
	host := c.Host
	if host == "" {
		host = DefaultHost
	}
	return []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ClearAllForwardings=yes",
		"-o", "ConnectTimeout=15",
		host,
		remoteCommand,
	}
}

// run executes tokens as one quoted remote command over ssh and
// returns the captured output together with any error.
func (c *Client) run(ctx context.Context, tokens []string) (Result, error) {
	path := c.Path
	if path == "" {
		path = DefaultPath
	}
	quoted := make([]string, len(tokens))
	for i, token := range tokens {
		quoted[i] = quote(token)
	}
	command := strings.Join(quoted, " ")

	var out, errBuf bytes.Buffer
	cmd := exec.CommandContext(ctx, path, c.args(command)...)
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	cmd.WaitDelay = 2 * time.Second

	if err := cmd.Run(); err != nil {
		res := Result{Stdout: out.String(), Stderr: errBuf.String()}
		return res, &CommandError{
			Command:  command,
			ExitCode: exitCode(err),
			Stderr:   strings.TrimSpace(errBuf.String()),
			Err:      err,
		}
	}
	return Result{Stdout: out.String(), Stderr: errBuf.String()}, nil
}

// exitCode returns the process exit code, or -1 for errors that are
// not *exec.ExitError (for example, a missing binary or a cancelled
// context).
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}
