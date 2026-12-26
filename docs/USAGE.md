# Using aur-mcp — practical guide

[README](../README.md) · [Русская версия](USAGE.ru.md)

This guide walks through real tasks: what to ask an AI agent, which tool gets
called, what the server sends to AUR, what comes back, and what to do when
something fails. For installation and the minimal configuration see
[README.md](../README.md).

## 1. Mental model

`aur-mcp` is a local MCP server. It does not talk to an AI model itself and it
does not decide when to ask for confirmation:

```
agent → MCP client (permissions: allow / ask)
      → aur-mcp tool handler (validation, result formatting)
      → ssh aur.archlinux.org <AUR command>   or   HTTPS GET /rpc/v5/...
      → git clone/pull/push aur@aur.archlinux.org/<pkgbase>.git (working copy
        under --root)
```

- **The agent** decides which tool to call and with which arguments.
- **The MCP client** (OpenCode, etc.) enforces permissions: read-only tools
  can run on `allow`, mutating tools are configured as `ask` so a human
  approves every change.
- **aur-mcp** validates arguments, escapes them, runs a fixed `ssh` command
  (or the read-only RPC request), and returns text.
- **AUR** is the final authority: your key must be registered there, your
  email verified, and you must have the rights for the action.

## 2. Setup checklist

1. Install the binary:

   ```sh
   go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest
   "$(go env GOPATH)/bin/aur-mcp" --version
   ```

2. Check the SSH key and host key once manually:

   ```sh
   ssh-add -l
   ssh aur.archlinux.org help
   ```

   The second command prints the AUR command list. An "Interactive shell is
   disabled" greeting during a manual plain `ssh aur.archlinux.org` is
   expected and proves authentication works.

3. Verify your AUR account email address on the AUR website.

4. For git work: install `git` and configure `user.name`/`user.email` for
   commits (the server does not commit). Add `--root` with an absolute path
   to the `command` array (default `~/aur-pkgs`); a relative path exits 1
   with `aur-mcp: --root must be an absolute path: "<path>"`.

5. Add the server and permissions to `opencode.json` (full snippet in the
   README). Mutating tools should be `ask`; read-only tools can be `allow`.

6. Start a new client session and ask for something read-only first.


## 3. Read-only scenarios

Read-only tools never ask for confirmation when configured as `allow`.

### 3.1. What do I maintain?

Prompt: *"List the AUR packages I maintain."*

Call: `aur_list_repos` with no arguments.

Server sends: `ssh aur.archlinux.org 'list-repos'`.

Result: one package base per line (the AUR command prefixes orphan or
co-maintained entries with markers). An empty result means you maintain no
package bases.

### 3.2. Search for a package

Prompt: *"Search AUR for `yay` and show its version and votes."*

Calls: `aur_search` `{"keyword": "yay", "by": "name-desc"}` — or `by: "name"`
for exact name search — followed by `aur_info` `{"names": ["yay"]}`.

Supported `by` values: `name`, `name-desc`, `maintainer`, `comaintainers`,
`depends`, `makedepends`, `optdepends`, `checkdepends`, `provides`,
`conflicts`, `replaces`, `groups`, `submitter`. The keyword must be at least
two characters and the field has to be one of those; anything else is rejected
locally before any network call.

### 3.3. Information about packages

Prompt: *"Show details for yay and paru."*

Call: `aur_info` `{"names": ["yay", "paru"]}` — 1 to 100 names per call,
each validated like a package base name.

Result: package records as returned by RPC v5 (version, description, votes,
maintainer, dependencies, license, keywords, ...).

## 4. Mutating scenarios

In the recommended configuration every call below is intercepted by the
client's `ask` prompt. Review the tool name and arguments in the prompt
before approving.

### 4.1. Vote and unvote

Prompt: *"Vote for the `yay` package on AUR."*

- Tool: `aur_vote` `{"pkgbase": "yay"}`
- SSH command: `vote 'yay'`
- Result: `ok` on success (the AUR command prints nothing).
- AUR rejects a second vote with an error; `aur_unvote` without a vote is
  rejected too.

Prompt: *"Remove my vote from yay."* → `aur_unvote` `{"pkgbase": "yay"}`.

### 4.2. Flag and unflag out-of-date

Prompt: *"Flag `yay` out-of-date: it fails to build with the new Go."*

- Tool: `aur_flag` `{"pkgbase": "yay", "comment": "it fails to build with the new Go"}`
- The comment must be 3–1000 characters after trimming; spaces, apostrophes,
  and other characters are allowed and passed to AUR as one argument.
- Result: `ok`.
- Flagging a package that is already flagged is accepted by AUR (the first
  flag is kept).

`aur_unflag` `{"pkgbase": "yay"}` removes the flag (allowed for the
maintainer, a co-maintainer, or the user who flagged it).

### 4.3. Replace keywords

Prompt: *"Set the keywords of `yay` to pacman and wrapper."*

- Tool: `aur_set_keywords` `{"pkgbase": "yay", "keywords": ["pacman", "wrapper"]}`
- This **replaces the entire list**. To add one keyword, pass the full new
  list.
- Empty list (`"keywords": []`) clears all keywords.
- Limits: up to 20 keywords, each 1–64 characters, no spaces.
- You must maintain or co-maintain the package.

### 4.4. Replace co-maintainers

Prompt: *"Make alice and bob co-maintainers of `yay`."*

- Tool: `aur_set_comaintainers` `{"pkgbase": "yay", "usernames": ["alice", "bob"]}`
- This **replaces the entire co-maintainer list**; existing co-maintainers
  not listed are removed. Empty list removes all.
- Limits: up to 20 usernames; each username must exist on AUR.
- Only the package maintainer can change co-maintainers.

### 4.5. Adopt an orphan package

Prompt: *"Request adoption of the orphan package `foo`."*

- Tool: `aur_adopt` `{"pkgbase": "foo"}`
- AUR files an adoption **request**; a package maintainer must grant it on
  the AUR website. The successful result contains AUR's warning explaining
  this — it is not an error.
- Only orphan packages can be adopted; a second pending request is rejected.

### 4.6. Restore a deleted package

Prompt: *"Restore the deleted package `foo`."*

- Tool: `aur_restore` `{"pkgbase": "foo"}`
- AUR restores it as an orphan and prints a warning (returned in the output);
  run `aur_adopt` afterwards if you want to maintain it.
- The name must be a valid package base and must not already exist.

### 4.7. Disown a package

Prompt: *"Disown `yay`."*

- Tool: `aur_disown` `{"pkgbase": "yay"}`
- If co-maintainers exist, the first one becomes the new maintainer;
  otherwise the package becomes an orphan.
- This is a significant, user-visible change; consider revoking it only by
  re-adopting the package through the normal process.

## 5. Git workflow

The `aur_pkg_*` tools clone, pull, and push package bases over git/SSH.
Local working copies live under the `--root` directory (`<root>/<pkgbase>`,
default `~/aur-pkgs`; see the README for the `--root` flag). The server never
commits or edits files: the agent makes changes with its normal shell/file
tools and commits locally (git needs configured `user.name`/`user.email`),
then asks the server to push. `aur_pkg_clone`, `aur_pkg_pull`, and
`aur_pkg_push` are mutating and should be `ask`; `aur_pkg_list` is
read-only and can stay `allow`.

### 5.1. Update an existing package

Prompt: *"Update `yay` on AUR."*

1. Clone: `aur_pkg_clone` `{"pkgbase": "yay"}` — creates `<root>/yay`. An
   existing directory is an error; the server never overwrites it.
2. Edit the files in `<root>/yay` with your normal tools, then commit locally
   (`git -C <root>/yay add ...`, `git -C <root>/yay commit ...`).
3. Push: `aur_pkg_push` `{"pkgbase": "yay"}` — sends `HEAD` to
   `refs/heads/master` at the fixed URL
   `ssh://aur@aur.archlinux.org/yay.git`. No `--force`, no tags.

### 5.2. Publish a new package

Prompt: *"Publish a new package `my-pkg` on AUR."*

1. `aur_pkg_clone` `{"pkgbase": "my-pkg"}` — AUR returns an empty
   repository; the local branch is `master` (via `init.defaultBranch`).
2. Create `PKGBUILD` and `.SRCINFO` in `<root>/my-pkg`, then
   `git add`, `git commit` (needs `user.name`/`user.email`).
3. `aur_pkg_push` `{"pkgbase": "my-pkg"}` — creates the package base in
   AUR (confirmation `ask` applies). Pushing a new package requires a
   verified AUR email.

### 5.3. Refresh before editing

`aur_pkg_pull` `{"pkgbase": "yay"}` does a `--ff-only` pull from the fixed
URL. If local and remote history have diverged, pull fails and leaves the
working copy untouched — resolve the divergence manually with your own git,
then push.

### 5.4. List local copies

`aur_pkg_list` `{}` returns `{"repositories": [...]}` with the package
bases present under the root. If the root directory does not exist, the
list is empty.

### 5.5. What there is not

- No deletion: SSH has no delete command. A maintainer can `aur_disown`
  (v1) or file a web deletion request; a deleted package can be restored
  with `aur_restore`.
- No force-push, tags, or other branches; no server-side commits.
- No package building (`makepkg`, `namcap`, ...).

## 6. Reading results and errors

| Situation | What the tool returns |
|---|---|
| Command succeeded silently (most mutations, `list-repos` whitespace) | `ok` |
| Command printed text (`list-repos`, `help`) | The trimmed stdout text |
| Command succeeded with a warning (`adopt`, `restore`) | Warning text; **not** an error |
| AUR rejected the command | Error with AUR's stderr message, e.g. `aur 'flag' 'foo' 'x' failed (exit 1): flag: ...` |
| SSH could not connect / key rejected / host key unknown | Error from `ssh` (timeout, `Permission denied (publickey)`, `Host key verification failed`) |
| Invalid argument caught locally | Error mentioning `invalid value`; nothing is sent to AUR |
| `aur_pkg_clone` on an existing directory | Error; the existing working copy is left untouched |
| `origin remote mismatch` (pull/push) | The working copy's `origin` does not equal `ssh://aur@aur.archlinux.org/<pkgbase>.git`, or a path component is a symlink; fix `origin` manually or re-clone |
| Pull not fast-forward | Local and remote history diverged; `pull` is `--ff-only` — resolve manually with your own git |
| `aur_pkg_list` with a missing root | `{"repositories": []}` (empty list) |
| `--root must be an absolute path` | Relative `--root`; server exits 1 before starting |
| `git` not found / commit identity unknown | `git` missing from `PATH`, or no `user.name`/`user.email` configured for the agent's commits |
| Push of a new package rejected | AUR requires a verified email to create a package base |

## 7. Safety practices

- Keep all twelve mutating tools on `ask` (including
  `aur_pkg_clone`/`aur_pkg_pull`/`aur_pkg_push`). Never move them to
  `allow` for an agent you would not trust to change your AUR account by
  itself.
- Read the confirmation prompt: the tool name and arguments are shown; a
  wrong package name or an unexpectedly broad `set_comaintainers` list is
  visible there.
- Read-only tools (`aur_search`, `aur_info`, `aur_list_repos`, `aur_help`,
  `aur_pkg_list`) make no changes and can safely be `allow`.
- `adopt`, `disown`, `restore`, `set_keywords`, and `set_comaintainers` are
  the riskiest operations; test with a package you do not care about first,
  or start with votes and flags.
- The annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`) are
  hints only — permissions in the client are what actually enforce `ask`.

## 8. What aur-mcp does not do

- No server-side commits, package deletion, force-push, tags, or other
  branches (git workflow is clone/pull/push of `master` only; see
  [section 5](#5-git-workflow)).
- No PKGBUILD editing (the agent edits files itself), building, or
  `namcap` checks.
- No web account settings: password, email, SSH keys, account deletion.
- No interactive SSH shell (AUR does not offer one).
- No confirmation dialogs of its own: that is the client's permission layer.

## 9. Troubleshooting in detail

### Connection hangs or times out

Check how the host resolves and whether a stale `Hostname` is pinned in
`~/.ssh/config`:

```sh
getent ahosts aur.archlinux.org
grep -n -A5 'aur.archlinux.org' ~/.ssh/config
```

Remove or update a stale `Hostname` line. Also check that port 22 is not
blocked on your network.

### `Host key verification failed`

No `known_hosts` entry yet. Run `ssh aur.archlinux.org help` once manually and
accept the key. Batch mode (`BatchMode=yes`) makes the server fail closed
instead of prompting.

### `Permission denied (publickey)`

The key is not available to the process running `aur-mcp`. Check which agent
the client inherits:

```sh
echo "$SSH_AUTH_SOCK"
ssh-add -l
ssh aur.archlinux.org list-repos
```

If the manual command works but tools fail, the MCP client is started in an
environment without the agent socket. Start the client from your login
session so `SSH_AUTH_SOCK` is present.

### AUR says the email is not verified

Verify it on the AUR website. Read-only commands still work; mutations are
rejected until the address is verified.

### All mutating calls run without a prompt

The `permissions` entries are missing or the prefix does not match the server
name. The action name is built as `<server-name>_<tool-name>`, e.g.
`aur-mcp_aur_vote`. Read-only tools never prompt by design.

### Agent cannot see `aur_*` tools

Verify the `command` array contains the absolute binary path and that you
started a new session after editing the configuration.

### Git workflow errors

- `--root must be an absolute path` — pass an absolute `--root` (e.g.
  `/home/you/aur-pkgs`) or omit the flag for the default `~/aur-pkgs`.
- `git` not installed — install it; the server resolves `git` via `PATH`.
- `origin remote mismatch` — `origin` in the working copy was changed or a
  path is a symlink. The server refuses pull/push; restore `origin` to
  `ssh://aur@aur.archlinux.org/<pkgbase>.git` or re-clone.
- Pull not fast-forward — resolve the divergence manually with your own git
  (merge/rebase), then push; the server only does `--ff-only`.
- Commit fails (`Committer identity unknown`) — configure
  `user.name`/`user.email` for git before committing.
- Push of a new package rejected — AUR requires a verified email; verify it
  on the AUR website.

### RPC errors

The RPC API is rate limited (4000 requests per day per IP) and requires a
`User-Agent` (the server sends `aur-mcp/<version>`). Search keywords must be
at least two characters; `aur_info` accepts at most 100 names per call.

## 10. FAQ

**Does the server read my private key or store secrets?** No. It invokes
`ssh`, which uses your `ssh-agent` and `known_hosts`.

**Does anything go to third parties?** Only to `aur.archlinux.org`: SSH
commands and HTTPS requests to its RPC v5 endpoint.

**Why does a successful command return `ok`?** AUR's mutation commands print
nothing on success and the server turns empty output into `ok` so the agent
gets an explicit confirmation.

**Why does `ssh aur.archlinux.org` say the interactive shell is disabled?**
AUR does not offer interactive SSH; it only accepts individual commands. This
is expected.

**Can I use another MCP client?** Yes — any stdio MCP client can launch the
binary as a subprocess. Set the equivalent of `allow` for the five read-only
tools (including `aur_pkg_list`) and `ask` for the twelve mutating tools in
that client's permission system; naming and syntax differ between clients.

**How do I update?** Run
`go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest` again and restart
the client.
