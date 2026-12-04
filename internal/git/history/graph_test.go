package history

import (
	"testing"

	"megafactory/internal/git"
)

func TestGraphConnectsBothMergeParents(t *testing.T) {
	rows, width := Graph([]git.Commit{
		{Hash: "merge", Parents: []string{"main", "topic"}},
		{Hash: "topic", Parents: []string{"base"}},
		{Hash: "main", Parents: []string{"base"}},
		{Hash: "base"},
	})
	if width != 2 || rows[0].Lane != rows[2].Lane || rows[1].Lane == rows[2].Lane {
		t.Fatalf("unexpected lane layout: %v, width %d", rows, width)
	}
	for i, targets := range [][]int{{rows[2].Lane, rows[1].Lane}, {rows[3].Lane}, {rows[3].Lane}, {}} {
		for _, target := range targets {
			found := false
			for _, e := range rows[i].Edges {
				found = found || (!e.Incoming && e.From == rows[i].Lane && e.To == target)
			}
			if !found {
				t.Errorf("%s has no edge to lane %d", rows[i].Commit.Hash, target)
			}
		}
	}
}
