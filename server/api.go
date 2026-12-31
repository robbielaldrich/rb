package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"rb/cards"
	"rb/collection"
	"rb/decks"
)

// maxBody is far more than any decklist runs to.
const maxBody = 1 << 20

type api struct {
	st *store

	// The catalog takes a while to parse and hardly ever changes, so it is
	// kept, along with the version of the file it was read from.
	mu      sync.Mutex
	raw     []byte
	catalog []cards.Card
	byID    map[string]cards.Card
}

func newHandler(st *store, pages fs.FS) http.Handler {
	a := &api{st: st}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/cards", a.handle(a.getCards))
	mux.HandleFunc("GET /api/collection", a.handle(a.getCollection))
	mux.HandleFunc("POST /api/collection/{id}", a.handle(a.postCard))
	mux.HandleFunc("GET /api/decks", a.handle(a.getDecks))
	mux.HandleFunc("POST /api/decks/check", a.handle(a.checkDeck))
	mux.HandleFunc("POST /api/decks", a.handle(a.postDeck))
	mux.HandleFunc("DELETE /api/decks/{id}", a.handle(a.deleteDeck))
	mux.HandleFunc("GET /api/summary", a.handle(a.getSummary))
	mux.HandleFunc("GET /api/rulings", a.handle(a.getRulings))
	mux.HandleFunc("GET /api/status", a.handle(func(*http.Request) (any, error) { return st.status(), nil }))
	mux.Handle("GET /", servePages(pages))

	// There is no login, so without this any other site open in the same
	// browser could post changes here.
	return http.NewCrossOriginProtection().Handler(mux)
}

// httpError is an error the page's user can do something about.
type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

// handle answers with what fn returns, as JSON.
func (a *api) handle(fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		code := http.StatusOK
		out, err := fn(r)
		if err != nil {
			code = http.StatusInternalServerError
			var he httpError
			if errors.As(err, &he) {
				code = he.code
			} else {
				log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			}
			out = map[string]string{"error": err.Error()}
		}
		data, err := json.Marshal(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, r, code, data)
	}
}

func writeJSON(w http.ResponseWriter, r *http.Request, code int, data []byte) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Vary", "Accept-Encoding")
	h.Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet && code == http.StatusOK {
		// The catalog is most of what the phone downloads and is nearly always
		// the one it already has.
		tag := `W/"` + blobSHA(data) + `"`
		h.Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if len(data) > 1024 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.Write(data)
		zw.Close()
		h.Set("Content-Encoding", "gzip")
		data = buf.Bytes()
	}
	w.WriteHeader(code)
	w.Write(data)
}

func readJSON(r *http.Request, into any) error {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return httpError{http.StatusBadRequest, fmt.Sprintf("couldn't read the request: %v", err)}
	}
	return nil
}

func servePages(pages fs.FS) http.Handler {
	files := http.FileServerFS(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Built assets carry a hash of their contents in their names, so only
		// the page that names them ever goes stale.
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if r.URL.Path == "/" {
			if _, err := fs.Stat(pages, "index.html"); err != nil {
				http.Error(w, "the pages haven't been built, run `just build-web`", http.StatusNotFound)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}

func (a *api) cards() ([]cards.Card, map[string]cards.Card, error) {
	raw := a.st.view(cardsPath)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.catalog != nil && bytes.Equal(raw, a.raw) {
		return a.catalog, a.byID, nil
	}
	cs, err := cards.Parse(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse the catalog: %w", err)
	}
	byID := make(map[string]cards.Card, len(cs))
	for _, c := range cs {
		byID[c.RiftboundID] = c
	}
	a.raw, a.catalog, a.byID = raw, cs, byID
	return cs, byID, nil
}

// measure is what working out how decks stand against the collection takes.
func (a *api) measure() ([]cards.Card, map[string]int, error) {
	cs, _, err := a.cards()
	if err != nil {
		return nil, nil, err
	}
	owned, err := collection.OwnedIn(a.st.view(collectionPath))
	return cs, owned, err
}

// cardJSON is the little of a card the page shows, out of a record several
// times the size.
type cardJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Set       string   `json:"set"`
	Number    string   `json:"number"`
	Image     string   `json:"image"`
	Landscape bool     `json:"landscape,omitempty"`
	Domains   []string `json:"domains"`
	Rarity    string   `json:"rarity"`
}

func (a *api) getCards(*http.Request) (any, error) {
	cs, _, err := a.cards()
	if err != nil {
		return nil, err
	}
	out := make([]cardJSON, len(cs))
	for i, c := range cs {
		out[i] = cardJSON{
			ID: c.RiftboundID, Name: c.Name, Set: strings.ToUpper(c.Set.SetID), Number: c.Number(),
			Image: c.Media.ImageURL, Landscape: c.Orientation == "landscape", Domains: c.Classification.Domain,
			Rarity: c.Classification.Rarity,
		}
	}
	return out, nil
}

func (a *api) getCollection(*http.Request) (any, error) {
	return collection.OwnedIn(a.st.view(collectionPath))
}

// postCard changes how many copies of a printing are held, by a delta. The
// page sends the difference rather than the count it wants, so that a tap
// lands on top of whatever has been collected at the terminal since the page
// was loaded. Removing a card is the one change that says where to end up.
func (a *api) postCard(r *http.Request) (any, error) {
	var req struct {
		Delta  int  `json:"delta"`
		Remove bool `json:"remove"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	_, byID, err := a.cards()
	if err != nil {
		return nil, err
	}
	id := r.PathValue("id")
	card, ok := byID[id]
	if !ok {
		return nil, httpError{http.StatusNotFound, fmt.Sprintf("no card %q in the catalog", id)}
	}

	now := time.Now()
	label := fmt.Sprintf("%s (%s %s)", card.Name, strings.ToUpper(card.Set.SetID), card.Number())
	c := change{card: label, delta: req.Delta}
	c.apply = func(data []byte) ([]byte, error) {
		have, err := collection.Quantity(data, id)
		if err != nil {
			return nil, err
		}
		return collection.SetQuantity(data, card, max(have+req.Delta, 0), now)
	}
	if req.Remove {
		c = change{note: "remove " + label, apply: func(data []byte) ([]byte, error) {
			return collection.SetQuantity(data, card, 0, now)
		}}
	} else if req.Delta == 0 {
		return nil, httpError{http.StatusBadRequest, "nothing to change"}
	}

	if err := a.st.edit(collectionPath, c); err != nil {
		return nil, err
	}
	qty, err := collection.Quantity(a.st.view(collectionPath), id)
	return map[string]int{"quantity": qty}, err
}

type deckJSON struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Legend    string       `json:"legend"`
	Set       string       `json:"set"`
	AddedAt   time.Time    `json:"added_at"`
	Cards     []decks.Line `json:"cards"`
	Sideboard []decks.Line `json:"sideboard"`
}

func (a *api) getDecks(*http.Request) (any, error) {
	cs, owned, err := a.measure()
	if err != nil {
		return nil, err
	}
	ds, err := decks.Decks(a.st.view(decksPath))
	if err != nil {
		return nil, err
	}
	out := make([]deckJSON, len(ds))
	for i, m := range decks.Measure(ds, cs, owned) {
		d := ds[i]
		out[i] = deckJSON{
			ID: d.ID, Name: d.Name, Legend: d.Legend, Set: d.LatestSet, AddedAt: d.AddedAt,
			Cards: m.Main, Sideboard: m.Sideboard,
		}
	}
	return out, nil
}

type listRequest struct {
	Text string `json:"text"`
	Name string `json:"name"`
}

func parseList(r *http.Request) (decks.Deck, error) {
	var req listRequest
	if err := readJSON(r, &req); err != nil {
		return decks.Deck{}, err
	}
	d, err := decks.Parse(req.Text)
	if err != nil {
		return decks.Deck{}, httpError{http.StatusBadRequest, "not a decklist: " + err.Error()}
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		d.Name = name
	}
	return d, nil
}

// checkDeck measures a list without registering it.
func (a *api) checkDeck(r *http.Request) (any, error) {
	d, err := parseList(r)
	if err != nil {
		return nil, err
	}
	cs, owned, err := a.measure()
	if err != nil {
		return nil, err
	}
	m := decks.Measure([]decks.Deck{d}, cs, owned)[0]
	return map[string]any{"name": d.Name, "cards": m.Main, "sideboard": m.Sideboard}, nil
}

func (a *api) postDeck(r *http.Request) (any, error) {
	d, err := parseList(r)
	if err != nil {
		return nil, err
	}
	sets, err := cards.ParseSets(a.st.view(setsPath))
	if err != nil {
		return nil, fmt.Errorf("failed to parse the set list: %w", err)
	}
	now := time.Now()
	latest, err := cards.Latest(sets, now)
	if err != nil {
		return nil, fmt.Errorf("failed to find the set in print: %w", err)
	}

	cs, _, err := a.cards()
	if err != nil {
		return nil, err
	}

	// The deck is stamped once and then added as it stands, so that its ID is
	// the same however many times the edit has to be made again.
	d, err = decks.Register(a.st.view(decksPath), d, cs, latest.SetID, now)
	var dup decks.DuplicateError
	if errors.As(err, &dup) {
		return nil, httpError{http.StatusConflict, dup.Error()}
	} else if err != nil {
		return nil, err
	}
	err = a.st.edit(decksPath, change{note: "add deck " + d.Title(), apply: func(data []byte) ([]byte, error) {
		return decks.Add(data, d)
	}})
	return map[string]string{"id": d.ID}, err
}

func (a *api) deleteDeck(r *http.Request) (any, error) {
	id := r.PathValue("id")
	_, d, ok, err := decks.Remove(a.st.view(decksPath), id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, httpError{http.StatusNotFound, "that deck isn't registered any more"}
	}
	err = a.st.edit(decksPath, change{note: "remove deck " + d.Title(), apply: func(data []byte) ([]byte, error) {
		out, _, _, err := decks.Remove(data, id)
		return out, err
	}})
	return map[string]string{"id": id}, err
}

func (a *api) getSummary(*http.Request) (any, error) {
	cs, _, err := a.cards()
	if err != nil {
		return nil, err
	}
	data, err := collection.SummaryData(cs, a.st.view(collectionPath))
	return json.RawMessage(data), err
}

func (a *api) getRulings(*http.Request) (any, error) {
	return map[string]json.RawMessage{
		"rulings": a.st.view(rulingsPath),
		"cards":   a.st.view(rulingCardsPath),
	}, nil
}
