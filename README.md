# aur-mcp

A local stdio MCP server that gives an AI agent access to your AUR account:
maintainer commands over SSH (`aur.archlinux.org`) and package search and
info via the read-only AUR RPC v5 API.

The server runs on your machine and uses the SSH key already loaded in your
`ssh-agent`. It stores no credentials and never reads private key files.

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
results back to the MCP client.

## Install

```sh
go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest
```

or build from a checkout:

```sh
go build -o aur-mcp ./cmd/aur-mcp
```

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
`usernames` where applicable). `aur_search` takes `keyword` and an optional
`by` field (defaults to `name-desc`); `aur_info` takes a list of package
`names`.

## Client configuration

The server itself does not prompt for confirmation — confirmation policy is
enforced by the MCP client. The example below configures OpenCode so that
read-only tools run automatically and every mutating tool requires
confirmation.

In your OpenCode configuration (`opencode.json`):

```json
{
  "mcp": {
    "servers": {
      "aur-mcp": {
        "type": "local",
        "command": ["/path/to/aur-mcp"]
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

Replace `/path/to/aur-mcp` with the location of the installed binary (for
example, `$HOME/go/bin/aur-mcp` after `go install`).

The `aur-mcp_aur_vote`-style `action` names are how OpenCode addresses MCP
tools: it prefixes each tool name with the server name (`"aur-mcp"` in the
`mcp.servers` section above) and an underscore. If you register the server
under a different name in OpenCode, use that name as the prefix instead.
Other clients may name or scope MCP tool permissions differently.

Other MCP clients use their own configuration format; apply the same rule:
`allow` for the four read-only tools, `ask` for the nine mutating ones.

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

## Development

```sh
go test -race ./...
go vet ./...
gopls check $(git ls-files '*.go')
```

CI additionally runs `gofmt`, `staticcheck`, and `govulncheck`. To scan
locally for committed secrets:

```sh
gitleaks dir . --redact --exit-code 1
```

## License

MIT — see [LICENSE](LICENSE).
