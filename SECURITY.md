# Security

## Reporting a vulnerability

Please do not open a public issue. Write to **kontakt@ai-tresor.com** with the
subject "Security: ai-tresor-mcp" and describe the problem and how to reproduce
it. You will get an answer within five working days.

## What this bridge protects against

- **The agent never receives a secret** through this server. `handlung_ausfuehren`
  only returns the target's response; `befehl_mit_zugang` returns command output
  with the secret redacted; `zwei_faktor_code` returns a short-lived code, never
  the seed.
- **Every use needs a human decision** on a card in the desktop app that shows
  credential, purpose, requesting tool and, for commands, the full command line.
- **Sealed hand-over.** Values for commands, 2FA codes and attachments are
  encrypted by the app for a one-time X25519 key of the waiting bridge process
  (SHA-256 key derivation, AES-256-GCM, request ID as additional data). Other
  programs reading the request folder only see ciphertext; a sealed value cannot
  be moved to another request.
- **Request files** are written atomically with permissions 0600 into a folder
  with 0700; request IDs are checked against `^[0-9a-f]{1,32}$` so they cannot
  point to other files.
- **Third-party content** (HTTP responses, attachments) is marked as data, not
  instructions, to reduce prompt injection through target services.

## What it does not protect against

- **Malware running as your user.** It can read the same request folder and
  local token as the bridge. The approval card is the security boundary: approve
  only what you recognise.
- **A command you approve.** `befehl_mit_zugang` hands the secret to the command
  you see on the card. A command that sends the secret elsewhere will do so.
  Redaction only covers the exact secret value in the output.
- **The desktop app itself.** Vault encryption, storage and the approval logic
  live in the proprietary AI Tresor app and are not part of this repository.
