package decks

import (
	"errors"
	"os"
	"testing"
	"time"

	"rb/cards"
)

func TestRegisterAndRemoveRoundTrip(t *testing.T) {
	d, err := Parse("Legend:\n1 Irelia, Blade Dancer\n\nMainDeck:\n3 Lightning Rush\n")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	empty := []byte(`{"decks":[]}`)
	saved, err := Register(empty, d, nil, "VEN", now)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.LatestSet != "VEN" || !saved.AddedAt.Equal(now) {
		t.Errorf("registered deck stamped %q %q %v", saved.ID, saved.LatestSet, saved.AddedAt)
	}
	data, err := Add(empty, saved)
	if err != nil {
		t.Fatal(err)
	}

	var dup DuplicateError
	if _, err := Register(data, d, nil, "VEN", now); !errors.As(err, &dup) {
		t.Errorf("registering the same cards again: err = %v, want a DuplicateError", err)
	}
	if again, err := Add(data, saved); err != nil || string(again) != string(data) {
		t.Errorf("adding the same deck again changed the register (%v)", err)
	}

	out, removed, ok, err := Remove(data, saved.ID)
	if err != nil || !ok {
		t.Fatalf("Remove = %v, %v", ok, err)
	}
	if removed.Name != d.Name {
		t.Errorf("removed %q, want %q", removed.Name, d.Name)
	}
	ds, err := Decks(out)
	if err != nil || len(ds) != 0 {
		t.Errorf("after removing, the register holds %d decks (%v)", len(ds), err)
	}
}

// The register is rewritten whole whenever a deck is added or removed, so
// reading it and writing it back must change nothing about the decks already
// in it, or every web edit would show up as a rewrite of the file.
func TestCheckedInRegisterRoundTrips(t *testing.T) {
	data, err := os.ReadFile("decks.json")
	if err != nil {
		t.Skip("no checked-in decks.json")
	}
	r, err := decodeRegistry(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.encode()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(data) {
		t.Error("decks.json changes when read and written back")
	}
}

// A card played in both the main deck and the sideboard needs copies for each,
// so the sideboard is measured by what the main deck leaves.
func TestMeasureSideboardBySpares(t *testing.T) {
	d, err := Parse("MainDeck:\n2 Cleave\n\nSideboard:\n2 Cleave\n")
	if err != nil {
		t.Fatal(err)
	}
	cs := []cards.Card{{RiftboundID: "ogn-004-298", Name: "Cleave"}}
	m := Measure([]Deck{d}, cs, map[string]int{"ogn-004-298": 3})[0]
	if len(m.Main) != 1 || m.Main[0].Need != 2 || m.Main[0].Have != 3 {
		t.Errorf("main = %+v", m.Main)
	}
	if len(m.Sideboard) != 1 || m.Sideboard[0].Have != 1 || !m.Sideboard[0].Spare {
		t.Errorf("sideboard = %+v, want 1 spare", m.Sideboard)
	}
}
