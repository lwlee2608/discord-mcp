package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lwlee2608/discord-mcp/internal/config"
	"github.com/lwlee2608/discord-mcp/internal/discord"
	"github.com/lwlee2608/discord-mcp/internal/setup"
	"github.com/lwlee2608/discord-mcp/internal/tools"
)

var AppVersion = "dev"

const usage = `Usage:
  discord-mcp                          run the MCP server on stdio
  discord-mcp setup [--no-register]    save and check the bot token, print the invite link, and register with Claude Code
  discord-mcp allow user <name or id>  allow the agent to DM a member of the bot's servers
  discord-mcp allow channel [id|#name] list the text channels in the bot's servers, or allow one
  discord-mcp status                   show the bot, the Message Content intent, and whether it can reach each allowed contact and channel
  discord-mcp --version                print the version
`

func main() {
	initLogger(os.Getenv("LOG_LEVEL"))

	args := os.Args[1:]
	switch {
	case len(args) == 0:
		serve()
	case len(args) == 1 && args[0] == "--version":
		fmt.Println(AppVersion)
	case len(args) > 0 && args[0] == "setup":
		runSetup(args[1:])
	case len(args) > 2 && args[0] == "allow" && args[1] == "user":
		run(func(ctx context.Context, dir string) error {
			return setup.AllowUser(ctx, setup.AllowOptions{ConfigDir: dir, BaseURL: discord.DefaultBaseURL, Version: AppVersion, Out: os.Stdout, Query: strings.Join(args[2:], " ")})
		})
	case len(args) > 1 && args[0] == "allow" && args[1] == "channel":
		run(func(ctx context.Context, dir string) error {
			return setup.AllowChannel(ctx, setup.AllowOptions{ConfigDir: dir, BaseURL: discord.DefaultBaseURL, Version: AppVersion, Out: os.Stdout, Query: strings.Join(args[2:], " ")})
		})
	case len(args) == 1 && args[0] == "status":
		run(func(ctx context.Context, dir string) error {
			return setup.Status(ctx, setup.StatusOptions{ConfigDir: dir, BaseURL: discord.DefaultBaseURL, Version: AppVersion, Out: os.Stdout})
		})
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

func serve() {
	slog.Info("discord-mcp", "version", AppVersion)
	dir, err := config.Dir()
	if err != nil {
		slog.Error("config dir", "error", err)
		os.Exit(1)
	}
	server := tools.NewServer(dir, discord.DefaultBaseURL, AppVersion)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(cmd func(ctx context.Context, dir string) error) {
	dir, err := config.Dir()
	if err == nil {
		err = cmd(context.Background(), dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
}
