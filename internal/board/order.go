package board

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// FieldRank is the built-in field that gives a card its place in its
// column: the smallest number on top.
const FieldRank = "rank"

// rankStep is the distance between two cards that get a rank anew, so that
// later cards fit in between without touching their neighbours.
const rankStep = 1024

// Rank returns the card's rank and whether it has one.
func (c *Card) Rank() (float64, bool) {
	switch v := c.Fields[FieldRank].(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// fileOrder compares cards the way the directory lists them: by file name.
func fileOrder(x, y *Card) int { return strings.Compare(x.ID+".md", y.ID+".md") }

// byRank compares cards in a column with a place for each: those with a
// rank first, the smallest on top, then the others in the order they came,
// as byArrival.
func byRank(arrived map[string]time.Time) func(x, y *Card) int {
	unranked := byArrival(arrived)
	return func(x, y *Card) int {
		rx, okx := x.Rank()
		ry, oky := y.Rank()
		switch {
		case okx && oky && rx != ry:
			if rx < ry {
				return -1
			}
			return 1
		case okx != oky:
			if okx {
				return -1
			}
			return 1
		case okx:
			return fileOrder(x, y)
		}
		return unranked(x, y)
	}
}

// byArrival compares cards by when they came to their column: the one that
// came last on top, then those for which nothing is known, by file name.
func byArrival(arrived map[string]time.Time) func(x, y *Card) int {
	return func(x, y *Card) int {
		tx, okx := arrived[x.ID]
		ty, oky := arrived[y.ID]
		switch {
		case okx && oky && !tx.Equal(ty):
			return ty.Compare(tx)
		case okx != oky:
			if okx {
				return -1
			}
			return 1
		}
		return fileOrder(x, y)
	}
}

// Sort puts the cards in the order the board shows them: by column, and
// within a column by rank and then by when they came there, or in a column
// with done by when they came alone. arrived says when, by card id, as far
// as the commits know; nil orders by file name instead. Placing a card
// later works from the same order.
func (b *Board) Sort(arrived map[string]time.Time) {
	b.arrived = arrived
	if b.Config == nil {
		return
	}
	index := map[string]int{}
	done := map[string]bool{}
	for i, col := range b.Config.Columns {
		index[col.ID] = i
		done[col.ID] = col.Done
	}
	inDone, inOther := byArrival(arrived), byRank(arrived)
	slices.SortStableFunc(b.Cards, func(x, y *Card) int {
		if x.Column != y.Column {
			return index[x.Column] - index[y.Column]
		}
		if done[x.Column] {
			return inDone(x, y)
		}
		return inOther(x, y)
	})
}

// Place says where a card goes in its column. One of the four is set.
type Place struct {
	// Before and After name the card it goes before or after.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Top and Bottom put it first or last.
	Top    bool `json:"top,omitempty"`
	Bottom bool `json:"bottom,omitempty"`
}

func (p *Place) check() error {
	n := 0
	for _, set := range []bool{p.Before != "", p.After != "", p.Top, p.Bottom} {
		if set {
			n++
		}
	}
	if n != 1 {
		return errors.New("a place is exactly one of before, after, top and bottom")
	}
	return nil
}

// neighbour returns the card a place names, if it names one.
func (b *Board) neighbour(p *Place) (*Card, error) {
	id := p.Before + p.After
	if id == "" {
		return nil, nil
	}
	return b.one(id)
}

// ranking is what placing a card changes: the card's own rank, nil to
// remove it, and the ranks other cards get for it.
type ranking struct {
	own    *int
	others map[*Card]int
	// same is true if the card already is at that place.
	same bool
}

// placement works out the ranks for putting card c at place p of column
// col. Only c changes, unless there is no room: then the cards above it
// that have no rank get one, or the ranked cards are numbered anew.
func (b *Board) placement(c *Card, col Column, p *Place) (ranking, error) {
	if col.Done {
		return ranking{}, fmt.Errorf("column %s has done: its cards are in the order they came, and take no place", col.ID)
	}
	var list []*Card
	for _, other := range b.Cards {
		if other.Column == col.ID && other != c {
			list = append(list, other)
		}
	}
	slices.SortStableFunc(list, byRank(b.arrived))

	i := 0
	switch {
	case p.Top:
	case p.Bottom:
		i = len(list)
	default:
		other, err := b.neighbour(p)
		if err != nil {
			return ranking{}, err
		}
		if other == c {
			return ranking{}, fmt.Errorf("card %s cannot go before or after itself", c.ID)
		}
		if other.Column != col.ID {
			return ranking{}, fmt.Errorf("card %s is in %s, not in %s", other.ID, other.Column, col.ID)
		}
		i = slices.Index(list, other)
		if p.After != "" {
			i++
		}
	}

	// Already there: the same column, and the same neighbours.
	if c.Column == col.ID {
		now := slices.Clone(list)
		now = append(now, c)
		slices.SortStableFunc(now, byRank(b.arrived))
		if slices.Index(now, c) == i {
			return ranking{same: true}, nil
		}
	}

	rank := func(card *Card) float64 { r, _ := card.Rank(); return r }
	ranked := 0 // the cards with a rank come first
	for ranked < len(list) {
		if _, ok := list[ranked].Rank(); !ok {
			break
		}
		ranked++
	}
	own := func(n int) ranking { return ranking{own: &n} }

	switch {
	case len(list) == 0:
		if _, ok := c.Rank(); !ok {
			return ranking{same: true}, nil
		}
		return ranking{}, nil // alone in the column: no rank needed
	case i > ranked:
		// Below cards without a rank: those above it get one.
		base := 0
		if ranked > 0 {
			base = int(math.Floor(rank(list[ranked-1])))
		}
		out := ranking{others: map[*Card]int{}}
		for _, other := range list[ranked:i] {
			base += rankStep
			out.others[other] = base
		}
		base += rankStep
		out.own = &base
		return out, nil
	case i == ranked && ranked == 0:
		return own(rankStep), nil
	case i == ranked:
		return own(int(math.Floor(rank(list[i-1]))) + rankStep), nil
	case i == 0:
		return own(int(math.Floor(rank(list[0]))) - rankStep), nil
	}
	prev, next := rank(list[i-1]), rank(list[i])
	if m := math.Floor((prev + next) / 2); m > prev && m < next {
		return own(int(m)), nil
	}
	// No whole number left in between: number the ranked cards anew.
	out := ranking{others: map[*Card]int{}}
	for j, card := range slices.Insert(slices.Clone(list[:ranked]), i, c) {
		n := (j + 1) * rankStep
		if card == c {
			out.own = &n
		} else if r, _ := card.Rank(); r != float64(n) {
			out.others[card] = n
		}
	}
	return out, nil
}

// rankNode is a rank as it is written in the header.
func rankNode(n int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(n)}
}
