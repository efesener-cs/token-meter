package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: token-meter [--codex-home DIR]")
		flag.PrintDefaults()
	}
	root := flag.String("codex-home", os.Getenv("CODEX_HOME"), "Codex data directory (default: ~/.codex)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			exitError(err)
		}
		*root = filepath.Join(home, ".codex")
	}
	report, err := summarize(*root, time.Now())
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(report)
	}
	if err != nil {
		exitError(err)
	}
}

func exitError(err error) {
	fmt.Fprintln(os.Stderr, "token-meter:", err)
	os.Exit(1)
}
