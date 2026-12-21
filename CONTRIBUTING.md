# Contributing

Thanks for looking. This bridge is small on purpose, and changes are judged
mainly by one question: does the agent still never see a secret?

## Before you start

- **Security issues:** do not open an issue. Follow [SECURITY.md](SECURITY.md).
- **Bugs and ideas:** open an issue with the templates, so we agree on the change before you write code.
- **Scope:** the vault, encryption and approval UI are in the proprietary desktop app and not in this repository. Changes there cannot be made through pull requests here.

## Development

```bash
go vet ./...
go test -race ./...
go build ./cmd/ai-tresor-mcp
```

- Go stable, no dependencies outside the standard library. Please keep it that way.
- `internal/desktopfake` plays the desktop app in tests. New behaviour needs a test against it.
- CI runs on macOS, Windows and Linux.

## Rules for changes

1. No code path may return a secret value to the agent.
2. Tool names and response fields stay compatible with `ki-tresor mcp` (German names). Add, do not rename.
3. No new network connections besides the app's local endpoint. No telemetry.
4. Files the bridge writes stay 0600, folders 0700, written atomically.
5. Update `CHANGELOG.md` and, if behaviour changes, `docs/ARCHITECTURE.md` or `docs/THREAT_MODEL.md`.

## Pull requests

Small and focused. Describe what changes for the user and how you tested it.
By contributing you agree that your contribution is licensed under Apache-2.0.
