package main

import (
	"fmt"
	"os"
)

var AppVersion = "dev"

const usage = `Usage:
  discord-mcp                          run the MCP server on stdio
`

func main() {
	initLogger(os.Getenv("LOG_LEVEL"))
	fmt.Fprint(os.Stderr, usage)
	os.Exit(2)
}
