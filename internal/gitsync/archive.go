package gitsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dvpnk/kardboard/internal/board"
)

// ArchiveOutcome is what Archive or Restore did.
type ArchiveOutcome struct {
	Cards []board.ArchiveResult `json:"cards"`
	Outcome
}

// archiveMessages returns the commit messages for archived cards: one card
// is named in the subject, several are counted there and named below.
func archiveMessages(cards []board.ArchiveResult) []string {
	if len(cards) == 1 {
		return []string{"archive " + cards[0].ID}
	}
	out := []string{fmt.Sprintf("archive %d cards", len(cards))}
	for _, c := range cards {
		out = append(out, "archive "+c.ID)
	}
	return out
}

// Archive moves finished cards into the archive and does what the board's
// sync mode asks for. With sync: commit or push it is one commit, however
// many cards it takes. None of them, nor their activity or files, may have
// changes waiting to be committed. If the commit cannot be made,
// everything is put back. As with Change, a *PushError comes together with
// a result.
func Archive(ctx context.Context, b *board.Board, ids []string, month string) (*ArchiveOutcome, error) {
	if b.Config == nil || b.Config.Sync == ModeNone {
		cards, err := b.Archive(ids, month)
		if err != nil {
			return nil, err
		}
		out := &ArchiveOutcome{Cards: cards}
		if len(cards) > 0 {
			out.Branch = SideBranch(ctx, b)
		}
		return out, nil
	}
	if err := ready(ctx, b); err != nil {
		return nil, err
	}
	// Whatever may move must be committed: cheap to ask for all finished
	// cards, with what belongs to them.
	var paths []string
	for _, c := range b.Cards {
		if col, _ := b.Config.Column(c.Column); !col.Done {
			continue
		}
		paths = append(paths, c.Path)
		if b.HasActivity(c.ID) {
			paths = append(paths, board.ActivityPath(c.ID))
		}
		if b.HasFiles(c.ID) {
			paths = append(paths, board.FilesPath(c.ID))
		}
	}
	lctx, cancel := local(ctx)
	defer cancel()
	if err := committed(lctx, b.Root, paths); err != nil {
		return nil, err
	}

	cards, err := b.Archive(ids, month)
	if err != nil {
		return nil, err
	}
	out := &ArchiveOutcome{Cards: cards}
	if len(cards) == 0 {
		return out, nil
	}
	return finishArchive(ctx, b, out, archiveMessages(cards), "archived")
}

// Restore brings an archived card back to the board and does what the
// board's sync mode asks for: with sync: commit or push one commit
// "restore <card>".
func Restore(ctx context.Context, b *board.Board, id, column string) (*ArchiveOutcome, error) {
	if b.Config == nil || b.Config.Sync == ModeNone {
		res, err := b.Restore(id, column)
		if err != nil {
			return nil, err
		}
		return &ArchiveOutcome{Cards: []board.ArchiveResult{*res}, Outcome: Outcome{Branch: SideBranch(ctx, b)}}, nil
	}
	if err := ready(ctx, b); err != nil {
		return nil, err
	}
	lctx, cancel := local(ctx)
	defer cancel()
	if a, ok := b.Archived(id); ok {
		if err := committed(lctx, b.Root, []string{a.Path}); err != nil {
			return nil, err
		}
	}
	res, err := b.Restore(id, column)
	if err != nil {
		return nil, err
	}
	out := &ArchiveOutcome{Cards: []board.ArchiveResult{*res}}
	return finishArchive(ctx, b, out, []string{"restore " + res.ID}, "restored")
}

// committed insists that none of the paths has changes waiting to be
// committed.
func committed(ctx context.Context, root string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	changed, err := dirty(ctx, root, paths...)
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return fmt.Errorf("%s has changes that are not committed yet; commit them first", strings.Join(changed, ", "))
	}
	return nil
}

// finishArchive commits what Archive or Restore moved and, on boards with
// sync: push, pushes it. If the commit fails, the files go back to where
// the last commit has them.
func finishArchive(ctx context.Context, b *board.Board, out *ArchiveOutcome, messages []string, done string) (*ArchiveOutcome, error) {
	lctx, cancel := local(ctx)
	defer cancel()
	var paths []string
	for _, c := range out.Cards {
		paths = append(paths, c.Moved...)
	}
	if err := commit(lctx, b.Root, messages, paths...); err != nil {
		if undoErr := undoMoves(lctx, b.Root, paths); undoErr != nil {
			return nil, fmt.Errorf("git commit failed (%w), and the cards could not be put back: %v", err, undoErr)
		}
		return nil, fmt.Errorf("nothing was %s, because git commit failed: %w", done, err)
	}
	out.Commit = head(lctx, b.Root)
	if b.Config.Sync == ModePush {
		if err := push(ctx, b.Root, out.Cards[0].ID); err != nil {
			var pe *PushError
			if errors.As(err, &pe) {
				return out, err
			}
			return nil, err
		}
		out.Commit, out.Pushed = head(lctx, b.Root), true
	}
	return out, nil
}

// undoMoves puts the given paths back as the last commit has them: what
// that commit knows is restored, what it does not know is removed.
func undoMoves(ctx context.Context, root string, paths []string) error {
	_, _ = git(ctx, root, append([]string{"reset", "--quiet", "--"}, paths...)...)
	var known []string
	for _, p := range paths {
		if out, err := git(ctx, root, "ls-tree", "-r", "--name-only", "HEAD", "--", p); err == nil && strings.TrimSpace(out) != "" {
			known = append(known, p)
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			return err
		}
	}
	if len(known) == 0 {
		return nil
	}
	_, err := git(ctx, root, append([]string{"checkout", "--quiet", "HEAD", "--"}, known...)...)
	return err
}
