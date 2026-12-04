package git

import (
	"fmt"
	"strconv"
	"strings"
)

type Commit struct {
	Hash, Short, Refs, Subject, Author, Date, Body string
	Parents                                        []string
}

func (r Repo) History(limit int, ref string) ([]Commit, error) {
	args := []string{"log", "--topo-order", "--no-show-signature", "--no-notes",
		"--decorate=short", "--max-count=" + strconv.Itoa(limit),
		"-z", "--format=%H%x00%h%x00%P%x00%D%x00%s%x00%an%x00%as%x00%b"}
	if ref == "" {
		args = append(args, "--exclude=refs/stash", "--all")
	} else {
		args = append(args, "--end-of-options", ref)
	}
	out, err := r.run(append(args, "--")...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields)%8 != 0 {
		return nil, fmt.Errorf("unexpected Git log output")
	}
	commits := make([]Commit, 0, len(fields)/8)
	for i := 0; i < len(fields); i += 8 {
		commits = append(commits, Commit{
			Hash: fields[i], Short: fields[i+1], Parents: strings.Fields(fields[i+2]),
			Refs: fields[i+3], Subject: fields[i+4], Author: fields[i+5], Date: fields[i+6], Body: strings.TrimSpace(fields[i+7]),
		})
	}
	return commits, nil
}

type CommitFile struct {
	Code, Before, After string
}

func (f CommitFile) Path() string {
	if f.After != "" {
		return f.After
	}
	return f.Before
}

func (c Commit) Parent() string {
	if len(c.Parents) == 0 {
		return ""
	}
	return c.Parents[0]
}

// CommitFiles compares merges with their first parent and root commits with an empty tree.
func (r Repo) CommitFiles(c Commit) ([]CommitFile, error) {
	args := []string{"diff-tree", "--no-commit-id", "--root", "-r", "-M", "--name-status", "-z"}
	if parent := c.Parent(); parent != "" {
		args = append(args, parent)
	}
	out, err := r.run(append(args, c.Hash, "--")...)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	var files []CommitFile
	for len(fields) >= 2 && fields[0] != "" {
		code, path := fields[0], fields[1]
		fields = fields[2:]
		f := CommitFile{Code: code, Before: path, After: path}
		switch code[0] {
		case 'A':
			f.Before = ""
		case 'D':
			f.After = ""
		case 'R', 'C':
			if len(fields) == 0 {
				return nil, fmt.Errorf("missing destination for %s", path)
			}
			f.After, fields = fields[0], fields[1:]
		}
		files = append(files, f)
	}
	if len(fields) > 0 {
		return nil, fmt.Errorf("unexpected Git changed-file output")
	}
	return files, nil
}

// CommitTexts reads both versions from Git, including paths renamed by the commit.
func (r Repo) CommitTexts(c Commit, f CommitFile) (before, after string, err error) {
	if f.Before != "" {
		before, err = r.commitFileText(c.Parent(), f.Before)
		if err != nil {
			return "", "", err
		}
	}
	if f.After != "" {
		after, err = r.commitFileText(c.Hash, f.After)
	}
	return before, after, err
}

func (r Repo) commitFileText(rev, path string) (string, error) {
	text, ok, err := r.Show(rev, path)
	if ok {
		return text, nil
	}
	// A gitlink's target commit belongs to the submodule, not this object store.
	out, treeErr := r.run("--literal-pathspecs", "ls-tree", "-z", rev, "--", path)
	if meta, _, found := strings.Cut(string(out), "\t"); treeErr == nil && found {
		if fields := strings.Fields(meta); len(fields) == 3 && fields[0] == "160000" {
			return "Subproject commit " + fields[2] + "\n", nil
		}
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s is missing from %s", path, rev)
}
