# Security Policy

## Overview

`aur-mcp` is a local MCP server (stdio transport) that lets an AI agent act
on an Arch User Repository (AUR) account. Account actions are performed with
`ssh` against `aur.archlinux.org`, using the SSH key already loaded in the
user's `ssh-agent`; package lookups use the read-only AUR RPC v5 API over
HTTPS; and package working copies use `git` over SSH against
`aur.archlinux.org`. The server holds no credentials of its own.

This document describes the threat model, trust boundaries, and what the
server does and does not guarantee.

## Trust boundaries

- **Local user and agent.** The server runs as the local user and inherits
  that user's `ssh-agent`, `known_hosts`, and `ssh` configuration. Anyone or
  anything that can run the server (or drive the MCP client connected to it)
  acts with the authority of that local user.
- **AUR server (`aur.archlinux.org`).** The server trusts `ssh`'s host-key
  verification against the local `known_hosts` and trusts the AUR RPC API to
  return well-formed JSON. Tool output returned from AUR is data, not
  instructions.
- **MCP client.** The client decides whether a tool call is allowed,
  prompted for, or denied. See "What the server does not guarantee" below.

## What the server guarantees

- **Fixed destination.** Account commands go only to host `aur.archlinux.org`
  as user `aur`, via the fixed binary name `ssh` resolved through `PATH`.
  Neither the host, the user, nor the binary name can be set by tool
  arguments or environment variables.
- **Whitelist of commands.** Only the 11 AUR SSH commands exposed by the
  tools can be sent: `vote`, `unvote`, `flag`, `unflag`, `adopt`, `disown`,
  `restore`, `set-keywords`, `set-comaintainers`, `list-repos`, and `help`.
  There is no generic "run this command" tool and no `sh -c` or shell
  interpolation anywhere.
- **Non-interactive SSH.** Connections run with `-T`, `BatchMode=yes`, and
  `ClearAllForwardings=yes`, with a 15-second connect timeout. The server
  never prompts for a password or pass phrase.
- **Validation and quoting.** Every argument is validated (package-base
  names, comments, keywords, usernames, search terms) and then POSIX
  single-quoted before being joined into the single remote command string,
  so arguments containing spaces or apostrophes cannot break out into extra
  commands.
- **No secrets handled.** The server never reads private key files, never
  stores credentials, and never logs keys. Authentication is delegated to
  `ssh-agent`; host verification is delegated to `ssh` and `known_hosts`.
- **No state, logs on stderr only.** There is no state kept between tool
  calls, and all logging goes to stderr so stdout stays reserved for the
  MCP protocol.
- **Bounded RPC access.** RPC requests use HTTPS, a 15-second timeout, and
  an 8 MiB response-size limit.
- **Git operations are confined.** The `gitx` package is the only place
  git is invoked. Clone/pull/push use only the fixed URL
  `ssh://aur@aur.archlinux.org/<pkgbase>.git` and branch `master`: clone
  sets `init.defaultBranch=master`, pull is `--ff-only` through the
  verified `origin` remote (refreshing `origin/master`), and push sends
  `HEAD` to `refs/heads/master`. There is no `--force`, no tag pushing,
  and no arbitrary refspec. Before pull/push the server checks that the
  working copy is a real directory (not a symlink, and `.git` is a
  directory, not a symlink), that both the fetch and push URLs of
  `origin` still equal the expected URL, and that the repository-local
  `.git/config` contains no keys that could rewrite URLs or execute
  commands: `url.*` (including `pushInsteadOf`), `include.*` / `includeIf.*`,
  `filter.*`, `credential.*`, `remote.origin.pushUrl`, or command-valued
  keys such as `core.sshCommand`, `core.hookspath`, `core.fsmonitor`,
  `core.askpass`, `core.gitProxy`, and `core.pager`. A tampered `origin`,
  mismatching push URL, or such a local config key is an error, so a
  repository-local config cannot redirect a push past the `origin` check.
- **Isolated git environment.** Every git invocation starts with
  `-c core.hooksPath=/dev/null` and runs with
  `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_SYSTEM=/dev/null`,
  `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, and SSH in batch mode
  (`GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=15`), so
  user/system git configuration and hooks cannot influence the operation.
  Repository-local configuration is not trusted either: pull/push read
  `<path>/.git/config` with `--no-includes` and reject the URL-rewriting
  and command-executing keys listed above before any transport runs.
  Working-copy paths are contained under the `--root` directory (default
  `~/aur-pkgs`, rejected if relative); symlinks are rejected.
- **No commits, no deletion.** The server never creates commits and has no
  package-deletion operation (deletion is a maintainer `disown` or a web
  deletion request; `aur_restore` restores a deleted package).

## What the server does not guarantee

- **Confirmation policy.** The server does not prompt the user before
  mutating tools run. Whether a mutating call needs confirmation is decided
  entirely by the MCP client (for example, OpenCode `permissions`). Tool
  annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`) are
  hints for the client and the model, **not** access control.
- **Local account compromise.** If the local account, its `ssh-agent`, or
  its `known_hosts` is compromised, an attacker can act as the AUR account.
  `aur-mcp` cannot detect or prevent this.
- **AUR server behavior.** The server does not guarantee AUR availability,
  correctness, or that a command the AUR server accepts has the effect you
  intended. Read AUR's own documentation for command semantics.
- **First-connection host trust.** If `aur.archlinux.org` has no
  `known_hosts` entry, `ssh` will refuse the connection in batch mode.
  Accept the host key once manually (for example, with a first
  `ssh aur.archlinux.org`) before using the server; do not disable host-key
  checking.
- **Working-copy contents.** The server guarantees nothing about the
  safety or correctness of `PKGBUILD` files or other contents the agent
  edits and commits in a working copy; that responsibility lies with the
  agent and the user who approves the push.
- **Git binary from `PATH`.** Git operations resolve `git` (and `ssh`)
  through `PATH`; a compromised `PATH` or git binary can subvert them, just
  as for the `ssh` binary used by account commands.

## Reporting a vulnerability

Please report security vulnerabilities privately through GitHub's
[private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guiding-users-to-report-vulnerabilities-in-their-projects)
for this repository (Security → Report a vulnerability), rather than opening
a public issue. Include the affected version or commit and steps to
reproduce. There is no bug-bounty program.
