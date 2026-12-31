package collection

import (
	"os"
	"testing"
	"time"

	"rb/cards"
)

func TestSetQuantityMatchesTheFileOnDisk(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cleave := cards.Card{RiftboundID: "ogn-004-298", Name: "Cleave", CollectorNumber: 4, Set: cards.CardSet{SetID: "ogn"}}

	data, err := SetQuantity([]byte(`{"cards":[]}`), cleave, 2, now)
	if err != nil {
		t.Fatal(err)
	}

	want := &collection{}
	want.set(cleave, 2, now)
	enc, err := want.encode()
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(enc) {
		t.Errorf("SetQuantity wrote\n%s\nbut the terminal would write\n%s", data, enc)
	}

	if n, err := Quantity(data, cleave.RiftboundID); err != nil || n != 2 {
		t.Errorf("Quantity = %d, %v; want 2", n, err)
	}

	data, err = SetQuantity(data, cleave, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := OwnedIn(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 0 {
		t.Errorf("after setting none, the collection still holds %v", owned)
	}
}

// The collection is rewritten whole whenever a card changes, so reading it and
// writing it back must leave every other card as it was, or each web edit
// would show up as a rewrite of the file.
func TestCheckedInCollectionRoundTrips(t *testing.T) {
	data, err := os.ReadFile("collection.json")
	if err != nil {
		t.Skip("no checked-in collection.json")
	}
	c, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.encode()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(data) {
		t.Error("collection.json changes when read and written back")
	}
}
