package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"
)

// Options says where the site's files are kept and how to serve them.
type Options struct {
	Addr   string
	Repo   string // owner/name
	Branch string
	Token  string
	// SaveAfter is how long edits have to pause before they are committed.
	SaveAfter time.Duration
	// Refresh is how often to look for changes made elsewhere.
	Refresh time.Duration
	Pages   fs.FS
}

// Run serves the site until ctx is done, then commits any edits still waiting.
func Run(ctx context.Context, opts Options) error {
	st := newStore(&github{
		client: &http.Client{Timeout: 30 * time.Second},
		api:    "https://api.github.com",
		repo:   opts.Repo,
		branch: opts.Branch,
		token:  opts.Token,
	}, opts.SaveAfter, opts.Refresh)
	if err := st.load(ctx); err != nil {
		return fmt.Errorf("failed to load the site's files: %w", err)
	}

	srv := &http.Server{
		Addr:              opts.Addr,
		Handler:           newHandler(st, opts.Pages),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// The store outlives the listener, so that an edit accepted in the last
	// moment is still there to be committed.
	saving, stopSaving := context.WithCancel(context.Background())
	saved := make(chan struct{})
	go func() {
		st.run(saving)
		close(saved)
	}()
	defer func() {
		stopSaving()
		<-saved
	}()

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Printf("serving %s (%s) on %s", opts.Repo, opts.Branch, opts.Addr)

	select {
	case err := <-failed:
		return fmt.Errorf("failed to serve on %s: %w", opts.Addr, err)
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(stop); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("failed to stop serving: %w", err)
	}
	return nil
}
