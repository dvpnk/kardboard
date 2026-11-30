package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveAndRestore(t *testing.T) {
	asUser(t, "arnold")
	root := syncRepo(t, "commit")
	month := time.Now().Format("2006-01")
	dir := "archive/" + month + "/set-up-project"

	// set-up-project is done; give it something to take along.
	shot := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(shot, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"comment", "set-up-project", "All set."},
		{"attach", "set-up-project", shot},
	} {
		if code, _, errOut := kard(t, append(args, "-C", root)...); code != ExitOK {
			t.Fatalf("kard %v: %q", args, errOut)
		}
	}

	code, _, errOut := kard(t, "archive", "export-as-pdf", "-C", root)
	if code != ExitUsage || !strings.Contains(errOut, "only finished cards are archived") {
		t.Errorf("archive an open card: code %d, err %q", code, errOut)
	}

	code, out, errOut := kard(t, "archive", "-C", root)
	if code != ExitOK || !strings.HasPrefix(out, "set-up-project: done -> "+dir+"  (commit ") {
		t.Fatalf("archive: code %d, out %q, err %q", code, out, errOut)
	}
	for _, rel := range []string{dir + "/card.md", dir + "/activity.md", dir + "/files/shot.png"} {
		if !isFile(root, rel) {
			t.Errorf("%s is missing", rel)
		}
	}
	if code, out, _ = kard(t, "archive", "-C", root); code != ExitOK || out != "nothing to archive: no card is in a column with done\n" {
		t.Errorf("archive again: code %d, out %q", code, out)
	}

	// Off the board, but still to be read.
	if code, out, _ = kard(t, "list", "-C", root); code != ExitOK || strings.Contains(out, "set-up-project") || !strings.Contains(out, "Done (0)") {
		t.Errorf("list: %s", out)
	}
	if code, out, _ = kard(t, "list", "--archived", "-C", root); code != ExitOK || out != month+" (1)\n    set-up-project  Set up the project\n" {
		t.Errorf("list --archived: %q", out)
	}
	if code, out, _ = kard(t, "list", "--archived", "--json", "-C", root); code != ExitOK || !strings.Contains(out, `"month": "`+month+`"`) || !strings.Contains(out, `"title": "Set up the project"`) {
		t.Errorf("list --archived --json: %s", out)
	}
	if code, _, errOut = kard(t, "list", "--archived", "--mine", "-C", root); code != ExitUsage || !strings.Contains(errOut, "no other filter") {
		t.Errorf("list --archived --mine: code %d, err %q", code, errOut)
	}
	code, out, _ = kard(t, "show", "set-up-project", "-C", root)
	for _, want := range []string{"path:      " + dir + "/card.md", "archived:  " + month, "# Set up the project", "Files (1)\n  " + dir + "/files/shot.png", "All set."} {
		if code != ExitOK || !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	if code, out, _ = kard(t, "show", "set-up-project", "--json", "-C", root); code != ExitOK || !strings.Contains(out, `"archived": "`+month+`"`) || !strings.Contains(out, `"link": "files/shot.png"`) {
		t.Errorf("show --json: %s", out)
	}
	// It cannot be changed where it lies, and its name stays taken.
	code, _, errOut = kard(t, "comment", "set-up-project", "Too late.", "-C", root)
	if code != ExitUsage || !strings.Contains(errOut, "is in the archive") || !strings.Contains(errOut, "kard restore set-up-project") {
		t.Errorf("comment: code %d, err %q", code, errOut)
	}
	code, _, errOut = kard(t, "new", "Set up again", "--id", "set-up-project", "-C", root)
	if code != ExitUsage || !strings.Contains(errOut, "(in the archive)") {
		t.Errorf("new: code %d, err %q", code, errOut)
	}
	if code, out, _ = kard(t, "lint", "-C", root); code != ExitOK {
		t.Errorf("lint: %s", out)
	}

	code, out, errOut = kard(t, "restore", "set-up-project", "-C", root)
	if code != ExitOK || !strings.HasPrefix(out, "set-up-project: "+dir+" -> done  (commit ") {
		t.Fatalf("restore: code %d, out %q, err %q", code, out, errOut)
	}
	if !isFile(root, "done/set-up-project.md") || !isFile(root, "activity/set-up-project.md") || !isFile(root, "files/set-up-project/shot.png") || isFile(root, dir+"/card.md") {
		t.Error("the card is not back with everything")
	}
	if got := gitIn(t, root, "log", "--format=%s", "-2"); got != "restore set-up-project\narchive set-up-project" {
		t.Errorf("log = %q", got)
	}
	if got := gitIn(t, root, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q", got)
	}
	if code, out, _ = kard(t, "list", "--archived", "-C", root); code != ExitOK || out != "the archive is empty\n" {
		t.Errorf("list --archived: %q", out)
	}
}
