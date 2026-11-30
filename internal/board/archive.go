package board

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The archive holds the cards that are finished and out of the way. Nothing
// goes there by itself: `kard archive` puts cards there, into the folder of
// the month it is called in, one folder per card with everything of it:
//
//	archive/2026-11/export-as-pdf/
//	  card.md        the card
//	  activity.md    what was said about it
//	  files/         what was attached to it
//
// An archived card is not on the board: it is not listed, not checked and
// not changed. Its name stays taken and it still counts as done for the
// cards that depend on it, for as long as its folder is there.

const (
	// ArchiveDir is the directory, next to the columns, that holds the
	// archived cards. It cannot be a column.
	ArchiveDir = "archive"

	archivedCard     = "card.md"
	archivedActivity = "activity.md"
	archivedFiles    = "files"
)

var monthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

// Archived is a card in the archive.
type Archived struct {
	ID string `json:"id"`
	// Month is the folder the card was archived into, as YYYY-MM.
	Month string `json:"month"`
	// Path is the card's folder, relative to the board root.
	Path string `json:"path"`
}

// ArchivePath returns the folder of an archived card, relative to the
// board root.
func ArchivePath(month, id string) string { return ArchiveDir + "/" + month + "/" + id }

// scanArchive finds the archived cards. It reads no card: what is in the
// archive is not checked against the board's rules of today. A name that
// is in the archive and on the board, or in the archive twice, is reported
// (E09), because a name stands for one card.
func (b *Board) scanArchive() error {
	b.archived = map[string]Archived{}
	months, err := os.ReadDir(filepath.Join(b.Root, ArchiveDir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, m := range months {
		if !m.IsDir() || !monthRe.MatchString(m.Name()) {
			continue
		}
		cards, err := os.ReadDir(filepath.Join(b.Root, ArchiveDir, m.Name()))
		if err != nil {
			return err
		}
		for _, d := range cards {
			if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				continue
			}
			a := Archived{ID: d.Name(), Month: m.Name(), Path: ArchivePath(m.Name(), d.Name())}
			if !isFile(filepath.Join(b.Root, filepath.FromSlash(a.Path), archivedCard)) {
				continue
			}
			if first, twice := b.archived[a.ID]; twice {
				b.problems = append(b.problems, Problem{Code: "E09", Severity: SeverityError, Path: a.Path,
					Message: fmt.Sprintf("file name is also used by %s", first.Path)})
				continue
			}
			b.archived[a.ID] = a
			if c, ok := b.Card(a.ID); ok {
				c.fail("E09", "file name is also used by %s", a.Path)
			}
		}
	}
	return nil
}

// Archived returns the archived card of that name.
func (b *Board) Archived(id string) (Archived, bool) {
	a, ok := b.archived[strings.TrimSuffix(id, ".md")]
	return a, ok
}

// ArchivedCards returns the archived cards, the newest month first, then
// by name.
func (b *Board) ArchivedCards() []Archived {
	out := make([]Archived, 0, len(b.archived))
	for _, a := range b.archived {
		out = append(out, a)
	}
	slices.SortFunc(out, func(x, y Archived) int {
		if x.Month != y.Month {
			return strings.Compare(y.Month, x.Month)
		}
		return strings.Compare(x.ID, y.ID)
	})
	return out
}

// ReadArchived reads an archived card with its activity and its files, to
// show it. The card's Column is empty: it is in none.
func (b *Board) ReadArchived(id string) (*Card, []Entry, []File, error) {
	a, ok := b.Archived(id)
	if !ok {
		return nil, nil, nil, fmt.Errorf("no card %q in the archive of board %s", id, b.Config.ID)
	}
	dir := filepath.Join(b.Root, filepath.FromSlash(a.Path))
	data, err := os.ReadFile(filepath.Join(dir, archivedCard))
	if err != nil {
		return nil, nil, nil, err
	}
	c := &Card{ID: a.ID, Path: a.Path + "/" + archivedCard}
	c.parse(b.Config, string(data))
	c.Problems = nil // an archived card is not held to the rules

	var entries []Entry
	if data, err := os.ReadFile(filepath.Join(dir, archivedActivity)); err == nil {
		entries, _ = ParseActivity(string(data))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil, err
	}

	var files []File
	list, err := os.ReadDir(filepath.Join(dir, archivedFiles))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil, err
	}
	for _, e := range list {
		if strings.HasPrefix(e.Name(), ".") || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, nil, nil, err
		}
		f := fileOf(a.ID, e.Name(), info.Size())
		// In the archive the files lie next to the card.
		f.Path = a.Path + "/" + archivedFiles + "/" + e.Name()
		f.Link = archivedFiles + "/" + strings.TrimPrefix(f.Link, "../"+FilesDir+"/"+a.ID+"/")
		files = append(files, f)
	}
	return c, entries, files, nil
}

// taken says where a name is in use: on the board or in the archive.
func (b *Board) taken(id string) (where string, ok bool) {
	if c, ok := b.Card(id); ok {
		return c.Path, true
	}
	if a, ok := b.Archived(id); ok {
		return a.Path + " (in the archive)", true
	}
	return "", false
}

// move is one file or folder that changes its place, both relative to the
// board root.
type move struct{ from, to string }

// moveAll does the moves in order. If one fails, the ones before it are
// undone and nothing has changed.
func (b *Board) moveAll(moves []move) error {
	abs := func(rel string) string { return filepath.Join(b.Root, filepath.FromSlash(rel)) }
	for i, m := range moves {
		err := os.MkdirAll(filepath.Dir(abs(m.to)), 0o755)
		if err == nil {
			err = os.Rename(abs(m.from), abs(m.to))
		}
		if err == nil {
			continue
		}
		for _, done := range slices.Backward(moves[:i]) {
			if undoErr := os.Rename(abs(done.to), abs(done.from)); undoErr != nil {
				return fmt.Errorf("%s could not be moved (%w), and %s could not be put back: %v", m.from, err, done.to, undoErr)
			}
		}
		return fmt.Errorf("%s could not be moved, nothing was changed: %w", m.from, err)
	}
	return nil
}

// free insists that nothing is at the given path yet.
func (b *Board) free(rel string) error {
	if _, err := os.Lstat(filepath.Join(b.Root, filepath.FromSlash(rel))); err == nil {
		return fmt.Errorf("%s already exists", rel)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// tidy removes the directories at the given paths if they are empty. Git
// keeps no empty directories, so neither does kard.
func (b *Board) tidy(rels ...string) {
	for _, rel := range rels {
		_ = os.Remove(filepath.Join(b.Root, filepath.FromSlash(rel)))
	}
}

// ArchiveResult says what Archive or Restore did to one card.
type ArchiveResult struct {
	ID string `json:"id"`
	// Column is the column the card left, or came back to.
	Column string `json:"column"`
	Month  string `json:"month"`
	// Path is the card's folder in the archive, relative to the board root.
	Path string `json:"path"`
	// Moved lists every path that changed, old and new, for the commit.
	Moved []string `json:"-"`
}

// Archive moves finished cards into the archive, each with its activity
// and its files, into the folder of the given month (YYYY-MM). Without ids
// it takes every card in a column with done. Only finished cards are
// archived, whoever they belong to: archiving changes nothing about a card
// and takes it from nobody. All cards are archived, or none.
func (b *Board) Archive(ids []string, month string) ([]ArchiveResult, error) {
	if err := b.writable(); err != nil {
		return nil, err
	}
	if !monthRe.MatchString(month) {
		return nil, fmt.Errorf("%q is not a month in the form YYYY-MM", month)
	}
	var cards []*Card
	if len(ids) == 0 {
		for _, col := range b.Config.Columns {
			for _, c := range b.Cards {
				if col.Done && c.Column == col.ID {
					cards = append(cards, c)
				}
			}
		}
	}
	for _, id := range ids {
		c, err := b.one(id)
		if err != nil {
			return nil, err
		}
		if col, _ := b.Config.Column(c.Column); !col.Done {
			return nil, fmt.Errorf("card %s is in %s; only finished cards are archived, finish it first with `kard done %s`", c.ID, c.Column, c.ID)
		}
		if slices.Contains(cards, c) {
			return nil, fmt.Errorf("card %s is named twice", c.ID)
		}
		cards = append(cards, c)
	}

	// Work out everything before touching the disk.
	var results []ArchiveResult
	var moves []move
	for _, c := range cards {
		// With the same name twice on the board (E09) it is not clear
		// which card the activity and the files belong to.
		if _, err := b.one(c.ID); err != nil {
			return nil, err
		}
		dir := ArchivePath(month, c.ID)
		if a, ok := b.Archived(c.ID); ok {
			return nil, fmt.Errorf("a card %s is in the archive already (%s)", c.ID, a.Path)
		}
		if err := b.free(dir); err != nil {
			return nil, err
		}
		res := ArchiveResult{ID: c.ID, Column: c.Column, Month: month, Path: dir, Moved: []string{c.Path, dir}}
		moves = append(moves, move{c.Path, dir + "/" + archivedCard})
		if b.HasActivity(c.ID) {
			moves = append(moves, move{ActivityPath(c.ID), dir + "/" + archivedActivity})
			res.Moved = append(res.Moved, ActivityPath(c.ID))
		}
		if b.HasFiles(c.ID) {
			moves = append(moves, move{FilesPath(c.ID), dir + "/" + archivedFiles})
			res.Moved = append(res.Moved, FilesPath(c.ID))
		}
		results = append(results, res)
	}
	if err := b.moveAll(moves); err != nil {
		return nil, err
	}
	for _, r := range results {
		b.Cards = slices.DeleteFunc(b.Cards, func(c *Card) bool { return c.ID == r.ID })
		delete(b.activity, r.ID)
		delete(b.files, r.ID)
		b.archived[r.ID] = Archived{ID: r.ID, Month: r.Month, Path: r.Path}
	}
	b.tidy(ActivityDir, FilesDir)
	return results, nil
}

// Restore brings an archived card back to the board, with its activity and
// its files. column is where it goes; empty means the first column with
// done, where it came from.
func (b *Board) Restore(id, column string) (*ArchiveResult, error) {
	if err := b.writable(); err != nil {
		return nil, err
	}
	id = strings.TrimSuffix(id, ".md")
	a, ok := b.Archived(id)
	if !ok {
		if c, onBoard := b.Card(id); onBoard {
			return nil, fmt.Errorf("card %s is on the board, in %s", c.ID, c.Column)
		}
		return nil, fmt.Errorf("no card %q in the archive of board %s", id, b.Config.ID)
	}
	if c, onBoard := b.Card(id); onBoard {
		return nil, fmt.Errorf("a card %s is on the board already (%s); rename one of the two first", id, c.Path)
	}
	if column == "" {
		col, ok := b.Config.FirstDone()
		if !ok {
			return nil, fmt.Errorf("board %s has no column with done: true; name the column the card should go to", b.Config.ID)
		}
		column = col.ID
	}
	col, err := b.column(column)
	if err != nil {
		return nil, err
	}

	res := &ArchiveResult{ID: id, Column: col.ID, Month: a.Month, Path: a.Path}
	cardPath := col.ID + "/" + id + ".md"
	moves := []move{{a.Path + "/" + archivedCard, cardPath}}
	res.Moved = []string{a.Path, cardPath}
	dir := filepath.Join(b.Root, filepath.FromSlash(a.Path))
	if isFile(filepath.Join(dir, archivedActivity)) {
		moves = append(moves, move{a.Path + "/" + archivedActivity, ActivityPath(id)})
		res.Moved = append(res.Moved, ActivityPath(id))
	}
	if exists(filepath.Join(dir, archivedFiles)) {
		moves = append(moves, move{a.Path + "/" + archivedFiles, FilesPath(id)})
		res.Moved = append(res.Moved, FilesPath(id))
	}
	for _, m := range moves {
		if err := b.free(m.to); err != nil {
			return nil, err
		}
	}
	if err := b.moveAll(moves); err != nil {
		return nil, err
	}
	b.tidy(a.Path, ArchiveDir+"/"+a.Month, ArchiveDir)
	delete(b.archived, id)
	if _, err := b.readCard(col, id+".md"); err != nil {
		return res, err
	}
	// What came back with the card is read as the board has it now.
	if data, err := os.ReadFile(filepath.Join(b.Root, filepath.FromSlash(ActivityPath(id)))); err == nil {
		list, _ := ParseActivity(string(data))
		b.activity[id] = &Activity{Card: id, Path: ActivityPath(id), Entries: list}
	}
	if list, err := os.ReadDir(filepath.Join(b.Root, FilesDir, id)); err == nil {
		for _, e := range list {
			if strings.HasPrefix(e.Name(), ".") || !e.Type().IsRegular() {
				continue
			}
			if info, err := e.Info(); err == nil {
				b.files[id] = append(b.files[id], fileOf(id, e.Name(), info.Size()))
			}
		}
	}
	return res, nil
}
