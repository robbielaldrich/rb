package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// The files the site is made from, by their path in the repository.
const (
	cardsPath       = "cards/cards.json"
	setsPath        = "cards/sets.json"
	collectionPath  = "collection/collection.json"
	decksPath       = "decks/decks.json"
	rulingsPath     = "rules/rulings.json"
	rulingCardsPath = "rules/ruling-cards.json"
)

var paths = []string{cardsPath, setsPath, collectionPath, decksPath, rulingsPath, rulingCardsPath}

// maxAttempts bounds how often one save is remade on top of a file that keeps
// changing underneath it.
const maxAttempts = 3

// change is one edit to a file, kept as the edit rather than as the file it
// leaves, so that it can be made again on top of a version of the file that
// something else has changed in the meantime.
type change struct {
	apply func(data []byte) ([]byte, error)
	// card and delta describe a change in how many copies of a card are held,
	// so that a run of taps on one card is reported as one sum.
	card  string
	delta int
	// note describes any other change.
	note string
}

// doc is one file: what GitHub holds, and the edits not yet committed to it.
type doc struct {
	base    remoteFile
	pending []change
	// view is base with the pending edits made, which is what the site shows.
	view []byte
}

// store keeps the site's files in memory and commits edits to them back to
// GitHub, a batch at a time.
type store struct {
	gh *github
	// saveAfter is how long the edits have to pause before they are committed,
	// so that entering a stack of cards makes one commit rather than thirty.
	saveAfter time.Duration
	refresh   time.Duration
	retry     time.Duration

	// syncing is held across a whole exchange with GitHub, so that a refresh
	// can't put back a version of a file older than one just committed.
	syncing sync.Mutex

	mu        sync.Mutex
	docs      map[string]*doc
	saving    bool
	savedAt   time.Time
	unchanged bool
	lastErr   error
	edited    chan struct{}
}

func newStore(gh *github, saveAfter, refresh time.Duration) *store {
	return &store{
		gh:        gh,
		saveAfter: saveAfter,
		refresh:   refresh,
		retry:     time.Minute,
		docs:      map[string]*doc{},
		edited:    make(chan struct{}, 1),
	}
}

// load reads every file for the first time.
func (s *store) load(ctx context.Context) error {
	for _, path := range paths {
		f, err := s.gh.get(ctx, path, "")
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.docs[path] = &doc{base: f, view: f.data}
		s.mu.Unlock()
	}
	return nil
}

// view is the contents of a file with every edit made to it, committed or not.
func (s *store) view(path string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.docs[path].view
}

// edit makes a change to a file and queues it to be committed. A change that
// can't be made is refused here and never queued.
func (s *store) edit(path string, c change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.docs[path]
	view, err := c.apply(d.view)
	if err != nil {
		return err
	}
	d.view = view
	d.pending = append(d.pending, c)
	select {
	case s.edited <- struct{}{}:
	default:
	}
	return nil
}

// status is how the site stands with GitHub, for the page to show.
type status struct {
	Pending int        `json:"pending"`
	Saving  bool       `json:"saving"`
	SavedAt *time.Time `json:"saved_at"`
	// Unchanged says the last edits undid one another, so that there was
	// nothing to commit.
	Unchanged bool   `json:"unchanged"`
	Error     string `json:"error"`
}

func (s *store) status() status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := status{Saving: s.saving, Unchanged: s.unchanged}
	for _, d := range s.docs {
		st.Pending += len(d.pending)
	}
	if !s.savedAt.IsZero() {
		at := s.savedAt
		st.SavedAt = &at
	}
	if s.lastErr != nil {
		st.Error = s.lastErr.Error()
	}
	return st
}

// run commits edits as they settle and picks up changes made elsewhere, until
// ctx is done. It then commits whatever is still waiting, so that restarting
// the server loses nothing.
func (s *store) run(ctx context.Context) {
	save := time.NewTimer(s.saveAfter)
	save.Stop()
	refresh := time.NewTicker(s.refresh)
	defer refresh.Stop()

	for {
		select {
		case <-s.edited:
			save.Reset(s.saveAfter)
		case <-save.C:
			if err := s.save(ctx); err != nil {
				log.Printf("save: %v; trying again in %v", err, s.retry)
				save.Reset(s.retry)
			}
		case <-refresh.C:
			if err := s.pull(ctx); err != nil {
				log.Printf("refresh: %v", err)
			}
		case <-ctx.Done():
			last, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := s.save(last); err != nil {
				log.Printf("save on the way out: %v", err)
			}
			return
		}
	}
}

// pull reads every file that has changed on GitHub since it was last read,
// and makes the edits still waiting on top of the new version.
func (s *store) pull(ctx context.Context) error {
	s.syncing.Lock()
	defer s.syncing.Unlock()
	var errs []error
	for _, path := range paths {
		if err := s.reload(ctx, path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// reload reads one file if it has changed. The caller holds syncing.
func (s *store) reload(ctx context.Context, path string) error {
	s.mu.Lock()
	etag := s.docs[path].base.etag
	s.mu.Unlock()

	f, err := s.gh.get(ctx, path, etag)
	if errors.Is(err, errNotModified) {
		return nil
	} else if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.docs[path]
	view, err := replay(f.data, d.pending)
	if err != nil {
		return fmt.Errorf("failed to make the waiting edits on the new %s: %w", path, err)
	}
	d.base, d.view = f, view
	return nil
}

// save commits every file with edits waiting.
func (s *store) save(ctx context.Context) error {
	s.syncing.Lock()
	defer s.syncing.Unlock()

	s.setSaving(true)
	defer s.setSaving(false)

	var errs []error
	saved := false
	for _, path := range paths {
		committed, err := s.saveDoc(ctx, path)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to save %s: %w", path, err))
		}
		saved = saved || committed
	}
	err := errors.Join(errs...)
	s.mu.Lock()
	s.lastErr = err
	s.unchanged = !saved
	if saved {
		s.savedAt = time.Now()
	}
	s.mu.Unlock()
	return err
}

func (s *store) setSaving(on bool) {
	s.mu.Lock()
	s.saving = on
	s.mu.Unlock()
}

// saveDoc commits the edits waiting on one file, and reports whether they came
// to anything to commit.
func (s *store) saveDoc(ctx context.Context, path string) (committed bool, err error) {
	for range maxAttempts {
		// Edits can go on arriving while the commit is being made, so what is
		// committed is the ones waiting now, and only those are crossed off.
		s.mu.Lock()
		d := s.docs[path]
		base, batch := d.base, d.pending[:len(d.pending):len(d.pending)]
		s.mu.Unlock()
		if len(batch) == 0 {
			return false, nil
		}

		data, err := replay(base.data, batch)
		if err != nil {
			return false, err
		}

		next := base
		// A card added and taken away again leaves nothing to commit.
		if message := describe(batch); message != "" && !bytes.Equal(data, base.data) {
			sha, err := s.gh.put(ctx, path, data, base.sha, message)
			if errors.Is(err, errConflict) {
				if err := s.reload(ctx, path); err != nil {
					return false, err
				}
				continue
			} else if err != nil {
				return false, err
			}
			log.Printf("committed %s: %s", path, strings.SplitN(message, "\n", 2)[0])
			next, committed = remoteFile{data: data, sha: sha}, true
		}

		s.mu.Lock()
		defer s.mu.Unlock()
		d.base = next
		d.pending = d.pending[len(batch):]
		d.view, err = replay(d.base.data, d.pending)
		return committed, err
	}
	return false, errConflict
}

// replay makes a run of changes to a file, in order.
func replay(data []byte, cs []change) ([]byte, error) {
	for _, c := range cs {
		var err error
		if data, err = c.apply(data); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// maxSubject is roughly where git's own tools start cutting a subject short.
const maxSubject = 72

// describe writes the commit message for a batch of changes, or "" if they
// come to nothing. A run of taps on one card is reported as the sum of them.
func describe(cs []change) string {
	net := map[string]int{}
	for _, c := range cs {
		net[c.card] += c.delta
	}

	var lines []string
	seen := map[string]bool{}
	for _, c := range cs {
		switch {
		case c.note != "":
			lines = append(lines, c.note)
		case !seen[c.card]:
			seen[c.card] = true
			if n := net[c.card]; n != 0 {
				lines = append(lines, fmt.Sprintf("%+d %s", n, c.card))
			}
		}
	}

	switch len(lines) {
	case 0:
		return ""
	case 1:
		return "Web: " + lines[0]
	}
	subject := "Web: " + strings.Join(lines, ", ")
	if len(subject) <= maxSubject {
		return subject
	}
	return fmt.Sprintf("Web: %d changes\n\n%s", len(lines), strings.Join(lines, "\n"))
}
