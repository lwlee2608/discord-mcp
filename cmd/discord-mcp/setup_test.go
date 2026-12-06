package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupParseRegistration(t *testing.T) {
	out := `discord:
  Scope: Local config (private to you in this project)
  Status: ✔ Connected
  Type: stdio
  Command: /old/bin/discord-mcp
  Args:

To remove this server, run: claude mcp remove discord -s local
`
	reg := parseRegistration(out)
	if reg.command != "/old/bin/discord-mcp" || reg.userScope || reg.remove != "claude mcp remove discord -s local" {
		t.Fatalf("reg = %+v", reg)
	}

	reg = parseRegistration("discord:\n  Scope: User config (available in all your projects)\n  Command: discord-mcp\n")
	if !reg.userScope || reg.command != "discord-mcp" || reg.remove != "claude mcp remove discord" {
		t.Fatalf("reg = %+v", reg)
	}
}

func TestSetupSameBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "discord-mcp")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	for cmd, want := range map[string]bool{
		bin:                     true,
		link:                    true,
		"discord-mcp":          true,
		"/old/bin/discord-mcp": false,
		"":                      false,
	} {
		if got := sameBinary(cmd, bin); got != want {
			t.Errorf("sameBinary(%q) = %v", cmd, got)
		}
	}
}
