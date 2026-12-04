package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGitHistoryOpensCommitDiff(t *testing.T) {
	dir, rel, committed, working := diffRepo(t)
	renamed := "src/test/renamed file.txt"
	runGit(t, dir, "branch", "before-rename")
	if err := os.MkdirAll(filepath.Join(dir, "src", "test"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Move the committed contents first so the rename is unambiguous.
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(committed), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "mv", rel, renamed)
	runGit(t, dir, "-c", "commit.gpgsign=false", "commit", "-qm", "rename file")
	if err := os.WriteFile(filepath.Join(dir, renamed), []byte(working), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(defaultState)
	a.OpenProject(dir)
	a.showBottom = true
	a.showSidebar = false
	tt := ui.NewTester(a.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("Git"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("rename file") || !tt.HasText(filepath.Base(renamed)) {
		t.Fatalf("history did not render the commit and changed file: %+v", a.git.history)
	}
	click(t, tt, "before-rename")
	if tt.HasText("rename file") || !tt.HasText(rel) {
		t.Fatal("branch did not filter the history or update its changed files")
	}
	click(t, tt, "All branches and tags")
	click(t, tt, "src/test")
	if tt.HasText(filepath.Base(renamed)) {
		t.Fatal("collapsed folder still shows its file")
	}
	click(t, tt, "src/test")
	if err := tt.Click("Open diff for " + renamed); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := a.tabs[a.active]
	if got.diff == nil || got.diffCommit == "" || got.diff.Old.String() != committed || got.diff.New.String() != committed {
		t.Fatalf("wrong historical diff: %+v", got)
	}
	if !tt.HasText("Split") || !tt.HasText("Unified") {
		t.Fatal("history diff did not open in the editor diff viewer")
	}
}
