# vikunja-mcp

An MCP server that lets agents (Claude Code, Codex, …) use Darcy's Vikunja at
https://tasks.darcyreno.com. It has no delete tools: agents complete tasks and
archive projects instead.

Tools: `list_projects`, `create_project`, `archive_project`, `unarchive_project`,
`search_tasks`, `get_task`, `create_task`, `update_task`, `complete_task`,
`reopen_task`, `add_comment`, `list_labels`, `create_label`, `add_label`.

## Install on a Mac

```sh
GOWORK=off go install github.com/darcyreno/vikunja/vikunja-mcp@latest   # -> ~/go/bin/vikunja-mcp
# Store this machine's own Vikunja API token (Vikunja → Settings → API Tokens).
# The command prompts for it; it never goes on the command line or in a file.
security add-generic-password -s vikunja-mcp -a "$USER" -w
claude mcp add --scope user vikunja -- ~/go/bin/vikunja-mcp
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.vikunja]
command = "/Users/<you>/go/bin/vikunja-mcp"
```

Settings: `VIKUNJA_URL` (default https://tasks.darcyreno.com) and
`VIKUNJA_TOKEN` (otherwise read from the Keychain item `vikunja-mcp`).

## Token permissions

Give each machine its own token with only: projects (read all, create, update),
tasks (read all, create, update), task comments (create, read), labels (read all,
create), task labels (create). No delete permissions.

## Goaltend

Requests reach Vikunja past Goaltend sign-in through the app's open route
`BEARER /api/v1/`. Without it every call is redirected to sign-in, and the tools
report "redirected to sign-in".
