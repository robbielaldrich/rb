package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"rb/collection"
	"rb/decks"
)

// fakeGitHub is the contents API over a map, refusing a write that doesn't
// name the version it replaces, as the real one does.
type fakeGitHub struct {
	mu       sync.Mutex
	files    map[string][]byte
	messages []string
	down     bool
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		http.Error(w, `{"message":"down"}`, http.StatusBadGateway)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/repos/me/rb/contents/")
	have := f.files[path]
	if r.Method == http.MethodGet {
		tag := `"` + blobSHA(have) + `"`
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		w.Write(have)
		return
	}
	var req struct{ Message, Content, SHA, Branch string }
	json.NewDecoder(r.Body).Decode(&req)
	if req.SHA != blobSHA(have) {
		http.Error(w, `{"message":"does not match"}`, http.StatusConflict)
		return
	}
	data, _ := base64.StdEncoding.DecodeString(req.Content)
	f.files[path] = data
	f.messages = append(f.messages, req.Message)
	json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"sha": blobSHA(data)}})
}

const catalog = `[
 {"name":"Cleave","riftbound_id":"ogn-004-298","collector_number":4,"set":{"set_id":"OGN","label":"Origins"}},
 {"name":"Disintegrate","riftbound_id":"ogn-005-298","collector_number":5,"set":{"set_id":"OGN","label":"Origins"}}]`

func setup(t *testing.T) (*fakeGitHub, *store, http.Handler) {
	t.Helper()
	f := &fakeGitHub{files: map[string][]byte{
		cardsPath:       []byte(catalog),
		setsPath:        []byte(`[{"name":"Origins","set_id":"OGN","card_count":298,"published_on":"2025-10-31T00:00:00"}]`),
		collectionPath:  []byte(`{"cards":[]}`),
		decksPath:       []byte(`{"decks":[]}`),
		rulingsPath:     []byte(`[]`),
		rulingCardsPath: []byte(`{}`),
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	st := newStore(&github{client: srv.Client(), api: srv.URL, repo: "me/rb", branch: "main"}, time.Hour, time.Hour)
	if err := st.load(t.Context()); err != nil {
		t.Fatal(err)
	}
	return f, st, newHandler(st, fstest.MapFS{"index.html": {Data: []byte("hi")}})
}

func send(t *testing.T, h http.Handler, method, path, body string, want int) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	out, _ := io.ReadAll(w.Body)
	if w.Code != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, out, want)
	}
	return string(out)
}

func held(t *testing.T, data []byte, id string) int {
	t.Helper()
	n, err := collection.Quantity(data, id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTapsAreCommittedTogether(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	send(t, h, "POST", "/api/collection/ogn-005-298", `{"delta":1}`, 200)
	if n := st.status().Pending; n != 3 {
		t.Errorf("%d edits waiting, want 3", n)
	}
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := "Web: +2 Cleave (OGN 4/298), +1 Disintegrate (OGN 5/298)"
	if len(f.messages) != 1 || f.messages[0] != want {
		t.Errorf("commits = %q, want just %q", f.messages, want)
	}
	if n := held(t, f.files[collectionPath], "ogn-004-298"); n != 2 {
		t.Errorf("GitHub holds %d Cleave, want 2", n)
	}
	if n := st.status().Pending; n != 0 {
		t.Errorf("%d edits still waiting after the save", n)
	}
}

// Cards collected at the terminal while edits wait here must survive them.
func TestSaveKeepsChangesMadeElsewhere(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)

	f.files[collectionPath] = []byte(`{"cards":[
	  {"riftbound_id":"ogn-004-298","name":"Cleave","set_id":"OGN","quantity":3},
	  {"riftbound_id":"ogn-005-298","name":"Disintegrate","set_id":"OGN","quantity":1}]}`)
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{f.files[collectionPath], st.view(collectionPath)} {
		if a, b := held(t, data, "ogn-004-298"), held(t, data, "ogn-005-298"); a != 4 || b != 1 {
			t.Errorf("holds %d and %d, want 4 and 1", a, b)
		}
	}
}

func TestFailedSaveKeepsTheEdits(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	f.down = true
	if err := st.save(t.Context()); err == nil {
		t.Fatal("save succeeded with GitHub down")
	}
	if s := st.status(); s.Pending != 1 || s.Error == "" {
		t.Errorf("status = %+v, want 1 waiting and an error", s)
	}
	f.down = false
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := st.status(); s.Pending != 0 || s.Error != "" {
		t.Errorf("status = %+v, want nothing waiting", s)
	}
}

func TestStoppingSavesWhatIsWaiting(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	st.run(ctx)
	if n := held(t, f.files[collectionPath], "ogn-004-298"); n != 1 {
		t.Errorf("GitHub holds %d, want 1", n)
	}
}

func TestRemoveCard(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":3}`, 200)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"remove":true}`, 200)
	send(t, h, "POST", "/api/collection/nope", `{"delta":1}`, 404)
	if n := held(t, st.view(collectionPath), "ogn-004-298"); n != 0 {
		t.Errorf("still holds %d", n)
	}
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(f.messages) > 1 {
		t.Errorf("commits = %q", f.messages)
	}
}

// Adding a card and taking it away again leaves nothing to commit, and the
// page is told so rather than that something was saved.
func TestEditsThatCancelOut(t *testing.T) {
	f, st, h := setup(t)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":-1}`, 200)
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := st.status(); len(f.messages) != 0 || !s.Unchanged || s.SavedAt != nil || s.Pending != 0 {
		t.Errorf("commits = %q, status = %+v; want none, unchanged", f.messages, s)
	}
	send(t, h, "POST", "/api/collection/ogn-004-298", `{"delta":1}`, 200)
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := st.status(); len(f.messages) != 1 || s.Unchanged || s.SavedAt == nil {
		t.Errorf("commits = %q, status = %+v; want one, saved", f.messages, s)
	}
}

func TestDecks(t *testing.T) {
	f, st, h := setup(t)
	list := `{"text":"MainDeck:\n2 Cleave\n","name":"my deck"}`
	send(t, h, "POST", "/api/decks/check", list, 200)
	if n := st.status().Pending; n != 0 {
		t.Error("checking a list queued an edit")
	}
	send(t, h, "POST", "/api/decks", list, 200)
	send(t, h, "POST", "/api/decks", list, 409)
	send(t, h, "POST", "/api/decks", `{"text":"hello"}`, 400)

	var got []deckJSON
	json.Unmarshal([]byte(send(t, h, "GET", "/api/decks", "", 200)), &got)
	if len(got) != 1 || got[0].Name != "my deck" || len(got[0].Cards) != 1 || got[0].Cards[0].Need != 2 || got[0].Cards[0].Have != 0 {
		t.Fatalf("decks = %+v", got)
	}
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	send(t, h, "DELETE", "/api/decks/"+got[0].ID, "", 200)
	send(t, h, "DELETE", "/api/decks/"+got[0].ID, "", 404)
	if err := st.save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if ds, err := decks.Decks(f.files[decksPath]); err != nil || len(ds) != 0 {
		t.Errorf("GitHub holds %d decks (%v), want none", len(ds), err)
	}
}

func TestOtherSitesCannotPost(t *testing.T) {
	_, _, h := setup(t)
	r := httptest.NewRequest("POST", "/api/collection/ogn-004-298", strings.NewReader(`{"delta":1}`))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("a cross-site post got %d, want 403", w.Code)
	}
}
