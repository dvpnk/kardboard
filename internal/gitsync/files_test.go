package gitsync

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dvpnk/kardboard/internal/board"
)

// outside writes a file that is not on the board, to be attached.
func outside(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, name, content)
	return filepath.Join(dir, name)
}

func TestAttachAndDetachOnBoardWithoutSync(t *testing.T) {
	root := repo(t, ModeNone)
	res, err := Attach(ctx, load(t, root), "a", []string{outside(t, "shot.png", "png")}, board.AttachOptions{})
	if err != nil || res.Commit != "" || res.Card != "a" || res.Files[0].Path != "files/a/shot.png" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if _, err := Detach(ctx, load(t, root), "a", []string{"shot.png"}, board.DetachOptions{}); err != nil {
		t.Fatal(err)
	}
	if isFile(root, "files/a/shot.png") || len(subjects(t, root, "HEAD")) != 1 {
		t.Error("expected no file and no commit")
	}
}

func TestAttachAndDetachAreOneCommitEach(t *testing.T) {
	root := repo(t, ModeCommit)
	write(t, root, "backlog/b.md", "# B\n\nchanged\n")
	res, err := Attach(ctx, load(t, root), "a", []string{outside(t, "shot.png", "png"), outside(t, "console.log", "x")}, board.AttachOptions{})
	if err != nil || res.Commit == "" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if got := run(t, root, "show", "--name-only", "--format=%s", "HEAD"); got != "attach a: shot.png, console.log\n\nfiles/a/console.log\nfiles/a/shot.png" {
		t.Errorf("commit = %q", got)
	}

	// A file with changes is not detached: Git would not have them.
	write(t, root, "files/a/console.log", "changed")
	if _, err := Detach(ctx, load(t, root), "a", []string{"console.log"}, board.DetachOptions{}); err == nil || !strings.Contains(err.Error(), "not committed yet") {
		t.Fatalf("err = %v", err)
	}
	run(t, root, "checkout", "--", "files/a/console.log")

	if _, err := Detach(ctx, load(t, root), "a", []string{"console.log"}, board.DetachOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := run(t, root, "show", "--name-status", "--format=%s", "HEAD"); got != "detach a: console.log\n\nD\tfiles/a/console.log" {
		t.Errorf("commit = %q", got)
	}
	if got := run(t, root, "status", "--porcelain"); got != "M backlog/b.md" {
		t.Errorf("status = %q, want only the other card's change", got)
	}
}

func TestFailedAttachCommitLeavesNoFile(t *testing.T) {
	root := repo(t, ModeCommit)
	write(t, root, ".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(root, ".git", "hooks", "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Attach(ctx, load(t, root), "a", []string{outside(t, "shot.png", "png")}, board.AttachOptions{})
	if err == nil || !strings.Contains(err.Error(), "nothing was attached") {
		t.Fatalf("err = %v", err)
	}
	if got := run(t, root, "status", "--porcelain"); got != "" || isFile(root, "files/a/shot.png") {
		t.Errorf("status = %q", got)
	}
}

func TestAttachReachesTheOthers(t *testing.T) {
	arnold, sly := team(t)
	ab := load(t, arnold) // read before Sly's change arrives, and not prepared
	if _, err := Attach(ctx, load(t, sly), "a", []string{outside(t, "sly.png", "png")}, board.AttachOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err := Attach(ctx, ab, "a", []string{outside(t, "arnold.png", "png")}, board.AttachOptions{})
	if err != nil || !res.Pushed {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if !isFile(arnold, "files/a/sly.png") || !isFile(arnold, "files/a/arnold.png") {
		t.Error("arnold does not have both files")
	}
	if got := subjects(t, arnold, "origin/main"); !slices.Equal(got, []string{"attach a: arnold.png", "attach a: sly.png", "start"}) {
		t.Errorf("remote = %q", got)
	}
}

func TestAttachTheSameNameByBothIsTakenBack(t *testing.T) {
	arnold, sly := team(t)
	ab := load(t, arnold)
	if _, err := Attach(ctx, load(t, sly), "a", []string{outside(t, "shot.png", "sly's")}, board.AttachOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err := Attach(ctx, ab, "a", []string{outside(t, "shot.png", "arnold's")}, board.AttachOptions{})
	var conflict *ConflictError
	if !errors.As(err, &conflict) || res != nil || conflict.Column != "backlog" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if got := run(t, arnold, "show", "HEAD:files/a/shot.png"); got != "sly's" {
		t.Errorf("arnold has %q, want sly's file", got)
	}
	if got := run(t, arnold, "status", "--porcelain", "--branch"); got != "## main...origin/main" {
		t.Errorf("status = %q, want clean and level with the remote", got)
	}
}

func TestRenameCommitsTheFiles(t *testing.T) {
	root := repo(t, ModeCommit)
	if _, err := Attach(ctx, load(t, root), "a", []string{outside(t, "shot.png", "png")}, board.AttachOptions{}); err != nil {
		t.Fatal(err)
	}
	res, out, err := Rename(ctx, load(t, root), "a", "alpha", board.RenameOptions{})
	if err != nil || out.Commit == "" || res.NewFiles != "files/alpha" {
		t.Fatalf("res %+v, out %+v, err %v", res, out, err)
	}
	if got := run(t, root, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want everything in the commit", got)
	}
	if got := run(t, root, "show", "--name-status", "--format=", "-M", "HEAD"); !strings.Contains(got, "files/a/shot.png\tfiles/alpha/shot.png") {
		t.Errorf("commit holds %q", got)
	}

	// A file with changes stops the rename.
	write(t, root, "files/alpha/shot.png", "changed")
	if _, _, err := Rename(ctx, load(t, root), "alpha", "beta", board.RenameOptions{}); err == nil || !strings.Contains(err.Error(), "files/alpha/shot.png has changes") {
		t.Errorf("err = %v", err)
	}
}
