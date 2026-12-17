// ai-tresor-mcp: the open MCP bridge of AI Tresor.
//
// Lets MCP clients (Claude, Cursor, Codex, ChatGPT desktop …) request access
// to credentials stored in the AI Tresor desktop app. A human approves every
// request in the app; the agent never sees a password, API key or 2FA seed.
//
// Usage: ai-tresor-mcp            run the MCP server on stdio
//
//	ai-tresor-mcp --version  print the version
//	ai-tresor-mcp --help     print this help
package main

import (
	"fmt"
	"os"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/server"
)

// version is set at release time with -ldflags "-X main.version=…".
var version = "dev"

const help = `ai-tresor-mcp: MCP bridge for the AI Tresor desktop app

Usage:
  ai-tresor-mcp             Run the MCP server on stdio (started by your MCP client)
  ai-tresor-mcp --version   Print the version
  ai-tresor-mcp --help      Print this help

Requires the AI Tresor desktop app (https://ai-tresor.com), running and unlocked.
Every credential request needs a human approval in the app; the agent never
sees a password, API key or 2FA seed.
`

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Println(version)
			return
		case "--help", "-h", "help":
			fmt.Print(help)
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown argument %q\n\n%s", os.Args[1], help)
			os.Exit(2)
		}
	}
	s, err := server.New(version)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ai-tresor-mcp:", err)
		os.Exit(1)
	}
	if err := s.Serve(os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "ai-tresor-mcp:", err)
		os.Exit(1)
	}
}
