package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dvpnk/kardboard/internal/board"
	"github.com/dvpnk/kardboard/internal/gitsync"
)

func (a *app) archiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "archive [card]...",
		Short: "Move finished cards out of the way, into the archive",
		Long: `Move finished cards into the archive: without a card every card in a
column with done, with cards only those. Nothing is archived by itself.

Each card goes into a folder of its own under archive/<year-month>/, the
month being the one you archive in, together with its activity and its
files. On boards with sync: commit or push it is one commit.

An archived card is not on the board: kard list does not show it, and it
cannot be changed. Its name stays taken, and cards that depend on it still
see it as done. kard show and kard list --archived read it, kard restore
brings it back. To throw old months away, delete their folders.

Only finished cards are archived, whoever they belong to.`,
		Example: `  kard archive                    # everything that is done
  kard archive set-up-project
  kard list --archived`,
		RunE: func(_ *cobra.Command, args []string) error {
			ctx := context.Background()
			b, err := a.loadValid()
			if err != nil {
				return err
			}
			if b, err = gitsync.Prepare(ctx, b); err != nil {
				return err
			}
			res, err := gitsync.Archive(ctx, b, args, time.Now().Format("2006-01"))
			if res == nil {
				return err
			}
			return a.printArchived(res, "nothing to archive: no card is in a column with done", err,
				func(c board.ArchiveResult) string { return fmt.Sprintf("%s: %s -> %s", c.ID, c.Column, c.Path) })
		},
	}
}

func (a *app) restoreCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restore <card> [column]",
		Short: "Bring an archived card back to the board",
		Long: `Bring an archived card back to the board, with its activity and its
files. It goes to the first column with done, where it came from, or to
the column you name. On boards with sync: commit or push it is one commit
"restore <card>".`,
		Example: `  kard restore set-up-project
  kard restore set-up-project backlog`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			ctx := context.Background()
			b, err := a.loadValid()
			if err != nil {
				return err
			}
			if b, err = gitsync.Prepare(ctx, b); err != nil {
				return err
			}
			column := ""
			if len(args) == 2 {
				column = args[1]
			}
			res, err := gitsync.Restore(ctx, b, args[0], column)
			if res == nil {
				return err
			}
			return a.printArchived(res, "", err,
				func(c board.ArchiveResult) string { return fmt.Sprintf("%s: %s -> %s", c.ID, c.Path, c.Column) })
		},
	}
}

// printArchived prints what kard archive or kard restore did, a line per
// card.
func (a *app) printArchived(res *gitsync.ArchiveOutcome, none string, err error, line func(board.ArchiveResult) string) error {
	// Cards that are committed but not pushed are still printed; the error
	// then says what is left to do.
	if a.asJSON {
		if res.Cards == nil {
			res.Cards = []board.ArchiveResult{}
		}
		if jsonErr := a.printJSON(res); jsonErr != nil {
			return jsonErr
		}
		return err
	}
	if len(res.Cards) == 0 {
		fmt.Fprintln(a.out, none)
		return err
	}
	for i, c := range res.Cards {
		note := ""
		if i == len(res.Cards)-1 {
			note = gitNote(res.Outcome)
		}
		fmt.Fprintln(a.out, line(c)+note)
	}
	return err
}

// ── The archive in kard list and kard show ───────────────────────────────────

type archivedRow struct {
	board.Archived
	Title string `json:"title"`
}

// listArchived lists the cards in the archive, the newest month first.
func (a *app) listArchived() error {
	b, err := a.loadValid()
	if err != nil {
		return err
	}
	rows := []archivedRow{}
	for _, ar := range b.ArchivedCards() {
		row := archivedRow{Archived: ar, Title: ar.ID}
		if c, _, _, err := b.ReadArchived(ar.ID); err == nil {
			row.Title = c.Title
		}
		rows = append(rows, row)
	}
	if a.asJSON {
		return a.printJSON(struct {
			Board boardInfo     `json:"board"`
			Cards []archivedRow `json:"cards"`
		}{info(b), rows})
	}
	if len(rows) == 0 {
		fmt.Fprintln(a.out, "the archive is empty")
		return nil
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r.ID))
	}
	width = min(width, 40)
	for i, r := range rows {
		if i == 0 || rows[i-1].Month != r.Month {
			n := 0
			for _, other := range rows {
				if other.Month == r.Month {
					n++
				}
			}
			fmt.Fprintf(a.out, "%s (%d)\n", r.Month, n)
		}
		fmt.Fprintf(a.out, "    %-*s  %s\n", width, r.ID, r.Title)
	}
	return nil
}

// showArchived shows a card that is in the archive, as kard show does for
// one on the board.
func (a *app) showArchived(b *board.Board, id string) error {
	c, entries, files, err := b.ReadArchived(id)
	if err != nil {
		return err
	}
	ar, _ := b.Archived(id)
	if a.asJSON {
		res := showResult{Board: info(b), Card: c, Body: c.Body, Activity: entries, Files: files, Archived: ar.Month}
		if res.Activity == nil {
			res.Activity = []board.Entry{}
		}
		if res.Files == nil {
			res.Files = []board.File{}
		}
		return a.printJSON(res)
	}
	rows := [][2]string{{"path", c.Path}, {"archived", ar.Month}}
	for _, f := range b.Config.AllFields() {
		if v, has := c.Fields[f.Name]; has {
			rows = append(rows, [2]string{f.Name, formatValue(v)})
		}
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r[0]))
	}
	for _, r := range rows {
		fmt.Fprintf(a.out, "%-*s  %s\n", width+1, r[0]+":", r[1])
	}
	fmt.Fprintf(a.out, "\n%s\n", strings.Trim(c.Body, "\n"))
	a.printFiles(files)
	a.printActivity(entries)
	return nil
}
