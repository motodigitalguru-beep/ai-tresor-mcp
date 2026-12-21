# Roadmap

This is a plan, not a promise. No dates. The order may change based on what
users report. Things that touch the vault or the approval logic are built in the
desktop app, not in this repository.

## Bridge (this repository)

- **Signed and notarized macOS binary.** The desktop app already is; the bridge binary is not yet.
- **English tool aliases.** Tool names are German for compatibility with `ki-tresor mcp`. English aliases would make prompts easier to write without breaking existing setups.
- **More client setup guides** as MCP clients add local stdio support.
- **Listing in MCP directories** with accurate, verifiable descriptions.

## Desktop app (for context)

- External security audit.
- Windows code signing.
- Guided first run with a demo vault of synthetic credentials, so you can try the approval flow without entering real secrets.

## Not planned

- A cloud relay or hosted version. The design depends on everything staying on your computer.
- Telemetry in the bridge.

Ideas and requests: open a [feature request](https://github.com/motodigitalguru-beep/ai-tresor-mcp/issues/new?template=feature_request.yml).
