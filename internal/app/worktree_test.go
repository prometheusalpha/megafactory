package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPickerOpensWorktree(t *testing.T) {
	dir := refsGitRepo(t)
	other := filepath.Join(filepath.Dir(dir), "other tree")
	refsRunGit(t, dir, "worktree", "add", other, "feature")
	other, err := filepath.EvalSymlinks(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "worktree-only.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := refsTestApp(t, dir)
	a.openBranchPicker()
	p := a.git.picker
	trees, err := a.git.repo.Worktrees()
	if err != nil {
		t.Fatal(err)
	}
	p.worktrees = trees
	p.toggled = map[string]bool{"sec:worktrees": true}
	for _, item := range a.pickerItems(p) {
		if item.action == "worktree" && item.path == other {
			a.pickerChoose(p, item)
			if a.project != other {
				t.Fatalf("project = %q, want %q", a.project, other)
			}
			if _, err := os.ReadFile(filepath.Join(a.project, "worktree-only.txt")); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("worktree not listed")
}
