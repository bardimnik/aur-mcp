# aur-mcp

[Русская версия](README.ru.md) · [Detailed usage scenarios](docs/USAGE.md)

A local stdio MCP server that gives an AI agent access to your AUR account:
maintainer commands over SSH (`aur.archlinux.org`) and package search and
info via the read-only AUR RPC v5 API.

The server runs on your machine and uses the SSH key already loaded in your
`ssh-agent`. It stores no credentials and never reads private key files.

```
AI agent  ──MCP (stdio)──>  aur-mcp  ──ssh──>  aur.archlinux.org (account commands)
                                     └─HTTPS─>  aur.archlinux.org/rpc/v5 (search, info)
```

The agent asks the MCP client to call a tool; the client checks its
permission rules, asks you for confirmation when required, runs `aur-mcp`,
and returns the text result to the agent.

## Requirements

Before using `aur-mcp`, set up the following:

- An SSH private key loaded in `ssh-agent` and registered as an SSH key on
  your AUR account.
- A `known_hosts` entry for `aur.archlinux.org`. Run
  `ssh aur.archlinux.org` once manually (or `ssh -o StrictHostKeyChecking=accept-new aur.archlinux.org`)
  and accept the host key. The server runs `ssh` in batch mode, so it will
  not prompt for the host key.
- Your AUR account email address verified. AUR rejects mutating commands
  until the email is verified.

Note: an interactive shell on `aur.archlinux.org` is disabled. That is
normal — account commands are run non-interactively, and the server reports
results back to the MCP client. `ssh aur.archlinux.org` printing
"Welcome to AUR, ... Interactive shell is disabled" means authentication
works.

## Install

```sh
go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest
```

The binary is installed to `$(go env GOPATH)/bin/aur-mcp` (usually
`$HOME/go/bin/aur-mcp`). Check it:

```sh
"$(go env GOPATH)/bin/aur-mcp" --version
```

or build from a checkout:

```sh
go build -o aur-mcp ./cmd/aur-mcp
```

### Verify the prerequisites

```sh
ssh-add -l                      # the AUR key is loaded in ssh-agent
ssh aur.archlinux.org help      # AUR accepts the key and lists commands
```

The second command should print the AUR command list. If it asks about the
host key, answer `yes` once.

## Configure the MCP client (OpenCode)

In your OpenCode configuration (`opencode.json`):

```json
{
  "mcp": {
    "servers": {
      "aur-mcp": {
        "type": "local",
        "command": ["/home/you/go/bin/aur-mcp"]
      }
    }
  },
  "permissions": [
    { "action": "aur-mcp_aur_list_repos", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_help", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_search", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_info", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_vote", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_unvote", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_flag", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_unflag", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_adopt", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_disown", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_restore", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_set_keywords", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_set_comaintainers", "resource": "*", "effect": "ask" }
  ]
}
```

Replace `/home/you/go/bin/aur-mcp` with the absolute path to the installed
binary (for example, `$HOME/go/bin/aur-mcp` after `go install` — write the
expanded path, not `~` or `$HOME`).

The server itself does not prompt for confirmation — confirmation policy is
enforced by the MCP client. This example configures OpenCode so that
read-only tools run automatically and every mutating tool requires
confirmation.

The `aur-mcp_aur_vote`-style `action` names are how OpenCode addresses MCP
tools: it prefixes each tool name with the server name (`"aur-mcp"` in the
`mcp.servers` section above) and an underscore. If you register the server
under a different name in OpenCode, use that name as the prefix instead.
Other clients may name or scope MCP tool permissions differently; apply the
same rule there: `allow` for the four read-only tools, `ask` for the nine
mutating ones.

After editing the configuration, start a new OpenCode session and check
that the `aur_*` tools are available.

## First run

Start with read-only requests — they run without confirmation:

- "List the AUR packages I maintain." → `aur_list_repos`
- "Search AUR for `yay` and show its version and votes." → `aur_search` / `aur_info`

Then try a mutating request to see the confirmation flow:

- "Vote for the `yay` package on AUR." → the client asks you to approve
  `aur-mcp_aur_vote` with `pkgbase: "yay"`; after approval the server runs
  `ssh aur.archlinux.org 'vote' 'yay'` and returns the result.

## How a tool call works

1. The agent decides to call one of the `aur_*` tools with JSON arguments.
2. The MCP client applies its permission rule for that tool (`allow` or
   `ask`). On `ask`, you confirm or reject the call before anything runs.
3. For account commands, `aur-mcp` validates every argument, quotes it for
   the remote shell parser, and runs a fixed `ssh` argv to
   `aur@aur.archlinux.org` (no local shell, no configurable host). For
   search/info it performs a read-only HTTPS request to the AUR RPC v5 API.
4. The result goes back to the client: for account commands, `ok` when the
   command printed nothing (normal for votes, flags, keyword updates), or
   the AUR message/warning text (for example after `adopt` or `restore`).
   A failure returns an error with the AUR stderr text.

Tool annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`) are
informational hints for the client and model; they are not access control.

## Tools

| Tool | Description | Mutating / Read-only | `readOnlyHint` | `destructiveHint` | `idempotentHint` |
|---|---|---|---|---|---|
| `aur_vote` | Vote for a package base | Mutating | false | false | false |
| `aur_unvote` | Remove your vote from a package base | Mutating | false | true | true |
| `aur_flag` | Flag a package base out-of-date with a comment of at least 3 characters | Mutating | false | false | false |
| `aur_unflag` | Clear the out-of-date flag on a package base | Mutating | false | true | true |
| `aur_adopt` | File an adoption request for an orphan package base; a package maintainer must grant it | Mutating | false | false | false |
| `aur_disown` | Remove yourself as maintainer; the first co-maintainer becomes maintainer if any | Mutating | false | true | true |
| `aur_restore` | Restore a deleted package base as an orphan | Mutating | false | true | false |
| `aur_set_keywords` | Replace the entire keyword list for a package base; empty list clears it | Mutating | false | true | true |
| `aur_set_comaintainers` | Replace the entire co-maintainer list for a package base; empty list clears it | Mutating | false | true | true |
| `aur_list_repos` | List package bases you maintain or co-maintain | Read-only | true | false | true |
| `aur_help` | Show AUR SSH command help | Read-only | true | false | true |
| `aur_search` | Search AUR packages by keyword | Read-only | true | false | true |
| `aur_info` | Get information about AUR packages | Read-only | true | false | true |

Account tools take a `pkgbase` argument (plus `comment`, `keywords`, or
`usernames` where applicable):

- `aur_flag`: `{"pkgbase": "yay", "comment": "new upstream release"}` —
  comments may contain spaces and apostrophes.
- `aur_set_keywords`: `{"pkgbase": "yay", "keywords": ["pacman", "wrapper"]}` —
  replaces the whole list; `[]` clears it.
- `aur_set_comaintainers`: `{"pkgbase": "yay", "usernames": ["alice", "bob"]}` —
  replaces the whole list; `[]` clears it.
- `aur_adopt` files an adoption request; the package maintainer still has to
  grant it on the AUR website.

RPC tools:

- `aur_search`: `{"keyword": "yay", "by": "name-desc"}` — `by` is optional
  and defaults to `name-desc`; other supported fields include `name`,
  `maintainer`, `depends`, `provides`, and `groups`.
- `aur_info`: `{"names": ["yay", "paru"]}` — 1 to 100 names per call.

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| Tool returns `ssh: connect to host ...: Connection timed out` | DNS resolves to a wrong/unreachable address or the network blocks port 22; check `getent ahosts aur.archlinux.org` and whether `~/.ssh/config` pins a stale `Hostname` for `aur.archlinux.org`. |
| `Host key verification failed` | No `known_hosts` entry for `aur.archlinux.org`; run `ssh aur.archlinux.org help` manually once and accept the key. |
| `Permission denied (publickey)` | The key is not loaded in the agent that runs `aur-mcp`, or the public key is not registered on your AUR account. Check `ssh-add -l` in the same environment. |
| `Email address is not verified` (from AUR) | Verify your account email on the AUR website; AUR rejects mutating commands until then. |
| Agent does not see `aur_*` tools | The `command` path in `opencode.json` is wrong (use an absolute path), or the session was not restarted after the config change. |
| Every mutating call runs without a prompt | The `permissions` entries are missing or use a different server-name prefix. Read-only tools never prompt by design. |
| "Interactive shell is disabled" while running `ssh aur.archlinux.org` manually | Expected: AUR has no interactive shell. It only confirms that authentication works. |
| `warning: ...` text in a successful result | Some commands (`adopt`, `restore`) print warnings to stderr while succeeding; the server returns them as part of the output. |

## Scope

Version 1 covers AUR SSH account commands and RPC search/info. Git
clone/push of package bases is planned for v2. Web account settings
(password, email, SSH keys) and package building are not included.

## Security

Account commands go only to `aur.archlinux.org` as user `aur`, using a
fixed whitelist of 11 commands with validated, POSIX-quoted arguments; no
shell is involved, and the server reads no private keys and stores no
secrets. See [SECURITY.md](SECURITY.md) for the threat model and what the
server does not guarantee.

## Updating and removing

- Update: run `go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest`
  again and restart the MCP client.
- Remove: delete the `aur-mcp` entry from `mcp.servers`, drop its
  `permissions` entries, and delete the binary.

## Development

```sh
go test -race ./...
go vet ./...
gopls check $(git ls-files '*.go')
```

CI additionally runs `gofmt`, `staticcheck`, `govulncheck`, and
`gitleaks`. To scan locally for committed secrets:

```sh
gitleaks dir . --redact --exit-code 1
```

## License

MIT — see [LICENSE](LICENSE).
