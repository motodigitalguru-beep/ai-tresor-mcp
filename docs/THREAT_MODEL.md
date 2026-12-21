# Threat model

This document covers the MCP bridge in this repository and its interface to the
AI Tresor desktop app. Vault encryption and the approval logic live in the
proprietary app; their parameters are documented at
[ai-tresor.com/en/security](https://ai-tresor.com/en/security).

## Assets

- **Secrets** in the vault: passwords, API keys, SSH and FTP logins, 2FA seeds, attachments.
- **The approval decision**: only a human at the unlocked app may grant a use.
- **Request metadata**: which credential was requested by which tool for what purpose.

## Trust boundaries

| Boundary | Trusted side | Untrusted side |
|---|---|---|
| Agent ↔ bridge | bridge | the agent and everything it reads (web pages, issues, files) |
| Bridge ↔ app | app (decides, holds secrets) | bridge (holds nothing, can only ask) |
| App ↔ target service | app | target responses |
| You ↔ approval card | you | the purpose text, which is written by the agent |

## Threats and mitigations

| # | Threat | Mitigation | Residual risk |
|---|---|---|---|
| T1 | Agent reads a secret and leaks it (prompt injection, careless output) | The agent never receives a secret: HTTP actions return only the response, commands return redacted output, 2FA returns a code, never the seed | A command you approve can pass the value on (see T6) |
| T2 | Agent uses a credential without consent | Every use needs an approval on the card; one approval, one action, 15 minutes; app restart voids all open grants | You approve something you did not read |
| T3 | Agent sends the credential to a foreign host | App checks each request against the credential's allowed https base URL and paths, decodes exactly once, re-checks after resolving `..`, rejects double encoding, never follows redirects | Misconfigured allowed targets that are too broad |
| T4 | Target response steers the agent | Responses capped at 256 KB and marked as data, not instructions | The agent model may still follow injected text, but holds no secret to send |
| T5 | Another local program reads a value in transit | Values for commands, 2FA and attachments are sealed for a one-time X25519 key of the waiting process (AES-256-GCM, bound to the request ID); request files 0600 in a 0700 folder | Malware running as your user (see "Out of scope") |
| T6 | An approved command exfiltrates the value | The card shows the full command before approval; commands with network tools (curl, wget, ssh) or output tools (echo, printf, env, cat) raise the risk light | By design the command receives the value |
| T7 | Request ID path traversal | IDs must match `^[0-9a-f]{1,32}$`; files written atomically | None known |
| T8 | Burst of requests to wear you down | Risk light counts requests and recent denials; emergency brake stops a tool after too many requests in a short time; read-only preselected for yellow and red | Approval fatigue remains a human factor |
| T9 | Someone calls the local endpoint directly | Bound to 127.0.0.1, requires the token from `localapi.json`, rewritten on every app start | Same-user malware can read the token |
| T10 | Supply chain of the bridge | No dependencies outside the Go standard library; CI on macOS, Windows and Linux with `go vet` and `go test -race`; releases ship SHA-256 checksums | macOS binary of the bridge is not yet signed or notarized |

## Out of scope

- **Malware running as your user** while the vault is unlocked. It can read
  memory, the request folder and the local token. No local tool fully solves
  this; the approval card remains the security boundary.
- **A compromised desktop app or operating system.**
- **Loss of the master password.** There is no recovery by design.

## Known gaps

- No external security audit yet.
- The macOS bridge binary is not signed or notarized; the desktop app is.
- The Windows desktop app is not code-signed yet.

Found something? See [SECURITY.md](../SECURITY.md). Please report privately.
