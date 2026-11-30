package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachAndDetach(t *testing.T) {
	asUser(t, "arnold")
	root := syncRepo(t, "commit")
	dir := t.TempDir()
	shot, log := filepath.Join(dir, "shot.png"), filepath.Join(dir, "console.log")
	for path, content := range map[string]string{shot: "png", log: "line\n"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// export-as-pdf is Sly's card: anyone may attach to it.
	code, out, errOut := kard(t, "attach", "export-as-pdf", shot, log, "-C", root)
	if code != ExitOK || !strings.HasPrefix(out, "export-as-pdf: attached files/export-as-pdf/shot.png, files/export-as-pdf/console.log  (commit ") {
		t.Fatalf("attach: code %d, out %q, err %q", code, out, errOut)
	}
	code, out, _ = kard(t, "show", "export-as-pdf", "-C", root)
	if code != ExitOK || !strings.Contains(out, "\nFiles (2)\n  files/export-as-pdf/console.log  (5 B)\n  files/export-as-pdf/shot.png  (3 B)\n") {
		t.Errorf("show: %s", out)
	}
	_, out, _ = kard(t, "show", "export-as-pdf", "--json", "-C", root)
	var shown struct {
		Files []struct {
			Name, Path, Link string
			Size             int64
		}
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(shown.Files) != 2 || shown.Files[1].Path != "files/export-as-pdf/shot.png" || shown.Files[1].Link != "../files/export-as-pdf/shot.png" || shown.Files[1].Size != 3 {
		t.Errorf("files = %+v", shown.Files)
	}
	// A card without files says so with an empty list.
	if _, out, _ = kard(t, "show", "offline-mode", "--json", "-C", root); !strings.Contains(out, `"files": []`) {
		t.Errorf("show: %s", out)
	}

	// Taking something off Sly's card is a change of it.
	code, _, errOut = kard(t, "detach", "export-as-pdf", "console.log", "-C", root)
	if code != ExitViolation || !strings.Contains(errOut, "assigned to sly (--force does it anyway)") {
		t.Errorf("detach: code %d, err %q", code, errOut)
	}
	code, out, errOut = kard(t, "detach", "export-as-pdf", "console.log", "-C", root, "--force", "--json")
	if code != ExitOK || !strings.Contains(out, `"name": "console.log"`) || !strings.Contains(out, `"commit": "`) {
		t.Errorf("detach: code %d, out %q, err %q", code, out, errOut)
	}

	// The folder follows the card when it is renamed.
	if code, _, errOut = kard(t, "rename", "export-as-pdf", "pdf-export", "-C", root, "--force"); code != ExitOK {
		t.Fatalf("rename: %q", errOut)
	}
	if !isFile(root, "files/pdf-export/shot.png") || isFile(root, "files/export-as-pdf/shot.png") {
		t.Error("the files did not follow the card")
	}
	if got := gitIn(t, root, "log", "--format=%s"); got != "rename export-as-pdf -> pdf-export\ndetach export-as-pdf: console.log\nattach export-as-pdf: shot.png, console.log\nstart" {
		t.Errorf("log = %q", got)
	}
	if got := gitIn(t, root, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q", got)
	}
	if code, out, _ = kard(t, "lint", "-C", root); code != ExitOK {
		t.Errorf("lint: %s", out)
	}
}

func TestAttachErrors(t *testing.T) {
	asUser(t, "arnold")
	root := copyOfExample(t)
	big := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(big, make([]byte, 5<<20+1), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"attach", "offline-mode"}, ExitUsage, "requires at least 2 arg"},
		{[]string{"attach", "offline-mode", "nope.png"}, ExitUsage, "cannot read nope.png"},
		{[]string{"attach", "nope", big}, ExitUsage, `no card "nope"`},
		{[]string{"attach", "offline-mode", big}, ExitViolation, "more than the 5.0 MB a board keeps well in Git (--force does it anyway)"},
		{[]string{"detach", "offline-mode", "nope.png"}, ExitUsage, `no file "nope.png"`},
	}
	for _, c := range cases {
		code, _, errOut := kard(t, append(c.args, "-C", root)...)
		if code != c.code || !strings.Contains(errOut, c.want) {
			t.Errorf("kard %v: code %d, err %q, want %q", c.args, code, errOut, c.want)
		}
	}
	if isFile(root, "files/offline-mode/big.bin") {
		t.Error("a refused file was attached")
	}
	if code, _, errOut := kard(t, "attach", "offline-mode", big, "--force", "-C", root); code != ExitOK || !isFile(root, "files/offline-mode/big.bin") {
		t.Errorf("forced: code %d, err %q", code, errOut)
	}

	// Files of a card that is gone are reported.
	if err := os.Rename(filepath.Join(root, "files", "offline-mode"), filepath.Join(root, "files", "gone")); err != nil {
		t.Fatal(err)
	}
	code, out, _ := kard(t, "lint", "-C", root)
	if code != ExitViolation || !strings.Contains(out, `files/gone: E14 files of card "gone", which is not on the board`) {
		t.Errorf("lint: code %d, out %q", code, out)
	}
}
