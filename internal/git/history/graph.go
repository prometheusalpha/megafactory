package history

import (
	"slices"

	"megafactory/internal/git"
)

type Edge struct {
	From, To, Color int
	Incoming        bool
}

type Row struct {
	Commit      git.Commit
	Lane, Color int
	Edges       []Edge
}

type lane struct {
	hash  string
	color int
}

// Graph walks children before parents. Each live lane reserves a column until
// its parent is drawn, so unrelated branches can pass through a row untouched.
func Graph(commits []git.Commit) ([]Row, int) {
	var lanes []lane
	rows := make([]Row, 0, len(commits))
	width, nextColor := 0, 0
	find := func(hash string) int {
		return slices.IndexFunc(lanes, func(l lane) bool { return l.hash == hash })
	}
	allocate := func(hash string, color int) int {
		i := find("")
		if i == -1 {
			i = len(lanes)
			lanes = append(lanes, lane{})
		}
		lanes[i] = lane{hash, color}
		width = max(width, i+1)
		return i
	}
	for _, commit := range commits {
		i := find(commit.Hash)
		incoming := i >= 0
		if !incoming {
			i = allocate(commit.Hash, nextColor)
			nextColor++
		}
		row := Row{Commit: commit, Lane: i, Color: lanes[i].color}
		for j, l := range lanes {
			if l.hash != "" && (i != j || incoming) {
				row.Edges = append(row.Edges, Edge{From: j, To: j, Color: l.color, Incoming: true})
				if i != j {
					row.Edges = append(row.Edges, Edge{From: j, To: j, Color: l.color})
				}
			}
		}
		lanes[i] = lane{}
		for p, parent := range commit.Parents {
			j := find(parent)
			if j == -1 {
				if p == 0 {
					j = i
					lanes[j] = lane{parent, row.Color}
				} else {
					j = allocate(parent, nextColor)
					nextColor++
				}
			}
			row.Edges = append(row.Edges, Edge{From: i, To: j, Color: lanes[j].color})
		}
		rows = append(rows, row)
	}
	return rows, width
}
