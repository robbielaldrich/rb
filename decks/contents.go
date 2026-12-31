package decks

import (
	"fmt"
	"slices"
	"time"

	"rb/cards"
)

// The functions here work on the contents of decks.json rather than on a path,
// for the web server, which keeps the file on GitHub rather than on disk. They
// read and write it through the same code `rb watch-decks` does, so a deck
// registered in either place leaves the file exactly as the other would have.

// Decks reads the contents of decks.json.
func Decks(data []byte) ([]Deck, error) {
	r, err := decodeRegistry(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the deck register: %w", err)
	}
	return r.Decks, nil
}

// DuplicateError is the error Register returns for a deck whose cards the
// register already holds.
type DuplicateError struct{ Have Deck }

func (e DuplicateError) Error() string {
	return fmt.Sprintf("already registered as %q", e.Have.Name)
}

// Register stamps a deck with what it is filed under besides its cards, ready
// for Add. A deck whose cards are already registered is refused with a
// DuplicateError.
func Register(data []byte, d Deck, cs []cards.Card, latestSet string, now time.Time) (Deck, error) {
	r, err := decodeRegistry(data)
	if err != nil {
		return Deck{}, fmt.Errorf("failed to parse the deck register: %w", err)
	}
	if have, ok := r.duplicate(d); ok {
		return Deck{}, DuplicateError{Have: have}
	}
	return r.register(d, newPool(cs, nil), latestSet, now), nil
}

// Add appends a deck Register has stamped, returning the file as it then
// reads. If the same cards have been registered from elsewhere since then,
// there is nothing left to do and the file comes back as it was.
func Add(data []byte, d Deck) ([]byte, error) {
	r, err := decodeRegistry(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the deck register: %w", err)
	}
	if _, ok := r.duplicate(d); ok {
		return data, nil
	}
	r.Decks = append(r.Decks, d)
	return r.encode()
}

// Remove takes the deck with the given ID out of the register, returning the
// file as it then reads and the deck it took out, or ok false if the register
// holds no such deck.
func Remove(data []byte, id string) (out []byte, removed Deck, ok bool, err error) {
	r, err := decodeRegistry(data)
	if err != nil {
		return nil, Deck{}, false, fmt.Errorf("failed to parse the deck register: %w", err)
	}
	i := slices.IndexFunc(r.Decks, func(d Deck) bool { return d.ID == id })
	if i < 0 {
		return data, Deck{}, false, nil
	}
	removed = r.Decks[i]
	r.Decks = slices.Delete(r.Decks, i, i+1)
	out, err = r.encode()
	return out, removed, true, err
}

// Line is one card a deck asks for, measured against the collection.
type Line struct {
	Name string `json:"name"`
	Need int    `json:"need"`
	Have int    `json:"have"`
	// Spare marks a sideboard card the main deck plays too, whose Have is only
	// the copies left over from it.
	Spare bool `json:"spare,omitempty"`
	// Unknown marks a name no card in the catalog is printed under, usually a
	// typo in the pasted list or a set the catalog hasn't caught up with.
	Unknown bool `json:"unknown,omitempty"`
	// Nearest is the catalog name closest to an unknown one, where there is
	// one close enough to be worth suggesting.
	Nearest string   `json:"nearest,omitempty"`
	Sets    []string `json:"sets"`
	Domains []string `json:"domains"`
}

// Measured is a deck's cards against the collection, leaving out its runes.
// The sideboard is kept apart, since a deck can be taken to a table without
// one.
type Measured struct{ Main, Sideboard []Line }

// Measure measures each deck against the collection, in the order given.
func Measure(ds []Deck, cs []cards.Card, owned map[string]int) []Measured {
	p := newPool(cs, owned)
	out := make([]Measured, len(ds))
	for i, d := range ds {
		main := p.lines(d)
		used := map[string]int{}
		for _, l := range main {
			used[l.Name] = l.Need
		}

		var side Deck
		for _, s := range d.Sections {
			if isSideboard(s.Name) {
				// Under another name, or it would be passed over again.
				side.Sections = append(side.Sections, Section{Name: "cards", Cards: s.Cards})
			}
		}
		sideboard := p.lines(side)
		for j, l := range sideboard {
			if n := used[l.Name]; n > 0 {
				sideboard[j].Have = max(l.Have-n, 0)
				sideboard[j].Spare = true
			}
		}
		out[i] = Measured{Main: main, Sideboard: sideboard}
	}
	return out
}

func (p *pool) lines(d Deck) []Line {
	out := []Line{}
	for _, e := range d.Cards(false) {
		if p.isRune(e.Name) {
			continue
		}
		have, known := p.have(e.Name)
		l := Line{Name: e.Name, Need: e.Quantity, Have: have, Unknown: !known}
		if known {
			det := p.details(e.Name)
			l.Sets, l.Domains = det.Sets, det.Domains
		} else {
			l.Nearest, _ = p.nearest(e.Name)
		}
		out = append(out, l)
	}
	return out
}
