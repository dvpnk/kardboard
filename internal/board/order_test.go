package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// order returns the ids of a column's cards in the order the board shows
// them, as read afresh from disk.
func order(t *testing.T, b *Board, col string) string {
	t.Helper()
	var ids []string
	for _, c := range reload(t, b).Cards {
		if c.Column == col {
			ids = append(ids, c.ID)
		}
	}
	return strings.Join(ids, " ")
}

func ranked(n string) string { return "---\nrank: " + n + "\n---\n\n# Card\n" }

const bare = "# Card\n"

func TestCardsAreSortedByRankThenFileName(t *testing.T) {
	b := load(t, map[string]string{
		"planning/a-b.md": bare, "planning/a.md": bare, "planning/z.md": ranked("2048"),
		"planning/y.md": ranked("1024"), "planning/x.md": ranked("1024.5"),
	})
	// A rank before none; without one, as the directory lists the files.
	if got := order(t, b, "planning"); got != "y x z a-b a" {
		t.Errorf("order = %q", got)
	}
}

func TestCardsWithoutRankAreSortedByArrival(t *testing.T) {
	b := load(t, map[string]string{
		"planning/a.md": bare, "planning/b.md": bare, "planning/c.md": bare,
		"planning/d.md": bare, "planning/r.md": ranked("1024"),
	})
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// r came last of all, but a rank stays on top.
	b.Sort(map[string]time.Time{"b": day, "c": day.Add(time.Hour), "r": day.Add(2 * time.Hour)})
	var ids []string
	for _, c := range b.Cards {
		ids = append(ids, c.ID)
	}
	// Then the last to come; unknown ones by file name.
	if got := strings.Join(ids, " "); got != "r c b a d" {
		t.Errorf("order = %q", got)
	}
}

func TestDoneIsSortedByArrival(t *testing.T) {
	b := load(t, map[string]string{"done/a.md": ranked("1"), "done/b.md": bare, "done/c.md": bare, "done/d.md": bare})
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	b.Sort(map[string]time.Time{"b": day, "c": day.Add(time.Hour)})
	var ids []string
	for _, c := range b.Cards {
		ids = append(ids, c.ID)
	}
	// The last to come on top; unknown ones by file name, rank or not.
	if got := strings.Join(ids, " "); got != "c b a d" {
		t.Errorf("order = %q", got)
	}
}

func TestPlacing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		files  map[string]string
		place  Place
		card   string
		order  string
		ranks  string // the ranks afterwards, in that order, "-" for none
		others []string
	}{
		{"top of an unordered column changes only the card",
			map[string]string{"planning/a.md": bare, "planning/b.md": bare, "planning/c.md": bare},
			Place{Top: true}, "c", "c a b", "1024 - -", nil},
		{"below unordered cards ranks those above it",
			map[string]string{"planning/a.md": bare, "planning/b.md": bare, "planning/c.md": bare},
			Place{After: "b"}, "a", "b a c", "1024 2048 -", []string{"planning/b.md"}},
		{"between two ranked cards takes the middle",
			map[string]string{"planning/a.md": ranked("1024"), "planning/b.md": ranked("2048"), "planning/c.md": ranked("3072")},
			Place{Before: "b"}, "c", "a c b", "1024 1536 2048", nil},
		{"before the first goes below its rank",
			map[string]string{"planning/a.md": ranked("1024"), "planning/b.md": ranked("2048")},
			Place{Before: "a"}, "b", "b a", "0 1024", nil},
		{"after the last ranked one, above the unordered ones",
			map[string]string{"planning/a.md": ranked("1024"), "planning/b.md": bare, "planning/c.md": bare},
			Place{After: "a"}, "c", "a c b", "1024 2048 -", nil},
		{"no room left numbers the ranked cards anew",
			map[string]string{"planning/a.md": ranked("1"), "planning/b.md": ranked("2"), "planning/c.md": ranked("3")},
			Place{Before: "b"}, "c", "a c b", "1024 2048 3072", []string{"planning/a.md", "planning/b.md"}},
		{"bottom below unordered cards ranks them all",
			map[string]string{"planning/a.md": bare, "planning/b.md": bare, "planning/c.md": bare},
			Place{Bottom: true}, "a", "b c a", "1024 2048 3072", []string{"planning/b.md", "planning/c.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := load(t, tc.files)
			res, err := b.Change(tc.card, Change{Place: &tc.place})
			if err != nil {
				t.Fatal(err)
			}
			if !res.Ranked || res.Moved || len(res.Set) > 0 || len(res.Removed) > 0 || !slices.Equal(res.Others, tc.others) {
				t.Errorf("result = %+v", res)
			}
			if got := order(t, b, "planning"); got != tc.order {
				t.Errorf("order = %q, want %q", got, tc.order)
			}
			var ranks []string
			fresh := reload(t, b)
			for _, id := range strings.Fields(tc.order) {
				c, _ := fresh.Card(id)
				if r, ok := c.Fields[FieldRank]; ok {
					ranks = append(ranks, fmt.Sprint(r))
				} else {
					ranks = append(ranks, "-")
				}
			}
			if got := strings.Join(ranks, " "); got != tc.ranks {
				t.Errorf("ranks = %q, want %q", got, tc.ranks)
			}
		})
	}
}

func TestPlacingWhereTheCardIsChangesNothing(t *testing.T) {
	b := load(t, map[string]string{"planning/a.md": bare, "planning/b.md": bare})
	for _, p := range []Place{{Before: "b"}, {Top: true}} {
		res, err := b.Change("a", Change{Place: &p})
		if err != nil || res.Changed() {
			t.Errorf("%+v: result %+v, err %v", p, res, err)
		}
	}
	if got := read(t, b, "planning/a.md"); got != bare {
		t.Errorf("file = %q", got)
	}
}

func TestMovingWithoutAPlaceDropsTheRank(t *testing.T) {
	b := load(t, map[string]string{"planning/a.md": "---\nrank: 5\nsize: S\n---\n\n# A\n"})
	res, err := b.Change("a", Change{Column: "backlog"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Moved || res.Ranked || len(res.Removed) > 0 {
		t.Errorf("result = %+v", res)
	}
	if got := read(t, b, "backlog/a.md"); got != "---\nsize: S\n---\n\n# A\n" {
		t.Errorf("file = %q", got)
	}
}

func TestMovingToAPlaceInAnotherColumn(t *testing.T) {
	b := load(t, map[string]string{
		"planning/a.md": sized, "backlog/b.md": "---\nsize: S\nrank: 1024\n---\n\n# B\n", "backlog/c.md": "---\nsize: S\nrank: 2048\n---\n\n# C\n",
	})
	// Before names the column, so it may be left out.
	res, err := b.Change("a", Change{Place: &Place{Before: "c"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Moved || res.To != "backlog" || !res.Ranked || len(res.Others) > 0 {
		t.Errorf("result = %+v", res)
	}
	if got := order(t, b, "backlog"); got != "b a c" {
		t.Errorf("order = %q", got)
	}
}

func TestPlacingRefusals(t *testing.T) {
	b := load(t, map[string]string{
		"planning/a.md": bare, "planning/b.md": bare, "backlog/c.md": sized, "done/d.md": bare, "done/e.md": bare,
	})
	for _, tc := range []struct {
		id   string
		ch   Change
		want string
	}{
		{"a", Change{Place: &Place{Before: "a"}}, "before or after itself"},
		{"a", Change{Column: "planning", Place: &Place{Before: "c"}}, "c is in backlog, not in planning"},
		{"d", Change{Place: &Place{Before: "e"}}, "take no place"},
		{"a", Change{Place: &Place{}}, "exactly one of"},
		{"a", Change{Place: &Place{Top: true, Before: "b"}}, "exactly one of"},
		{"a", Change{Place: &Place{Top: true}, Set: []string{"rank=3"}}, "cannot go together"},
		{"a", Change{Place: &Place{Before: "nope"}}, "no card"},
	} {
		if _, err := b.Change(tc.id, tc.ch); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %+v: err = %v, want %q", tc.id, tc.ch.Place, err, tc.want)
		}
	}
}

func TestPlacingSomeoneElsesCardNeedsNoForce(t *testing.T) {
	b := load(t, map[string]string{"planning/a.md": bare, "planning/b.md": "---\nassignee: arnold\n---\n\n# B\n"})
	if _, err := b.Change("b", Change{Place: &Place{Top: true}, User: "sly"}); err != nil {
		t.Errorf("placing: %v", err)
	}
	// Moving it is still changing it.
	if _, err := b.Change("b", Change{Column: "backlog", Set: []string{"size=S"}, User: "sly"}); err == nil {
		t.Error("moving someone else's card was allowed")
	}
}
