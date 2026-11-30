package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dvpnk/kardboard/internal/board"
	"github.com/dvpnk/kardboard/internal/gitsync"
	"github.com/dvpnk/kardboard/internal/people"
)

// printFiles prints the files of a card below its text.
func (a *app) printFiles(files []board.File) {
	if len(files) == 0 {
		return
	}
	fmt.Fprintf(a.out, "\nFiles (%d)\n", len(files))
	for _, f := range files {
		fmt.Fprintf(a.out, "  %s  (%s)\n", f.Path, board.FormatSize(f.Size))
	}
}

// printFilesResult prints what kard attach or kard detach did.
func (a *app) printFilesResult(res *gitsync.FilesResult, verb string, err error) error {
	// Files that are committed but not pushed are still printed; the error
	// then says what is left to do.
	if a.asJSON {
		if jsonErr := a.printJSON(res); jsonErr != nil {
			return jsonErr
		}
		return err
	}
	paths := make([]string, len(res.Files))
	for i, f := range res.Files {
		paths[i] = f.Path
	}
	fmt.Fprintf(a.out, "%s: %s %s%s\n", res.Card, verb, strings.Join(paths, ", "), gitNote(res.Outcome))
	return err
}

func (a *app) attachCmd() *cobra.Command {
	var opt board.AttachOptions
	cmd := &cobra.Command{
		Use:   "attach <card> <file>...",
		Short: "Attach files to a card: screenshots, logs, anything",
		Long: `Attach files to a card. They are copied into files/<card>/ next to the
columns; whatever lies in that folder belongs to the card. The card's own
file stays untouched, and anyone may attach to any card. On boards with
sync: commit or push it is one commit "attach <card>: <names>".

A file never replaces one of the same name. kard show lists a card's
files; with --json each has a "link", the path to write in a Markdown
link in the card's text or in a comment: ![Shot](../files/<card>/shot.png).

A board is a Git repository, which keeps every version of every file. So
a file over 5 MB needs --force.`,
		Example: `  kard attach login-fails-with-umlauts screenshot.png
  kard attach login-fails-with-umlauts screenshot.png console.log --json`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			ctx := context.Background()
			b, err := a.loadValid()
			if err != nil {
				return err
			}
			if b, err = gitsync.Prepare(ctx, b); err != nil {
				return err
			}
			res, err := gitsync.Attach(ctx, b, args[0], args[1:], opt)
			if res == nil {
				return err
			}
			return a.printFilesResult(res, "attached", err)
		},
	}
	cmd.Flags().BoolVar(&opt.Force, "force", false, "also attach a file over 5 MB")
	return cmd
}

func (a *app) detachCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "detach <card> <file>...",
		Short: "Remove files from a card",
		Long: `Remove files from a card, named as kard show lists them. On boards with
sync: commit or push it is one commit "detach <card>: <names>", and Git
still has what was removed. A card assigned to someone else needs --force,
as with any other change.`,
		Example: `  kard detach login-fails-with-umlauts screenshot.png`,
		Args:    cobra.MinimumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			ctx := context.Background()
			b, err := a.loadValid()
			if err != nil {
				return err
			}
			if b, err = gitsync.Prepare(ctx, b); err != nil {
				return err
			}
			// Who one is matters only for a card that belongs to someone.
			me, userErr := people.Me(b.Root)
			res, err := gitsync.Detach(ctx, b, args[0], args[1:], board.DetachOptions{User: me.Name, Force: force})
			if res == nil {
				if errors.Is(err, board.ErrNeedUser) && userErr != nil {
					return fmt.Errorf("card %s is assigned to someone, so kard must know who you are: %w", args[0], userErr)
				}
				return err
			}
			return a.printFilesResult(res, "detached", err)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "also detach from a card assigned to someone else")
	return cmd
}
