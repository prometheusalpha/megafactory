package app

import (
	"fmt"
	"strings"

	"megafactory/internal/git"

	"github.com/egoist/mygo/ui"
)

func gitHistorySearch(c *ui.Context, k *colors, label string, value *string) ui.Element {
	return ui.TextInputBase(c, value).Label(label).Placeholder(label).
		Height(24).MinWidth(0).Grow(1).PaddingX(7).Radius(5).
		Background(k.hover).FontSize(11.5).TextColor(k.text)
}

func (h *gitHistoryView) findCommit() {
	query := strings.ToLower(strings.TrimSpace(h.logQuery))
	h.logSearchMiss = false
	if query == "" {
		return
	}
	for step := 1; step <= len(h.rows); step++ {
		i := (h.selected + step) % len(h.rows)
		c := h.rows[i].Commit
		if strings.HasPrefix(c.Hash, query) || strings.Contains(strings.ToLower(c.Subject+"\n"+c.Body), query) {
			h.list.Choose(i)
			h.list.ScrollTo(i, ui.Center)
			return
		}
	}
	h.logSearchMiss = true
}

func (a *App) filterGitHistory(h *gitHistoryView, ref string) {
	if h.ref == ref {
		return
	}
	h.ref = ref
	h.rows, h.err, h.more, h.logSearchMiss = nil, nil, false, false
	h.list.Choose(-1)
	a.selectGitCommit(h, git.Commit{})
	a.loadGitHistory(h, gitHistoryPageSize)
}

func (a *App) gitHistoryRefs(c *ui.Context, k *colors, h *gitHistoryView) {
	ui.Row(c).Height(headerH).Padding(0, 8).AlignItems(ui.Center).Children(func() {
		gitHistorySearch(c, k, "Find branch or tag", &h.refQuery)
	})
	if h.refsErr != nil {
		placeholder(c, k, h.refsErr.Error())
		return
	}
	q := strings.ToLower(strings.TrimSpace(h.refQuery))
	var local, remote, tags refNode
	for _, ref := range h.refs {
		if !strings.Contains(strings.ToLower(ref.Name), q) {
			continue
		}
		switch ref.Kind {
		case git.LocalBranch:
			local.insert(ref.Name, ref)
		case git.RemoteBranch:
			remote.insert(ref.Name, ref)
		case git.Tag:
			tags.insert(ref.Name, ref)
		}
	}
	var rows []pickerItem
	if q == "" {
		rows = append(rows,
			pickerItem{kind: itemRef, key: "all", label: "All branches and tags"},
			pickerItem{kind: itemRef, key: "head", label: "HEAD (Current Branch)", ref: git.Ref{Full: "HEAD"}},
		)
	}
	for _, group := range []struct {
		label string
		tree  *refNode
	}{{"Local", &local}, {"Remote", &remote}, {"Tags", &tags}} {
		if len(group.tree.kids) == 0 {
			continue
		}
		key := "section:" + group.label
		open := q != "" || !h.refToggled[key]
		rows = append(rows, pickerItem{kind: itemSection, key: key, label: group.label, open: open})
		if open {
			group.tree.flatten(group.label, "", 1, func(key string) bool { return q != "" || h.refToggled[key] }, &rows)
		}
	}
	if len(rows) == 0 {
		placeholder(c, k, "No matching branches or tags")
		return
	}
	ui.List(c, nil, len(rows)).Grow(1).MinHeight(0).FillWidth().
		ItemKey(func(i int) any { return rows[i].key }).
		Rows(func(r ui.ListRow) {
			it := rows[r.Index]
			c := r.Context
			label, iconName := it.label, "git-branch"
			folder := it.kind != itemRef
			if folder {
				iconName = treeDisclosureIcon(it.open)
			} else if it.ref.Name != "" {
				label = it.ref.Name
			}
			b := gitTreeButton(c, k, label, it.depth)
			if !folder && h.ref == it.ref.Full {
				b.Background(k.selected).AccessSelected(true)
			}
			b.Children(func() {
				ui.Icon(c, icon(iconName)).Size(13, 13).Shrink(0).TextColor(k.iconMuted)
				gitHistoryText(c, k.text, it.label).MinWidth(0)
			})
			b.OnClick(func() {
				if folder {
					if q == "" {
						if h.refToggled == nil {
							h.refToggled = map[string]bool{}
						}
						h.refToggled[it.key] = !h.refToggled[it.key]
					}
				} else {
					a.filterGitHistory(h, it.ref.Full)
				}
			})
		})
}

func treeDisclosureIcon(open bool) string {
	if open {
		return "chevron-down"
	}
	return "chevron-right"
}

func gitTreeButton(c *ui.Context, k *colors, label string, depth int) ui.Element {
	b := ui.ButtonBase(c).Height(24).FillWidth().Padding(0, 8, 0, 8+12*float32(depth)).
		Gap(6).Justify(ui.Start).AlignItems(ui.Center).Clip().Label(label)
	if b.Hovered() || b.Focused() {
		b.Background(k.hover)
	}
	return b
}

func (a *App) gitHistoryFileTree(c *ui.Context, k *colors, h *gitHistoryView) {
	rows := h.fileTree.FileRows(h.fileClosed)
	c.Key(h.commit.Hash)
	ui.List(c, nil, len(rows)).Grow(1).MinHeight(0).FillWidth().
		ItemKey(func(i int) any {
			if rows[i].Folder {
				return "folder:" + rows[i].Path
			}
			return "file:" + rows[i].Path
		}).
		Rows(func(r ui.ListRow) {
			row, c := rows[r.Index], r.Context
			if row.Folder {
				open := !h.fileClosed[row.Path]
				b := gitTreeButton(c, k, row.Path, row.Depth)
				b.Children(func() {
					ui.Icon(c, icon(treeDisclosureIcon(open))).Size(12, 12).Shrink(0).TextColor(k.iconMuted)
					ui.Icon(c, icon("folder")).Size(14, 14).Shrink(0).TextColor(k.iconMuted)
					gitHistoryText(c, k.text, row.Name).MinWidth(0)
				})
				b.OnClick(func() {
					if h.fileClosed == nil {
						h.fileClosed = map[string]bool{}
					}
					h.fileClosed[row.Path] = open
				})
				return
			}
			f := row.File
			label, color := gitChangeLabel(c, git.Status{Code: f.Code}.Kind())
			b := gitTreeButton(c, k, "Open diff for "+row.Path, row.Depth).Tooltip(label)
			if isTestPath(row.Path) {
				b.Radius(0)
				if !b.Hovered() && !b.Focused() {
					b.Background(testTint(c))
				}
			}
			b.Children(func() {
				ui.Icon(c, icon(fileIcon(row.Path))).Size(13, 13).Shrink(0).TextColor(k.iconMuted)
				gitHistoryText(c, color, row.Name).MinWidth(0)
			})
			b.OnClick(func() { a.openGitCommitDiff(h, f) })
		})
}

func gitCommitDetails(c *ui.Context, k *colors, commit git.Commit) {
	c.Key("commit-details:" + commit.Hash)
	ui.Scroll(c).HeightPercent(42).MinHeight(0).MaxHeight(190).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(5).Padding(7, 10).Children(func() {
			ui.Text(c, commit.Subject).FontSize(12).FontWeight(650).TextColor(k.text)
			gitHistoryText(c, k.textMuted, fmt.Sprintf("%s · %s · %s", commit.Short, commit.Author, commit.Date))
			if commit.Refs != "" {
				ui.Text(c, commit.Refs).FontSize(11.5).TextColor(k.textMuted)
			}
			if commit.Body != "" {
				ui.Text(c, commit.Body).FontSize(11.5).TextColor(k.text)
			}
		})
	})
}
