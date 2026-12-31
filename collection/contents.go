package collection

import (
	"fmt"
	"time"

	"rb/cards"
)

// The functions here work on the contents of collection.json rather than on a
// path, for the web server, which keeps the file on GitHub rather than on
// disk. They read and write it through the same code the terminal commands
// do, so a change made in either place leaves the file exactly as the other
// would have.

// Quantity reports how many copies of a printing the collection holds.
func Quantity(data []byte, riftboundID string) (int, error) {
	c, err := decode(data)
	if err != nil {
		return 0, fmt.Errorf("failed to parse the collection: %w", err)
	}
	return c.quantities()[riftboundID], nil
}

// SetQuantity records qty copies of a card, removing it from the collection
// at zero or less, and returns the file as it then reads.
func SetQuantity(data []byte, card cards.Card, qty int, now time.Time) ([]byte, error) {
	c, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the collection: %w", err)
	}
	c.set(card, qty, now)
	return c.encode()
}

// OwnedIn reports how many copies of each card the collection holds, keyed by
// riftbound_id, the way Owned does for a file on disk.
func OwnedIn(data []byte) (map[string]int, error) {
	c, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the collection: %w", err)
	}
	return c.quantities(), nil
}

// SummaryData measures the collection against the catalog set by set, as the
// JSON `rb collection-stats` leaves in collection-stats-result.json.
func SummaryData(cs []cards.Card, data []byte) ([]byte, error) {
	c, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse the collection: %w", err)
	}
	return encodeStatsData(summarise(cs, c))
}
