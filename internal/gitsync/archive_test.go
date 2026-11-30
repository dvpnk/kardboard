package gitsync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dvpnk/kardboard/internal/board"
)

// finished moves both cards of the test board to done, card a with an
// activity and a file.
func finished(t *testing.T, root string) {
	t.Helper()
	if _, err := AddEntry(ctx, load(t, root), "a", comment("arnold", "Hi.")); err != nil {
		t.Fatal(err)
	}
	if _, err := Attach(ctx, load(t, root), "a", []string{outside(t, "shot.png", "png")}, board.AttachOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if _, err := Change(ctx, load(t, root), id, board.Change{Column: "done"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArchiveOnBoardWithoutSync(t *testing.T) {
	root := repo(t, ModeNone)
	finished(t, root)
	res, err := Archive(ctx, load(t, root), nil, "2026-11")
	if err != nil || len(res.Cards) != 2 || res.Commit != "" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if !isFile(root, "archive/2026-11/a/files/shot.png") || len(subjects(t, root, "HEAD")) != 1 {
		t.Error("expected the files in the archive and no commit")
	}
}

func TestArchiveAndRestoreAreOneCommitEach(t *testing.T) {
	root := repo(t, ModeCommit)
	finished(t, root)
	before := len(subjects(t, root, "HEAD"))

	res, err := Archive(ctx, load(t, root), nil, "2026-11")
	if err != nil || res.Commit == "" || len(res.Cards) != 2 {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if got := subjects(t, root, "HEAD"); len(got) != before+1 || got[0] != "archive 2 cards" {
		t.Errorf("history = %q", got)
	}
	if got := run(t, root, "log", "-1", "--format=%b"); got != "archive a\narchive b" {
		t.Errorf("body = %q", got)
	}
	// Git sees the files as moved, so their history stays with them.
	moved := run(t, root, "show", "--name-status", "--format=", "-M", "HEAD")
	for _, want := range []string{
		"done/a.md\tarchive/2026-11/a/card.md",
		"activity/a.md\tarchive/2026-11/a/activity.md",
		"files/a/shot.png\tarchive/2026-11/a/files/shot.png",
		"done/b.md\tarchive/2026-11/b/card.md",
	} {
		if !strings.Contains(moved, want) {
			t.Errorf("commit lacks %q:\n%s", want, moved)
		}
	}
	if got := run(t, root, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q", got)
	}

	// Nothing finished is left: no commit.
	if res, err = Archive(ctx, load(t, root), nil, "2026-11"); err != nil || len(res.Cards) != 0 || res.Commit != "" {
		t.Errorf("res %+v, err %v", res, err)
	}

	back, err := Restore(ctx, load(t, root), "a", "")
	if err != nil || back.Commit == "" {
		t.Fatalf("res %+v, err %v", back, err)
	}
	if got := subjects(t, root, "HEAD"); got[0] != "restore a" {
		t.Errorf("history = %q", got)
	}
	if got := run(t, root, "status", "--porcelain"); got != "" || !isFile(root, "done/a.md") || !isFile(root, "files/a/shot.png") || isFile(root, "archive/2026-11/a/card.md") {
		t.Errorf("status = %q, or the card is not back", got)
	}
	// One card: it is named in the subject.
	if _, err := Archive(ctx, load(t, root), []string{"a"}, "2026-12"); err != nil {
		t.Fatal(err)
	}
	if got := subjects(t, root, "HEAD"); got[0] != "archive a" {
		t.Errorf("history = %q", got)
	}
}

func TestArchiveRefusedWhileSomethingIsNotCommitted(t *testing.T) {
	root := repo(t, ModeCommit)
	finished(t, root)
	write(t, root, "activity/a.md", "changed\n")
	if _, err := Archive(ctx, load(t, root), nil, "2026-11"); err == nil || !strings.Contains(err.Error(), "activity/a.md has changes") {
		t.Fatalf("err = %v", err)
	}
	if !isFile(root, "done/a.md") || isFile(root, "archive/2026-11/b/card.md") {
		t.Error("something was archived all the same")
	}
}

func TestFailedArchiveCommitPutsEverythingBack(t *testing.T) {
	root := repo(t, ModeCommit)
	finished(t, root)
	write(t, root, ".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(root, ".git", "hooks", "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Archive(ctx, load(t, root), nil, "2026-11")
	if err == nil || !strings.Contains(err.Error(), "nothing was archived") {
		t.Fatalf("err = %v", err)
	}
	if got := run(t, root, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q", got)
	}
	for _, rel := range []string{"done/a.md", "done/b.md", "activity/a.md", "files/a/shot.png"} {
		if !isFile(root, rel) {
			t.Errorf("%s is not back", rel)
		}
	}
	if isFile(root, "archive/2026-11/a/card.md") {
		t.Error("the archive was left behind")
	}
}

func TestArchiveReachesTheOthers(t *testing.T) {
	arnold, sly := team(t)
	if _, err := Change(ctx, load(t, arnold), "a", board.Change{Column: "done"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(ctx, load(t, sly)); err != nil {
		t.Fatal(err)
	}
	ab := load(t, arnold) // read before Sly's comment arrives, and not prepared
	if _, err := AddEntry(ctx, load(t, sly), "b", comment("sly", "On another card.")); err != nil {
		t.Fatal(err)
	}
	res, err := Archive(ctx, ab, nil, "2026-11")
	if err != nil || !res.Pushed {
		t.Fatalf("res %+v, err %v", res, err)
	}
	if got := subjects(t, arnold, "origin/main"); !slices.Equal(got[:2], []string{"archive a", "comment b"}) {
		t.Errorf("remote = %q", got)
	}
	if _, err := Sync(ctx, load(t, sly)); err != nil {
		t.Fatal(err)
	}
	if !isFile(sly, "archive/2026-11/a/card.md") || isFile(sly, "done/a.md") {
		t.Error("sly does not have the archive")
	}
}
