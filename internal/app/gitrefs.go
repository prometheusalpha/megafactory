package app

import (
	"strconv"
	"time"

	"megafactory/internal/git"

	"github.com/egoist/mygo/ui"
)

// branchPicker is the searchable Branches dialog: it lists the recent,
// local, remote and tag refs as trees and offers to create a branch or check
// out a raw revision. sel is the chosen row of the flat items list; shown is
// the row last scrolled into view, so keys move it only once per selection.
type branchPicker struct {
	open  bool
	query string
	sel   int
	shown int
	// creating reveals the new-branch name input in place of the search.
	creating bool
	newName  string
	// recent is what the reflog says HEAD moved to, newest first; it fills in
	// after the dialog is already open.
	recent          []string
	worktrees       []git.Worktree
	worktreesLoaded bool
	// toggled holds the folders and sections the user flipped away from
	// their default (see openByDefault).
	toggled map[string]bool
	// copied is the full ref whose name was just copied; its button shows
	// a check until copiedFor has passed.
	copied string
}

const copiedFor = 1500 * time.Millisecond

// checkoutPrompt remembers a checkout git refused, so the stash-and-retry
// offer can run that very same checkout once the working tree is clean.
type checkoutPrompt struct {
	ref git.Ref
	rev string
	err error
}

func (p *checkoutPrompt) run(repo git.Repo) error {
	if p.rev != "" {
		return repo.CheckoutRevision(p.rev)
	}
	return repo.Checkout(p.ref)
}

// recentLimit caps the Recent section.
const recentLimit = 5

// openBranchPicker shows the dialog at once and fills the refs in when git
// answers. Mounting it from that background callback instead left the search
// box with a caret that took no typed text (seen in the app; the headless
// tester doesn't reproduce it), unlike the palettes, which open in the click.
func (a *App) openBranchPicker() {
	if !a.git.ok {
		return
	}
	p := &branchPicker{open: true, shown: -1}
	a.git.picker = p
	repo, project := a.git.repo, a.project
	a.host.Run(func() func() {
		refs, err := repo.Refs()
		worktrees, worktreeErr := repo.Worktrees()
		var recent []string
		if err == nil {
			recent, _ = repo.RecentBranches()
		}
		return func() {
			if a.project != project || a.git.picker != p {
				return
			}
			if err != nil {
				a.host.ShowError("Couldn't load branches", err.Error())
			}
			if worktreeErr != nil {
				a.host.ShowError("Couldn't load worktrees", worktreeErr.Error())
			}
			a.git.refs = refs
			p.recent = recent
			p.worktrees = worktrees
			p.worktreesLoaded = worktreeErr == nil
		}
	})
}

func (a *App) pickerChoose(p *branchPicker, it pickerItem) {
	switch {
	case it.kind == itemFolder || it.kind == itemSection:
		if p.toggled == nil {
			p.toggled = map[string]bool{}
		}
		p.toggled[it.key] = !p.toggled[it.key]
	case it.action == "create":
		p.creating = true
		p.newName = ""
	case it.action == "revision":
		a.checkoutRevision(p.query)
	case it.action == "worktree":
		a.git.picker = nil
		a.switchProject(it.path)
	case it.kind == itemRef && (it.ref.Kind == git.LocalBranch || it.ref.Kind == git.RemoteBranch):
		a.checkoutBranchFromPicker(p, it.ref)
	default:
		a.checkoutRef(it.ref)
	}
}

func (a *App) checkoutBranchFromPicker(p *branchPicker, ref git.Ref) {
	if !p.worktreesLoaded || len(p.worktrees) == 0 {
		a.host.ShowError("Couldn't check out branch", "The worktree list is not available yet.")
		return
	}
	main := p.worktrees[0].Path
	if main == a.git.repo.Dir {
		a.checkoutRef(ref)
		return
	}
	project := a.project
	proceed := func() {
		if a.project != project {
			return
		}
		a.OpenProject(main)
		a.runCheckoutIn(git.Repo{Dir: main}, &checkoutPrompt{ref: ref})
	}
	if !a.askToSave(a.tabs, proceed) {
		proceed()
	}
}

func (a *App) branchPickerView(c *ui.Context, k *colors) {
	p := a.git.picker
	if p == nil {
		return
	}
	items := a.pickerItems(p)
	p.sel = min(max(p.sel, 0), max(len(items)-1, 0))
	ui.DialogBase(c.Key("branches"), &p.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.18))
		panel.Width(560).MaxHeight(460).Padding(6).Gap(4).Radius(14).
			Background(k.panel).Border(1, k.panelBorder).
			Shadow(0, 12, 40, 0, k.shadowFocused).Label("Branches")
		panel.Children(func() {
			ui.Row(c).Height(36).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon("search")).Size(15, 15).TextColor(k.iconMuted)
				in := ui.TextInputBase(c, &p.query).Label("Search branches").
					Placeholder("Search branches or enter a revision").
					FontSize(14).TextColor(k.text).Grow(1)
				if !p.creating {
					in = in.AutoFocus()
				}
				in.OnTextKey(func(key ui.TextKey) bool {
					switch key.Key {
					case ui.KeyDown:
						p.sel = min(p.sel+1, max(len(items)-1, 0))
					case ui.KeyUp:
						p.sel = max(p.sel-1, 0)
					case ui.KeyEnter:
						if len(items) > 0 {
							a.pickerChoose(p, items[p.sel])
						}
					case ui.KeyEscape:
						p.open = false
					default:
						return false
					}
					return true
				})
				if in.Changed() {
					p.sel = 0
				}
			})
			if p.creating {
				ui.Row(c).Height(36).Padding(0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon("plus")).Size(15, 15).TextColor(k.iconMuted)
					name := ui.TextInputBase(c, &p.newName).Label("New branch name").
						Placeholder("Branch name").FontSize(13).TextColor(k.text).Grow(1).AutoFocus()
					name.OnTextKey(func(key ui.TextKey) bool {
						switch key.Key {
						case ui.KeyEnter:
							a.createBranch(p.newName)
						case ui.KeyEscape:
							p.creating = false
						default:
							return false
						}
						return true
					})
				})
			}
			ui.Divider(c)
			ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
				for i, it := range items {
					a.pickerRow(c, k, p, i, it)
				}
			})
		})
	})
	if !p.open {
		a.git.picker = nil
	}
}

func (a *App) pickerRow(c *ui.Context, k *colors, p *branchPicker, i int, it pickerItem) {
	c.Key(it.key)
	height := float32(36)
	if it.kind == itemSection {
		height = 30
	}
	row := ui.Row(c).Height(height).Padding(0, 6, 0, 10+16*float32(it.depth)).Gap(10).Radius(9).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton)
	if i == p.sel {
		row.Background(k.selected)
		if p.shown != i {
			p.shown = i
			row.ScrollIntoView()
		}
	} else if row.Hovered() {
		row.Background(k.hover)
	}
	iconName := "git-branch"
	switch {
	case it.kind == itemFolder || it.kind == itemSection:
		iconName = "chevron-right"
		if it.open {
			iconName = "chevron-down"
		}
	case it.action == "create":
		iconName = "plus"
	case it.action == "revision":
		iconName = "chevron-right"
	}
	// A branch is read by its full name, though the tree lists only its leaf.
	label := it.label
	if it.kind == itemRef {
		label = it.ref.Name
	}
	row.Label(label).Children(func() {
		iconColor := k.iconMuted
		if it.kind == itemSection {
			iconColor = k.textFaint
		}
		ui.Icon(c, icon(iconName)).Size(16, 16).TextColor(iconColor)
		if it.kind == itemSection {
			ui.Text(c, it.label).FontSize(11).FontWeight(600).TextColor(k.textFaint).SingleLine()
			ui.Spacer(c)
			ui.Text(c, strconv.Itoa(it.count)).FontSize(11).TextColor(k.textFaint).SingleLine()
			return
		}
		ui.Text(c, it.label).FontSize(13).TextColor(k.text).SingleLine()
		ui.Spacer(c)
		if it.kind == itemRef {
			copied := p.copied == it.ref.Full
			name, label := "copy", "Copy "+it.ref.LocalName()
			if copied {
				name, label = "check", "Copied"
			}
			cp := iconButton(c, k, name, label, 24, 14)
			if !copied && i != p.sel && !row.Hovered() {
				cp.Opacity(0)
			}
			svc := c.Services()
			cp.OnClick(func() {
				svc.WriteClipboard(it.ref.LocalName())
				full := it.ref.Full
				p.copied = full
				// A later copy owns the check; this one's timer leaves it.
				a.host.After(copiedFor, func() {
					if p.copied == full {
						p.copied = ""
					}
				})
			})
		}
	})
	row.OnClick(func() { a.pickerChoose(p, it) })
}

func (a *App) checkoutRef(ref git.Ref) {
	a.runCheckout(&checkoutPrompt{ref: ref})
}

func (a *App) checkoutRevision(rev string) {
	a.runCheckout(&checkoutPrompt{rev: rev})
}

func (a *App) runCheckout(p *checkoutPrompt) {
	a.runCheckoutIn(a.git.repo, p)
}

func (a *App) runCheckoutIn(repo git.Repo, p *checkoutPrompt) {
	project := a.project
	a.host.Run(func() func() {
		err := p.run(repo)
		var dirty bool
		if err != nil {
			dirty, _ = repo.Dirty()
		}
		return func() {
			if a.project != project {
				return
			}
			if err == nil {
				a.git.prompt = nil
				a.git.picker = nil
				a.gitRefresh()
				return
			}
			p.err = err
			if !dirty {
				a.git.prompt = nil
				a.host.ShowError("Checkout failed", err.Error())
				return
			}
			// Git's own refusal stays in the detail: it names the files that
			// would be lost, which is why a stash is being offered (3.9).
			a.git.prompt = p
			a.host.Ask(Question{
				Message:     "Checkout blocked by local changes",
				Detail:      err.Error() + "\n\nStash your changes and check out anyway?",
				Buttons:     []string{"Stash & Checkout", "Cancel"},
				Destructive: -1,
			}, func(btn int) {
				pending := a.git.prompt
				a.git.prompt = nil
				if btn != 0 || pending == nil {
					return
				}
				a.host.Run(func() func() {
					stErr := repo.Stash("megafactory: before checkout")
					var retryErr error
					if stErr == nil {
						retryErr = pending.run(repo)
					}
					return func() {
						if a.project != project {
							return
						}
						if stErr != nil {
							a.host.ShowError("Checkout failed", stErr.Error())
							return
						}
						if retryErr != nil {
							a.host.ShowError("Checkout failed", retryErr.Error())
							return
						}
						a.git.picker = nil
						a.gitRefresh()
					}
				})
			})
		}
	})
}

// requestCreateBranch creates the branch unless its name differs from an
// existing one only in letter case, which it first asks about.
func (a *App) requestCreateBranch(name string) {
	clash := caseClash(name, a.git.refs)
	if clash == "" {
		a.createBranch(name)
		return
	}
	a.host.Ask(Question{
		Message: "Branch name differs only by letter case",
		Detail: "“" + name + "” and the existing branch “" + clash + "” differ only in upper and lower case. " +
			"On a case-insensitive file system, the macOS default, git may fail to create it or overwrite the other branch.",
		Buttons:     []string{"Create Anyway", "Cancel"},
		Destructive: -1,
	}, func(btn int) {
		if btn == 0 {
			a.createBranch(name)
		}
	})
}

func (a *App) createBranch(name string) {
	repo, project := a.git.repo, a.project
	a.host.Run(func() func() {
		err := repo.CreateBranch(name)
		return func() {
			if a.project != project || a.git.repo.Dir != repo.Dir {
				return
			}
			if err != nil {
				a.host.ShowError("Couldn't create branch", err.Error())
				return
			}
			a.git.picker = nil
			a.gitRefresh()
		}
	})
}
