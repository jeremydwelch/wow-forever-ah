// Command probe answers questions about the auction houses and the game's data by
// hand, straight from Blizzard's API or from saved payloads.
//
// Usage:
//
//	probe find       show one item's listings in every house, to identify your own house
//	probe reagents   list every recipe reagent and check the vendor item list against the API
//	probe lifetimes  measure how long listings last, from saved payload files (no API calls)
//
// Credentials come from BLIZZARD_CLIENT_ID / BLIZZARD_CLIENT_SECRET in the
// environment or in .env (see .env.example).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/jeremydwelch/wow-forever-ah/internal/blizzard"
	"github.com/jeremydwelch/wow-forever-ah/internal/config"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "find":
		err = runFind(ctx, args)
	case "reagents":
		err = runReagents(ctx, args)
	case "lifetimes":
		err = runLifetimes(ctx, args)
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "probe: unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage: probe <command> [flags]

Commands:
  find       show one item's listings in every house, to identify your own house
  reagents   list every recipe reagent and check the vendor item list against the API
  lifetimes  measure how long listings last, from saved payload files (no API calls)

Run "probe <command> -h" for flags.
`)
}

// common holds flags shared by every subcommand.
type common struct {
	envFile  string
	outDir   string
	rulesets string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.StringVar(&c.envFile, "env", ".env", "file to load credentials from (real env vars take precedence)")
	fs.StringVar(&c.outDir, "out", filepath.Join("data", "probe"), "directory for reports")
	fs.StringVar(&c.rulesets, "rulesets", "", "comma-separated ruleset IDs (default: all from the ruleset index)")
}

func (c *common) client() (*blizzard.Client, error) {
	warn, err := config.LoadDotEnv(c.envFile)
	if warn != "" {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	if err != nil {
		return nil, err
	}
	cfg, err := config.BlizzardFromEnv()
	if err != nil {
		return nil, err
	}
	return blizzard.New(cfg.Region, cfg.ClientID, cfg.ClientSecret)
}

func (c *common) rulesetIDs() ([]int64, error) {
	return parseIDs(c.rulesets)
}

func parseIDs(s string) ([]int64, error) {
	var out []int64
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("bad ID %q", p)
		}
		out = append(out, id)
	}
	return out, nil
}

// writeJSON writes v as indented JSON, creating parent directories.
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
