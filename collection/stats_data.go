package collection

import (
	"encoding/json"
	"fmt"
)

// statsData is the summary as the web app reads it: the same numbers the
// terminal shows as a table.
type statsData struct {
	Sets  []setData `json:"sets"`
	Total setData   `json:"total"`
}

type setData struct {
	// The totals row stands for every set at once, so it carries no name.
	SetID string `json:"set,omitempty"`
	Label string `json:"label,omitempty"`

	Cards        tallyData  `json:"cards"`
	Playset      *tallyData `json:"playset"`
	AlternateArt *tallyData `json:"alternate_art"`
	Overnumbered *tallyData `json:"overnumbered"`
	Signature    *tallyData `json:"signature"`
}

type tallyData struct {
	Owned int `json:"owned"`
	Total int `json:"total"`
}

// optional reports a tally, or nil for a set with none of that kind of card at
// all. The page then shows the same "-" the text report does, rather than a
// 0/0 it would have to render as 0%.
func optional(t tally) *tallyData {
	if t.total == 0 {
		return nil
	}
	return &tallyData{Owned: t.owned, Total: t.total}
}

func row(s setStats) setData {
	return setData{
		SetID:        s.setID,
		Label:        s.label,
		Cards:        tallyData{Owned: s.named.owned, Total: s.named.total},
		Playset:      optional(s.playset),
		AlternateArt: optional(s.alt),
		Overnumbered: optional(s.over),
		Signature:    optional(s.sig),
	}
}

func encodeStatsData(sets []setStats) ([]byte, error) {
	out := statsData{Sets: make([]setData, len(sets)), Total: row(totals(sets))}
	for i, s := range sets {
		out.Sets[i] = row(s)
	}

	data, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal the summary data: %w", err)
	}
	return data, nil
}
