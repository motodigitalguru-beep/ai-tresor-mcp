# AI Tresor – MCP-Brücke

[![ai-tresor-mcp MCP server](https://glama.ai/mcp/servers/motodigitalguru-beep/ai-tresor-mcp/badges/score.svg)](https://glama.ai/mcp/servers/motodigitalguru-beep/ai-tresor-mcp)
[![Listed on mcpservers.org](https://mcpservers.org/badge.svg)](https://mcpservers.org/servers/motodigitalguru-beep/ai-tresor-mcp)

**Verhindert, dass KI-Agenten API-Schlüssel und SSH-Passwörter ausplaudern.**

Zugänge für KI-Agenten mit Freigabe durch den Menschen. Der Agent sieht nie ein Passwort.

[English](README.md) · [Website](https://ai-tresor.com) · [Sicherheit](SECURITY.md) · [Bedrohungsmodell (EN)](docs/THREAT_MODEL.md) · [Architektur (EN)](docs/ARCHITECTURE.md) · [Roadmap (EN)](ROADMAP.md) · [Demo-Video](https://youtu.be/wsrAK5Z9c_M)

<p align="center"><img src="assets/approval-card-demo.png" width="620" alt="Freigabe-Karte in AI Tresor: Claude Code fragt den Zugang Demo Payment API an, um die letzten 3 Bestellungen abzurufen. Knöpfe: Approve once, Deny."></p>
<p align="center"><sub>Die Freigabe-Karte in der AI-Tresor-App (eingebaute Demo, erfundener Zugang, englische Oberfläche).</sub></p>

`ai-tresor-mcp` ist der quelloffene MCP-Server, der KI-Programme wie Claude,
Cursor, Codex, ChatGPT Desktop und VS Code mit der Desktop-App
[AI Tresor](https://ai-tresor.com) auf Ihrem Rechner verbindet.

Braucht eine Aufgabe einen Login, einen API-Schlüssel, einen 2FA-Code oder eine
Datei aus dem Tresor, fragt der Agent mit einem konkreten Zweck danach. In der
AI-Tresor-App erscheint eine Karte. Erst nach Ihrem Klick geht es weiter, und
auch dann bekommt der Agent nur das **Ergebnis**, nicht das Geheimnis:

- HTTP-Handlungen: Die App setzt das Geheimnis selbst in die Anfrage ein und gibt die Antwort zurück.
- Befehle auf dem Rechner (FTP, SSH, Skripte, Kommandozeilen): Das Geheimnis geht verschlüsselt an genau diesen einen Befehl, die Ausgabe kommt mit geschwärztem Geheimnis zurück.
- 2FA: Der Agent bekommt den aktuellen Code, nie den 2FA-Schlüssel.
- Anhänge: eine private Kopie, die nach 15 Minuten gelöscht wird.

Jede Anfrage landet im Protokoll der App.

> **Voraussetzung:** die Desktop-App AI Tresor (macOS, Windows), installiert,
> gestartet und entsperrt. Dieses Repository enthält nur die Brücke. Die App
> selbst (Tresor, Verschlüsselung, Freigabe-Oberfläche) ist nicht quelloffen.

## So funktioniert es

```
 MCP-Programm ──stdio──▶ ai-tresor-mcp ──Anfrage-Datei──▶ AI-Tresor-App ──▶ Karte ──▶ Sie
 (Claude, Cursor…)            │        ◀─Entscheidung / versiegelter Wert─┘
                              └──HTTP 127.0.0.1 + Token──▶ App setzt Geheimnis ein ──▶ Zieldienst
```

- Anfragen sind kleine JSON-Dateien in `<Konfig-Ordner>/ki-tresor/bridge/`, nur für Ihr Benutzerkonto lesbar.
- Werte für einen Befehl, 2FA-Codes und Anhänge versiegelt die App für einen einmaligen X25519-Schlüssel des wartenden Brücken-Prozesses (AES-256-GCM, an die Anfrage gebunden). Die Zwischenablage wird nicht benutzt.
- HTTP-Handlungen gehen an den lokalen Endpunkt der App auf `127.0.0.1`. Port und Token stehen in `<Konfig-Ordner>/ki-tresor/localapi.json`; die App erneuert beides bei jedem Start.
- Die Brücke baut außer zu diesem lokalen Endpunkt keine Netzverbindungen auf. Keine Telemetrie.

`<Konfig-Ordner>` ist unter macOS `~/Library/Application Support`, unter Windows `%AppData%`.

## Werkzeuge

| Werkzeug | Was es tut | Freigabe nötig |
|---|---|---|
| `zugaenge_auflisten` | Listet Zugänge (Kennung, Projekt, Typ, Name), nie Werte | nein |
| `zugang_anfragen` | Fragt mit Zweck an, liefert nach Freigabe eine `grant_id` | ja |
| `anfrage_status` | Prüft, ob eine Anfrage entschieden ist | nein |
| `offene_anfragen` | Zeigt offene Anfragen | nein |
| `handlung_ausfuehren` | Führt eine freigegebene HTTP-Anfrage aus, die App setzt das Geheimnis ein | nutzt die Freigabe |
| `befehl_mit_zugang` | Führt einen Befehl aus, der das Geheimnis bekommt; Ausgabe geschwärzt | ja |
| `zwei_faktor_code` | Liefert den aktuellen 2FA-Code, nie den Schlüssel | ja |
| `anhang_anfragen` | Liefert eine private, kurzlebige Kopie eines Anhangs | ja |

Die Werkzeugnamen und Antwortfelder sind dieselben wie beim Befehl
`ki-tresor mcp` aus der App. Bestehende Einrichtungen laufen also mit beiden.

## Installation

### Weg A: Sie nutzen die AI-Tresor-App schon (empfohlen)

Die App bringt denselben Server als `ki-tresor mcp` mit. In der App
**Einstellungen → KI-Freigabe → „KI-Freigabe einrichten“** wählen. Das legt die
Kommandozeile unter `~/.ai-tresor/bin/` ab und trägt den Server in Claude
Desktop, Claude Code und Cursor ein. Danach diese Programme neu starten.

### Weg B: MCP-Bundle für Claude Desktop

`ai-tresor-mcp-<Version>.mcpb` unter
[Releases](https://github.com/motodigitalguru-beep/ai-tresor-mcp/releases)
herunterladen und öffnen oder in Claude Desktop → Einstellungen → Erweiterungen ziehen.

### Weg C: einzelnes Programm

Das Archiv für Ihr System unter
[Releases](https://github.com/motodigitalguru-beep/ai-tresor-mcp/releases)
herunterladen, mit `checksums.txt` prüfen und `ai-tresor-mcp` in einen Ordner
im `PATH` legen (z. B. `~/.ai-tresor/bin/`). Oder selbst bauen (Go 1.22+):

```bash
go install github.com/motodigitalguru-beep/ai-tresor-mcp/cmd/ai-tresor-mcp@latest
```

Prüfen: `ai-tresor-mcp --version`

## Einrichtung in den Programmen

Die Beispiele nutzen `ai-tresor-mcp` aus dem `PATH`. Desktop-Programme sehen den
`PATH` der Shell oft nicht; dann den vollen Pfad eintragen, z. B.
`/Users/<Name>/.ai-tresor/bin/ai-tresor-mcp` oder
`C:\Users\<Name>\.ai-tresor\bin\ai-tresor-mcp.exe`.
Wer den Server aus der App nimmt, trägt als Befehl `~/.ai-tresor/bin/ki-tresor`
und als Argument `mcp` ein.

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

**Cursor** (`~/.cursor/mcp.json`) oder
[in Cursor hinzufügen](cursor://anysphere.cursor-deeplink/mcp/install?name=ai-tresor&config=eyJjb21tYW5kIjoiYWktdHJlc29yLW1jcCJ9):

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

**ChatGPT Desktop:** Einstellungen → Connectors → *Add local MCP server*,
Befehl `ai-tresor-mcp`.

### Prüfen

Fragen Sie den Agenten: *„Welche Freigabe-Anfragen sind im AI Tresor offen?“* Er
sollte `offene_anfragen` aufrufen. Danach: *„Liste meine Zugänge im AI Tresor.“*
Läuft die App nicht, kommt `app_nicht_erreichbar` zurück: App starten und entsperren.

## Regeln für Agenten

1. Nie im Chat nach Zugangsdaten fragen und nie welche entgegennehmen.
2. Immer einen konkreten Zweck angeben. Daran entscheidet der Mensch.
3. Zugänge einzeln und erst bei Bedarf anfragen.
4. Ein Geheimnis nie ausgeben, speichern oder weitergeben.
5. Wird abgelehnt, nicht blind wiederholen, sondern den Menschen fragen.

## Entwicklung

```bash
go vet ./...
go test -race ./...
go build ./cmd/ai-tresor-mcp
```

Keine Abhängigkeiten außer der Go-Standardbibliothek. `internal/desktopfake`
spielt in den Tests die Desktop-App. Release-Dateien: `scripts/release.sh <Version>`.

## Lizenz

[Apache-2.0](LICENSE) für diese Brücke. „AI Tresor“ ist eine Marke, siehe [NOTICE](NOTICE).
Die Desktop-App AI Tresor ist nicht quelloffen.
