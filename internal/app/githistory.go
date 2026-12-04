package app

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"megafactory/internal/git"
	"megafactory/internal/git/history"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const gitHistoryPageSize = 250

type gitHistoryView struct {
	repo                   git.Repo
	rows                   []history.Row
	width, limit           int
	more, loading          bool
	head                   string
	err                    error
	ref                    string
	refs                   []git.Ref
	refsErr                error
	refQuery, logQuery     string
	logSearchMiss          bool
	refToggled, fileClosed map[string]bool
	loadRequest            uint64
	fileTree               *history.FileNode

	list                     ui.ListState
	selected                 int
	commit                   git.Commit
	files                    []git.CommitFile
	filesLoading             bool
	filesErr, diffErr        error
	fileRequest, diffRequest uint64
}

func (a *App) loadGitHistory(h *gitHistoryView, limit int) {
	h.loading, h.head = true, a.git.head
	h.loadRequest++
	repo, ref, request := h.repo, h.ref, h.loadRequest
	head := h.head
	a.host.Run(func() func() {
		refs, refsErr := repo.Refs()
		var commits []git.Commit
		var err error
		if ref != "HEAD" || head != "" {
			commits, err = repo.History(limit+1, ref)
		}
		more := len(commits) > limit
		rows, width := history.Graph(commits[:min(limit, len(commits))])
		return func() {
			if a.git.history != h || h.loadRequest != request {
				return
			}
			h.loading, h.err = false, err
			h.refs, h.refsErr = refs, refsErr
			if err != nil {
				return
			}
			h.rows, h.width, h.more, h.limit = rows, width, more, limit
			i := slices.IndexFunc(rows, func(r history.Row) bool { return r.Commit.Hash == h.commit.Hash })
			if i < 0 && len(rows) != 0 {
				i = 0
			}
			h.list.Choose(i)
		}
	})
}

func (a *App) selectGitCommit(h *gitHistoryView, commit git.Commit) {
	h.commit, h.files, h.filesErr, h.diffErr = commit, nil, nil, nil
	h.fileTree, h.fileClosed = nil, nil
	h.fileRequest++
	h.diffRequest++
	h.filesLoading = commit.Hash != ""
	if !h.filesLoading {
		return
	}
	repo, request := h.repo, h.fileRequest
	a.host.Run(func() func() {
		files, err := repo.CommitFiles(commit)
		tree := history.BuildFileTree(files)
		return func() {
			if a.git.history == h && h.fileRequest == request {
				h.files, h.filesErr, h.filesLoading, h.fileTree = files, err, false, tree
			}
		}
	})
}

func (a *App) openGitCommitDiff(h *gitHistoryView, f git.CommitFile) {
	commit := h.commit
	id := "megafactory:commit-diff:" + commit.Hash + ":" + f.Path()
	h.diffRequest++
	h.diffErr = nil
	if a.activate(id) {
		a.tabs[a.active].diff.Focus()
		return
	}
	repo, request := h.repo, h.diffRequest
	a.host.Run(func() func() {
		oldText, newText, err := repo.CommitTexts(commit, f)
		if err == nil && (strings.ContainsRune(oldText, 0) || strings.ContainsRune(newText, 0)) {
			err = fmt.Errorf("Binary file: %s", f.Path())
		}
		return func() {
			if a.git.history != h || h.diffRequest != request {
				return
			}
			if err != nil {
				h.diffErr = err
				return
			}
			d := &editor.DiffState{
				Old: editor.NewBuffer(oldText), New: editor.NewBuffer(newText),
				Layout: diffLayout(prefs.DiffUnified), Inline: editor.DiffInlineWord, ScrollPastEnd: true,
			}
			d.GoToHunk(0)
			d.Focus()
			label := f.Path()
			if f.Before != "" && f.After != "" && f.Before != f.After {
				label = f.Before + " → " + f.After
			}
			a.tabs = append(a.tabs, &tab{
				path: id, name: path.Base(f.Path()) + " (" + commit.Short + ")",
				diffRel: label, diffCommit: commit.Short, diff: d,
			})
			a.active = len(a.tabs) - 1
		}
	})
}

func (a *App) gitHistoryPage(c *ui.Context, k *colors) {
	if !a.git.ok {
		message := "No Git repository"
		if a.git.loading {
			message = "Looking for Git repository…"
		}
		placeholder(c, k, message)
		return
	}
	h := a.git.history
	if h == nil || h.repo != a.git.repo {
		h = &gitHistoryView{repo: a.git.repo, limit: gitHistoryPageSize, selected: -1}
		h.list.Selected = &h.selected
		a.git.history = h
		a.loadGitHistory(h, h.limit)
	} else if h.head != a.git.head {
		a.loadGitHistory(h, h.limit)
	}

	ui.Row(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).WidthPercent(20).MaxWidth(250).MinWidth(0).FillHeight().Clip().Children(func() {
			a.gitHistoryRefs(c, k, h)
		})
		ui.Box(c).Width(1).FillHeight().Background(k.panelBorder).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() {
			ui.Row(c).Height(headerH).Padding(0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
				gitHistorySearch(c, k, "Find commit by text or hash", &h.logQuery).
					OnTextKey(func(key ui.TextKey) bool {
						if key.Key == ui.KeyEnter {
							h.findCommit()
							return true
						}
						return false
					})
				if h.logSearchMiss {
					gitHistoryText(c, k.textMuted, "No match in loaded commits")
				}
				if h.more && !h.loading {
					diffLayoutButton(c, k, "Load older commits", false, func() { a.loadGitHistory(h, h.limit+gitHistoryPageSize) })
				}
				diffNavButton(c, k, "refresh-cw", "Refresh Git history", !h.loading, func() { a.loadGitHistory(h, h.limit) })
			})
			switch {
			case h.err != nil:
				placeholder(c, k, h.err.Error())
			case len(h.rows) == 0 && h.loading:
				placeholder(c, k, "Loading Git history…")
			case len(h.rows) == 0:
				placeholder(c, k, "No commits yet")
			default:
				ui.List(c, &h.list, len(h.rows)).Grow(1).MinHeight(0).FillWidth().
					ItemKey(func(i int) any { return h.rows[i].Commit.Hash }).
					Rows(func(r ui.ListRow) { gitHistoryRow(r, k, h.rows[r.Index], h.width) })
			}
			var commit git.Commit
			if h.selected >= 0 && h.selected < len(h.rows) {
				commit = h.rows[h.selected].Commit
			}
			if commit.Hash != h.commit.Hash {
				a.selectGitCommit(h, commit)
			}
		})
		ui.Box(c).Width(1).FillHeight().Background(k.panelBorder).Shrink(0)
		ui.Column(c).WidthPercent(33).MinWidth(0).FillHeight().Clip().Children(func() {
			a.gitCommitFilesPage(c, k, h)
			if h.commit.Hash != "" {
				ui.Box(c).Height(1).FillWidth().Background(k.panelBorder).Shrink(0)
				gitCommitDetails(c, k, h.commit)
			}
		})
	})
}

func (a *App) gitCommitFilesPage(c *ui.Context, k *colors, h *gitHistoryView) {
	ui.Row(c).Height(headerH).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		gitHistoryText(c, k.text, "Changed files")
		gitHistoryText(c, k.textMuted, h.commit.Short)
	})
	switch {
	case h.filesLoading:
		placeholder(c, k, "Loading changed files…")
	case h.filesErr != nil:
		placeholder(c, k, h.filesErr.Error())
	case h.commit.Hash == "":
		placeholder(c, k, "Select a commit")
	case len(h.files) == 0:
		placeholder(c, k, "No changed files")
	default:
		if h.diffErr != nil {
			ui.Text(c, h.diffErr.Error()).FontSize(11.5).TextColor(k.textMuted).MaxLines(2)
		}
		a.gitHistoryFileTree(c, k, h)
	}
}

func gitHistoryText(c *ui.Context, color ui.Color, label string) ui.Element {
	return ui.Text(c, label).FontSize(11.5).TextColor(color).SingleLine().Ellipsis("…")
}

func gitHistoryRow(r ui.ListRow, k *colors, row history.Row, width int) {
	c := r.Context
	text := k.text
	if r.Selected() {
		text = c.Theme().AccentText
	}
	e := ui.Row(c).Height(history.RowHeight).FillWidth().Gap(8).Padding(0, 8).AlignItems(ui.Center).Clip()
	if !r.Selected() && r.Hovered() {
		theme := c.Theme()
		hover := theme.Accent.Alpha(0.12)
		if theme.Dark {
			hover = theme.Text.Alpha(0.16)
		}
		e.Background(hover).Radius(theme.Radius)
	}
	e.Children(func() {
		history.Cell(c, row, width, r.Selected())
		gitHistoryText(c, text, row.Commit.Subject).Grow(1).MinWidth(0)
		if row.Commit.Refs != "" {
			gitHistoryText(c, text, row.Commit.Refs).MaxWidth(150).Padding(2, 5).Radius(4).Background(k.hover)
		}
		gitHistoryText(c, text, row.Commit.Author).Width(84).MinWidth(0)
		gitHistoryText(c, text, row.Commit.Date).Width(69).Shrink(0)
	})
}
