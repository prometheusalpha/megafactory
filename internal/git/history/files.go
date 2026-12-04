package history

import (
	"path"
	"slices"
	"strings"

	"megafactory/internal/git"
)

type FileNode struct {
	Name, Path string
	children   map[string]*FileNode
	files      []git.CommitFile
}

func BuildFileTree(files []git.CommitFile) *FileNode {
	root := &FileNode{}
	for _, f := range files {
		n := root
		dir := path.Dir(f.Path())
		if dir != "." {
			for _, segment := range strings.Split(dir, "/") {
				if n.children == nil {
					n.children = make(map[string]*FileNode)
				}
				child := n.children[segment]
				if child == nil {
					child = &FileNode{Name: segment, Path: path.Join(n.Path, segment)}
					n.children[segment] = child
				}
				n = child
			}
		}
		n.files = append(n.files, f)
	}
	return root
}

type FileRow struct {
	Name, Path string
	Depth      int
	Folder     bool
	File       git.CommitFile
}

// FileRows compacts chains of folders so the filename stays visible in a narrow pane.
func (n *FileNode) FileRows(closed map[string]bool) []FileRow {
	var rows []FileRow
	n.appendRows(closed, 0, &rows)
	return rows
}

func (n *FileNode) appendRows(closed map[string]bool, depth int, rows *[]FileRow) {
	names := make([]string, 0, len(n.children))
	for name := range n.children {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		child := n.children[name]
		display := name
		for len(child.files) == 0 && len(child.children) == 1 {
			for _, next := range child.children {
				child = next
			}
			display += "/" + child.Name
		}
		*rows = append(*rows, FileRow{Name: display, Path: child.Path, Depth: depth, Folder: true})
		if !closed[child.Path] {
			child.appendRows(closed, depth+1, rows)
		}
	}
	for _, f := range n.files {
		*rows = append(*rows, FileRow{Name: path.Base(f.Path()), Path: f.Path(), Depth: depth, File: f})
	}
}
