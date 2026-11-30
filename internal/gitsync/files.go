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

// FilesResult is what Attach or Detach did.
type FilesResult struct {
	Card string `json:"card"`
	// Files are the files that were attached or detached.
	Files []board.File `json:"files"`
	Outcome
}

func fileNames(files []board.File) string {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name
	}
	return strings.Join(names, ", ")
}

func filePaths(files []board.File) []string {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return paths
}

// Attach copies files into the folder of a card's files and does what the
// board's sync mode asks for. With sync: commit or push it is one commit
// "attach <card>: <names>" that holds only these files. If the commit
// cannot be made, the files are taken out again. As with Change, a
// *PushError comes together with a result.
func Attach(ctx context.Context, b *board.Board, id string, sources []string, opt board.AttachOptions) (*FilesResult, error) {
	sync := b.Config != nil && b.Config.Sync != ModeNone
	if sync {
		if err := ready(ctx, b); err != nil {
			return nil, err
		}
	}
	files, err := b.Attach(id, sources, opt)
	if err != nil {
		return nil, err
	}
	c, _ := b.Card(id)
	res := &FilesResult{Card: c.ID, Files: files}
	if !sync {
		res.Branch = SideBranch(ctx, b)
		return res, nil
	}

	lctx, cancel := local(ctx)
	defer cancel()
	paths := filePaths(files)
	if err := commit(lctx, b.Root, []string{fmt.Sprintf("attach %s: %s", c.ID, fileNames(files))}, paths...); err != nil {
		_, _ = git(lctx, b.Root, append([]string{"reset", "--quiet", "--"}, paths...)...)
		for _, p := range paths {
			_ = os.Remove(filepath.Join(b.Root, filepath.FromSlash(p)))
		}
		_ = os.Remove(filepath.Join(b.Root, filepath.FromSlash(board.FilesPath(c.ID))))
		return nil, fmt.Errorf("nothing was attached, because git commit failed: %w", err)
	}
	res.Commit = head(lctx, b.Root)
	return pushed(res, pushFiles(ctx, b, res))
}

// Detach removes files from a card and does what the board's sync mode
// asks for. With sync: commit or push it is one commit
// "detach <card>: <names>". The files must not have changes waiting to be
// committed; Git then still has what is removed. If the commit cannot be
// made, the files are put back.
func Detach(ctx context.Context, b *board.Board, id string, names []string, opt board.DetachOptions) (*FilesResult, error) {
	sync := b.Config != nil && b.Config.Sync != ModeNone
	lctx, cancel := local(ctx)
	defer cancel()
	c, ok := b.Card(id)
	if sync {
		if err := ready(ctx, b); err != nil {
			return nil, err
		}
		if ok && b.HasFiles(c.ID) {
			changed, err := dirty(lctx, b.Root, board.FilesPath(c.ID))
			if err != nil {
				return nil, err
			}
			if len(changed) > 0 {
				return nil, fmt.Errorf("%s has changes that are not committed yet; commit them first", strings.Join(changed, ", "))
			}
		}
	}
	files, err := b.Detach(id, names, opt)
	if err != nil {
		if sync && ok {
			// A file that could not be removed leaves the others gone: put
			// back what the last commit has.
			_, _ = git(lctx, b.Root, "checkout", "--quiet", "HEAD", "--", board.FilesPath(c.ID))
		}
		return nil, err
	}
	res := &FilesResult{Card: c.ID, Files: files}
	if !sync {
		res.Branch = SideBranch(ctx, b)
		return res, nil
	}

	paths := filePaths(files)
	if err := commit(lctx, b.Root, []string{fmt.Sprintf("detach %s: %s", c.ID, fileNames(files))}, paths...); err != nil {
		if _, undoErr := git(lctx, b.Root, append([]string{"checkout", "--quiet", "HEAD", "--"}, paths...)...); undoErr != nil {
			return nil, fmt.Errorf("git commit failed (%w), and the files could not be put back: %v", err, undoErr)
		}
		return nil, fmt.Errorf("nothing was detached, because git commit failed: %w", err)
	}
	res.Commit = head(lctx, b.Root)
	return pushed(res, pushFiles(ctx, b, res))
}

// pushed returns the result together with a *PushError, which says the
// commit is made but not on the remote, and no result with any other error.
func pushed(res *FilesResult, err error) (*FilesResult, error) {
	var pe *PushError
	if err != nil && !errors.As(err, &pe) {
		return nil, err
	}
	return res, err
}

// pushFiles sends the commit of an Attach or Detach on boards with sync:
// push. If someone else did something to the same file meanwhile, or the
// card is gone, the own commit is taken back and a *ConflictError says so.
func pushFiles(ctx context.Context, b *board.Board, res *FilesResult) error {
	if b.Config.Sync != ModePush {
		return nil
	}
	err := pushEntry(ctx, b.Root, res.Card)
	if errors.Is(err, errEntryConflict) {
		ce := &ConflictError{Card: res.Card}
		if fresh, loadErr := board.Load(b.Root); loadErr == nil && fresh.Config != nil {
			if c, ok := fresh.Card(res.Card); ok {
				ce.Column = c.Column
			}
		}
		return ce
	}
	if err != nil {
		return err
	}
	lctx, cancel := local(ctx)
	defer cancel()
	res.Commit, res.Pushed = head(lctx, b.Root), true
	return nil
}
