# Architecture

`ai-tresor-mcp` is a small stdio MCP server written in Go with no dependencies
outside the standard library. It never holds a secret. Its only job is to turn
tool calls into approval requests for the AI Tresor desktop app and to hand the
app's decision back to the agent.

## Components

```mermaid
flowchart LR
    subgraph client["MCP client (Claude, Cursor, Codex, VS Code, ChatGPT desktop)"]
        agent["Agent"]
    end
    subgraph bridge["ai-tresor-mcp (this repository)"]
        server["internal/server<br/>8 tools, stdio JSON-RPC"]
        queue["internal/bridge<br/>request queue + sealing"]
    end
    subgraph app["AI Tresor desktop app (proprietary)"]
        card["Approval card"]
        vault["Encrypted vault"]
        api["Local endpoint<br/>127.0.0.1 + token"]
        log["Audit log"]
    end
    human(["You"])
    target["Target service<br/>(API, WordPress, …)"]

    agent -- "stdio" --> server
    server --> queue
    queue -- "request file 0600" --> card
    card --> human
    human -- "approve / read only / deny" --> card
    card -- "decision, sealed value" --> queue
    server -- "HTTP action + token" --> api
    api -- "inserts secret" --> target
    vault --> api
    card --> log
```

## Flow of an HTTP action

```mermaid
sequenceDiagram
    participant A as Agent
    participant B as ai-tresor-mcp
    participant Q as Request folder
    participant T as AI Tresor app
    participant H as You
    participant S as Target service

    A->>B: zugang_anfragen(entry, purpose)
    B->>Q: write request (status "offen")
    T->>Q: read request
    T->>H: approval card (tool, credential, purpose, risk light)
    H->>T: Approve once
    T->>Q: status "erlaubt" + grant
    B->>Q: poll (1 s, max. 300 s)
    B-->>A: grant_id
    A->>B: handlung_ausfuehren(grant_id, method, url, body)
    B->>T: POST 127.0.0.1:<port> with local token
    T->>T: check target + path, read-only, lifetime
    T->>S: request with secret inserted, no redirects
    S-->>T: response
    T-->>B: response, max. 256 KB, marked as data
    B-->>A: response (never the secret)
```

## Flow of a command, 2FA code or attachment

For `befehl_mit_zugang`, `zwei_faktor_code` and `anhang_anfragen` the bridge
needs a value locally. It never travels in plain text:

1. The waiting bridge process creates a one-time X25519 key pair and puts the
   public key into the request.
2. After approval the app seals the value for that key (SHA-256 key derivation,
   AES-256-GCM, request ID as additional data) and writes it into the request.
3. Only the waiting process can open it. A sealed value cannot be moved to
   another request.
4. For commands, the bridge starts exactly the command shown on the card
   (max. runtime 10 minutes), passes the secret to it and redacts the exact
   value from the output before the agent sees it.
5. Attachments are written as a private copy that is deleted after 15 minutes.

## Files

| Path | Content |
|---|---|
| `<config dir>/ki-tresor/bridge/` | Request files, one JSON per request, folder 0700, files 0600 |
| `<config dir>/ki-tresor/localapi.json` | Port and token of the app's local endpoint, rewritten on every app start |

`<config dir>` is `~/Library/Application Support` on macOS and `%AppData%` on Windows.

## Code map

| Package | Responsibility |
|---|---|
| `cmd/ai-tresor-mcp` | Entry point, `--version` |
| `internal/server` | MCP protocol, tool definitions and annotations, timeouts, calls to the local endpoint |
| `internal/bridge` | Request queue (atomic writes, ID validation, polling) and sealing |
| `internal/desktopfake` | Plays the desktop app in tests |

See [THREAT_MODEL.md](THREAT_MODEL.md) for what this design defends against and what it does not.
