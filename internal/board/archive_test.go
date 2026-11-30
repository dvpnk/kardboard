package board

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func archivedIDs(b *Board) string {
	var out []string
	for _, a := range b.ArchivedCards() {
		out = append(out, a.Month+"/"+a.ID)
	}
	return strings.Join(out, ",")
}

func TestArchiveAndRestore(t *testing.T) {
	b := load(t, map[string]string{
		ConfigFile:          agentConfig,
		"done/a.md":         "---\nassignee: sly\n---\n\n# A\n\n![Shot](../files/a/shot.png)\n",
		"done/b.md":         "# B\n",
		"planning/c.md":     "---\nassignee: vps-1\ndepends_on: [a]\n---\n\n# C\n",
		"activity/a.md":     "## 2026-11-27T14:02:31Z · arnold · comment\nHi.\n",
		"files/a/shot.png":  "png",
		"activity/c.md":     "## 2026-11-27T14:02:31Z · arnold · comment\nStays.\n",
		"files/c/other.png": "png",
	})
	// Without names: every finished card, whoever it belongs to.
	res, err := b.Archive(nil, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].ID != "a" || res[0].Column != "done" || res[0].Path != "archive/2026-11/a" {
		t.Errorf("result = %+v", res)
	}
	for path, want := range map[string]string{
		"archive/2026-11/a/card.md":        "---\nassignee: sly\n---\n\n# A\n\n![Shot](../files/a/shot.png)\n",
		"archive/2026-11/a/activity.md":    "## 2026-11-27T14:02:31Z · arnold · comment\nHi.\n",
		"archive/2026-11/a/files/shot.png": "png",
		"archive/2026-11/b/card.md":        "# B\n",
		// What belongs to other cards stays.
		"activity/c.md":     "## 2026-11-27T14:02:31Z · arnold · comment\nStays.\n",
		"files/c/other.png": "png",
	} {
		if got := read(t, b, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for _, gone := range []string{"done/a.md", "done/b.md", "activity/a.md", "files/a", "archive/2026-11/b/activity.md"} {
		if has(t, b, gone) {
			t.Errorf("%s is still there", gone)
		}
	}

	for _, board := range []*Board{b, reload(t, b)} {
		if got := archivedIDs(board); got != "2026-11/a,2026-11/b" {
			t.Errorf("archived = %q", got)
		}
		if _, ok := board.Card("a"); ok || len(board.Cards) != 1 {
			t.Error("an archived card is still on the board")
		}
		// The card that depends on a still finds it, and finds it done.
		if p := board.Problems(); len(p) > 0 {
			t.Errorf("problems: %+v", p)
		}
		c, _ := board.Card("c")
		if st := board.State(c); st.State != StateQueued {
			t.Errorf("state of c = %+v", st)
		}
	}

	// Its name stays taken, and it is not changed where it lies.
	if _, err := b.New("A", NewOptions{}); err == nil || !strings.Contains(err.Error(), "archive/2026-11/a (in the archive)") {
		t.Errorf("new: %v", err)
	}
	if _, err := b.Rename("c", "b", RenameOptions{Force: true}); err == nil || !strings.Contains(err.Error(), "in the archive") {
		t.Errorf("rename: %v", err)
	}
	if _, err := b.Change("a", Change{Column: "planning"}); err == nil || !strings.Contains(err.Error(), "`kard restore a` brings it back") {
		t.Errorf("move: %v", err)
	}
	if _, err := b.AddEntry("a", Entry{Author: "arnold", Kind: KindComment, Text: "x"}); err == nil || !strings.Contains(err.Error(), "in the archive") {
		t.Errorf("comment: %v", err)
	}

	// Reading it gives the card with what belongs to it.
	card, entries, files, err := b.ReadArchived("a")
	if err != nil || card.Title != "A" || who(card) != "sly" || len(entries) != 1 || entries[0].Text != "Hi." {
		t.Fatalf("card %+v, entries %+v, err %v", card, entries, err)
	}
	if len(files) != 1 || files[0].Path != "archive/2026-11/a/files/shot.png" || files[0].Link != "files/shot.png" {
		t.Errorf("files = %+v", files)
	}

	back, err := b.Restore("a", "")
	if err != nil || back.Column != "done" {
		t.Fatalf("restore: %+v, %v", back, err)
	}
	if read(t, b, "done/a.md") != "---\nassignee: sly\n---\n\n# A\n\n![Shot](../files/a/shot.png)\n" ||
		read(t, b, "activity/a.md") != "## 2026-11-27T14:02:31Z · arnold · comment\nHi.\n" || read(t, b, "files/a/shot.png") != "png" {
		t.Error("the card did not come back as it was")
	}
	if has(t, b, "archive/2026-11/a") || !has(t, b, "archive/2026-11/b/card.md") {
		t.Error("the archive is not as expected")
	}
	for _, board := range []*Board{b, reload(t, b)} {
		if c, ok := board.Card("a"); !ok || c.Column != "done" || len(board.Activity("a")) != 1 || names(board.Files("a")) != "shot.png" {
			t.Errorf("a = %+v, activity %+v, files %+v", c, board.Activity("a"), board.Files("a"))
		}
		if got := archivedIDs(board); got != "2026-11/b" {
			t.Errorf("archived = %q", got)
		}
	}

	// To a named column, and with the last card the folders go.
	if back, err = b.Restore("b", "planning"); err != nil || back.Column != "planning" || !has(t, b, "planning/b.md") {
		t.Fatalf("restore: %+v, %v", back, err)
	}
	if _, err := os.Stat(filepath.Join(b.Root, "archive")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("archive/ is still there: %v", err)
	}
}

func TestArchiveRules(t *testing.T) {
	b := load(t, map[string]string{
		ConfigFile:                  agentConfig,
		"done/a.md":                 "# A\n",
		"planning/c.md":             "# C\n",
		"archive/2026-10/z/card.md": "# Z\n",
		"archive/2026-10/a/note.md": "no card.md: not an archived card",
		"archive/notes/x/card.md":   "not a month",
	})
	if got := archivedIDs(b); got != "2026-10/z" {
		t.Fatalf("archived = %q", got)
	}
	cases := []struct {
		ids         []string
		month, want string
	}{
		{[]string{"c"}, "2026-11", "card c is in planning; only finished cards are archived"},
		{[]string{"a", "a"}, "2026-11", "named twice"},
		{[]string{"nope"}, "2026-11", `no card "nope"`},
		{[]string{"z"}, "2026-11", "card z is in the archive"},
		{[]string{"a"}, "November", "not a month"},
		// A folder in the way, even one that holds no card.
		{[]string{"a"}, "2026-10", "archive/2026-10/a already exists"},
	}
	for _, c := range cases {
		if _, err := b.Archive(c.ids, c.month); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("archive %v into %s: err %v, want %q", c.ids, c.month, err, c.want)
		}
	}
	if !has(t, b, "done/a.md") {
		t.Error("a refused card was archived")
	}

	for id, want := range map[string]string{"a": "card a is on the board, in done", "nope": `no card "nope" in the archive`} {
		if _, err := b.Restore(id, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("restore %s: err %v, want %q", id, err, want)
		}
	}
	if _, err := b.Restore("z", "nowhere"); err == nil || !strings.Contains(err.Error(), `no column "nowhere"`) {
		t.Errorf("restore: %v", err)
	}

	// Nothing finished: nothing happens.
	empty := load(t, map[string]string{ConfigFile: agentConfig, "planning/c.md": "# C\n"})
	if res, err := empty.Archive(nil, "2026-11"); err != nil || len(res) != 0 || has(t, empty, "archive") {
		t.Errorf("res %+v, err %v", res, err)
	}
}

func TestArchiveLintAndReservedName(t *testing.T) {
	b := load(t, map[string]string{
		ConfigFile:                  agentConfig,
		"planning/a.md":             "---\ndepends_on: [gone]\n---\n\n# A\n",
		"archive/2026-10/a/card.md": "# Old A\n",
		"archive/2026-11/a/card.md": "# Older A\n",
		// What is in the archive is not held to the rules.
		"archive/2026-10/bad/card.md": "---\nnope: 1\n---\nno title\n",
	})
	var got []string
	for _, p := range b.Problems() {
		got = append(got, p.Code+" "+p.Path+" "+p.Message)
	}
	want := []string{
		"E09 archive/2026-11/a file name is also used by archive/2026-10/a",
		"E09 planning/a.md file name is also used by archive/2026-10/a",
		`E10 planning/a.md reference "gone": no such card on this board`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	_, msgs := ParseConfig([]byte("kardboard: 1\nid: test\ncolumns:\n  - id: archive\n"))
	if len(msgs) != 1 || !strings.Contains(msgs[0], `id "archive" is reserved`) {
		t.Errorf("problems %q", msgs)
	}
}
