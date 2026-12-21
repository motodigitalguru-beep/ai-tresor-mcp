# AI Tresor MCP bridge

<!-- mcp-name: com.ai-tresor/mcp -->

[![ai-tresor-mcp MCP server](https://glama.ai/mcp/servers/motodigitalguru-beep/ai-tresor-mcp/badges/score.svg)](https://glama.ai/mcp/servers/motodigitalguru-beep/ai-tresor-mcp)
[![Listed on mcpservers.org](https://mcpservers.org/badge.svg)](https://mcpservers.org/servers/motodigitalguru-beep/ai-tresor-mcp)

**Prevent AI agents from leaking API keys & SSH passwords.**

Credential access for AI agents with human approval. The agent never sees a password.

[Deutsch](README.de.md) · [Website](https://ai-tresor.com/en/mcp) · [Security](SECURITY.md) · [Threat model](docs/THREAT_MODEL.md) · [Architecture](docs/ARCHITECTURE.md) · [Roadmap](ROADMAP.md) · [Video (English)](https://youtu.be/DByOOKbQxTU) · [Demo video (German)](https://youtu.be/wsrAK5Z9c_M)

<p align="center"><img src="assets/approval-card-demo.png" width="620" alt="AI Tresor approval card: Claude Code asks for the credential Demo Payment API to fetch the last 3 orders. Buttons: Approve once, Deny."></p>
<p align="center"><sub>The approval card in the AI Tresor app (built-in demo, made-up credential).</sub></p>

`ai-tresor-mcp` is the open-source MCP server that connects AI clients such as
Claude, Cursor, Codex, ChatGPT desktop and VS Code to the
[AI Tresor](https://ai-tresor.com) desktop app on your computer.

When a task needs a login, an API key, a 2FA code or a credential file, the
agent asks for it with a concrete purpose. An approval card appears in the AI
Tresor app. Only after you click does anything happen, and even then the agent
gets the **result**, not the secret:

- HTTP actions: the app inserts the secret into the request itself and returns the response.
- Local commands (FTP, SSH, scripts, CLIs): the secret goes encrypted to exactly that one command; the output comes back with the secret redacted.
- 2FA: the agent gets the current code, never the seed.
- Attachments: a private copy that is deleted after 15 minutes.

Every request ends up in the audit log of the app.

> **Requirement:** the AI Tresor desktop app (macOS, Windows), installed,
> running and unlocked. This repository contains only the bridge. The app
> itself (vault, encryption, approval UI) is proprietary and not part of it.

## How it works

```
 MCP client ──stdio──▶ ai-tresor-mcp ──request file──▶ AI Tresor app ──▶ approval card ──▶ you
 (Claude, Cursor…)          │        ◀─decision / sealed value─┘
                            └──HTTP 127.0.0.1 + token──▶ app inserts secret ──▶ target service
```

- Requests are small JSON files in `<config dir>/ki-tresor/bridge/`, readable only by your user.
- Values that must reach a local command, 2FA codes and attachments are sealed by the app for a one-time X25519 key of the waiting bridge process (AES-256-GCM, bound to the request ID). Nothing goes through the clipboard.
- HTTP actions go to the app's local endpoint on `127.0.0.1`; port and token come from `<config dir>/ki-tresor/localapi.json`, which the app rewrites on every start.
- The bridge makes no network connections of its own besides that local endpoint. No telemetry.

`<config dir>` is `~/Library/Application Support` on macOS and `%AppData%` on Windows.

## Tools

| Tool | What it does | Needs approval |
|---|---|---|
| `zugaenge_auflisten` | Lists credentials (ID, project, type, name), never values | no |
| `zugang_anfragen` | Requests access with a purpose, returns a `grant_id` once approved | yes |
| `anfrage_status` | Checks whether a request has been decided | no |
| `offene_anfragen` | Lists open requests | no |
| `handlung_ausfuehren` | Runs an approved HTTP request; the app adds the secret | uses the grant |
| `befehl_mit_zugang` | Runs a local command that receives the secret; output is redacted | yes |
| `zwei_faktor_code` | Returns the current 2FA code, never the seed | yes |
| `anhang_anfragen` | Returns a private, short-lived copy of an attachment | yes |

Tool names and response fields are German because they match the `ki-tresor mcp`
command that ships with the app; existing prompts and setups keep working.
Status values are `offen` (pending), `erlaubt` (approved), `abgelehnt` (denied),
`abgelaufen` (timed out).

## Installation

### Option A: you already use the AI Tresor app (recommended)

The app ships the same server as `ki-tresor mcp`. In the app open
**Einstellungen (Settings) → KI-Freigabe → "KI-Freigabe einrichten"**. It installs the command line
tool to `~/.ai-tresor/bin/` and registers the server in Claude Desktop, Claude
Code and Cursor. Restart those programs afterwards.

### Option B: MCP Bundle for Claude Desktop

Download `ai-tresor-mcp-<version>.mcpb` from the
[releases](https://github.com/motodigitalguru-beep/ai-tresor-mcp/releases) and
open it, or drag it into Claude Desktop → Settings → Extensions.

### Option C: standalone binary

Download the archive for your system from the
[releases](https://github.com/motodigitalguru-beep/ai-tresor-mcp/releases),
check it against `checksums.txt` and put `ai-tresor-mcp` somewhere on your
`PATH` (e.g. `~/.ai-tresor/bin/`). Or build it yourself (Go 1.22+):

```bash
go install github.com/motodigitalguru-beep/ai-tresor-mcp/cmd/ai-tresor-mcp@latest
```

Check: `ai-tresor-mcp --version`

## Client setup

The examples use `ai-tresor-mcp` from your `PATH`. Desktop apps often do not see
your shell `PATH`; then use the absolute path, e.g.
`/Users/<you>/.ai-tresor/bin/ai-tresor-mcp` or
`C:\Users\<you>\.ai-tresor\bin\ai-tresor-mcp.exe`.
If you use the server that ships with the app instead, the command is
`~/.ai-tresor/bin/ki-tresor` with the argument `mcp`.

**Claude Desktop** (`claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "ai-tresor": { "command": "ai-tresor-mcp" }
  }
}
```

**Claude Code:**

```bash
claude mcp add --scope user ai-tresor -- ai-tresor-mcp
```

**Cursor** (`~/.cursor/mcp.json`), or
[add to Cursor](cursor://anysphere.cursor-deeplink/mcp/install?name=ai-tresor&config=eyJjb21tYW5kIjoiYWktdHJlc29yLW1jcCJ9):

```json
{
  "mcpServers": {
    "ai-tresor": { "type": "stdio", "command": "ai-tresor-mcp" }
  }
}
```

**OpenAI Codex** (`~/.codex/config.toml`):

```toml
[mcp_servers.ai-tresor]
command = "ai-tresor-mcp"
```

**VS Code** (`.vscode/mcp.json`):

```json
{
  "servers": {
    "ai-tresor": { "type": "stdio", "command": "ai-tresor-mcp" }
  }
}
```

**ChatGPT desktop:** Settings → Connectors → *Add local MCP server*, command
`ai-tresor-mcp`.

### Test it

Ask your agent: *"Which approval requests are open in AI Tresor?"* It should call
`offene_anfragen`. Then: *"List my credentials in AI Tresor."* If the app is not
running, the answer is `app_nicht_erreichbar`: start and unlock the app.

## Try it on Glama

The server is listed on [Glama](https://glama.ai/mcp/servers/motodigitalguru-beep/ai-tresor-mcp).
There you can browse its tools and quality score, and inspect it with the
[MCP Inspector](https://glama.ai/mcp/inspector). Actual approvals still need
the AI Tresor desktop app on your computer.

## Rules for agents

1. Never ask for credentials in the chat, and never accept them there.
2. Always give a concrete purpose. The human decides based on it.
3. Request credentials one at a time, when needed.
4. Never print, store or forward a secret.
5. If a request is denied, do not retry blindly; ask the human.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md).

```bash
go vet ./...
go test -race ./...
go build ./cmd/ai-tresor-mcp
```

No dependencies outside the Go standard library. `internal/desktopfake` plays the
desktop app in tests. Release artifacts: `scripts/release.sh <version>`.

## License

[Apache-2.0](LICENSE) for this bridge. "AI Tresor" is a trademark; see [NOTICE](NOTICE).
The AI Tresor desktop app is proprietary.
