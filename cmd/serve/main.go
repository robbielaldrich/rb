// Command serve is the web app: the collection and the decks, for reading and
// changing from a phone over Tailscale. Everything it shows is read from the
// GitHub repository, and every change made in it is committed back there.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"rb/server"
	"rb/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func run(args []string) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("failed to find the config directory: %w", err)
	}

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	var opts server.Options
	fs.StringVar(&opts.Addr, "addr", "127.0.0.1:8080", "address to listen on; there is no login, so anything wider lets the whole network make changes")
	fs.StringVar(&opts.Repo, "repo", "robbielaldrich/rb", "GitHub repository holding the collection, as owner/name")
	fs.StringVar(&opts.Branch, "branch", "main", "branch to read from and commit to")
	fs.DurationVar(&opts.SaveAfter, "save-after", 15*time.Second, "how long changes have to pause before they are committed")
	fs.DurationVar(&opts.Refresh, "refresh", 2*time.Minute, "how often to look for changes made elsewhere")
	tokenFile := fs.String("token-file", filepath.Join(config, "rb", "github-token"), "file holding a GitHub token that can write the repository's contents")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}

	token, err := os.ReadFile(*tokenFile)
	if err != nil {
		return fmt.Errorf("failed to read the GitHub token: %w", err)
	}
	opts.Token = strings.TrimSpace(string(token))

	if opts.Pages, err = web.Dist(); err != nil {
		return fmt.Errorf("failed to open the built pages: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return server.Run(ctx, opts)
}
