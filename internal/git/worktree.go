package git

import "strings"

// Worktree is a checkout registered with the repository.
type Worktree struct {
	Path, Branch string
}

// Worktrees lists registered checkouts, including the main working tree.
func (r Repo) Worktrees() ([]Worktree, error) {
	out, err := r.run("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var trees []Worktree
	var tree Worktree
	for _, field := range strings.Split(string(out), "\x00") {
		switch {
		case field == "":
			if tree.Path != "" {
				trees = append(trees, tree)
				tree = Worktree{}
			}
		case strings.HasPrefix(field, "worktree "):
			tree.Path = strings.TrimPrefix(field, "worktree ")
		case strings.HasPrefix(field, "branch refs/heads/"):
			tree.Branch = strings.TrimPrefix(field, "branch refs/heads/")
		}
	}
	return trees, nil
}
