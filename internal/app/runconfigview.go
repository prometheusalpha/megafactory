package app

import (
	"time"

	"megafactory/internal/runcfg"

	"github.com/egoist/mygo/ui"
)

// runLabelW is the column of the form's labels.
const runLabelW = 124

// runConfigsDialog adds, edits, duplicates and deletes configurations, and
// is the only place a config is written from the UI.
func (a *App) runConfigsDialog(c *ui.Context, k *colors) {
	e := a.runEdit
	if e == nil {
		return
	}
	d := dialogLookOf(c, k)
	ui.DialogBase(c.Key("run-configs"), &e.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.28))
		// One size, and clipped: the form scrolls inside it rather than
		// growing the dialog past the window and painting over it.
		panel.Width(760).Height(560).Clip().Radius(14).
			Background(d.dialog).Border(1, d.panelBorder).Shadow(0, 12, 40, 0, k.shadowFocused).
			Label("Run Configurations")
		panel.Children(func() {
			ui.Themed(c, d.theme).Fill().Children(func() {
				ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					a.runConfigList(c, d, e)
					a.runConfigForm(c, d, e)
				})
				a.runEditFooter(c, d, e)
				a.runEnvDialog(c, d, e)
			})
		})
	})
	if !e.open {
		a.runEdit = nil
	}
}

// runDraftDirty reports whether Save has something to write: a draft that
// is new, or no longer the stored config.
func (a *App) runDraftDirty(e *runEditState) bool {
	if !e.editing {
		return false
	}
	stored, ok := a.runStore.ByID(e.draft.ID)
	return e.unwritten || !ok || stored != e.draft
}

// runConfigDirty is runDraftDirty for any config of the list.
func (a *App) runConfigDirty(e *runEditState, cfg runcfg.Config) bool {
	if cfg.ID == e.sel {
		return a.runDraftDirty(e)
	}
	d, ok := e.stashed[cfg.ID]
	return ok && d != cfg
}

// runEditFooter is the dialog's last row: what failed to save, and the
// buttons that keep or drop the draft.
func (a *App) runEditFooter(c *ui.Context, d *dialogLook, e *runEditState) {
	dirty := a.runDraftDirty(e)
	ui.Row(c).FillWidth().Height(50).Shrink(0).Padding(0, 14).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(d.panelBorder).Children(func() {
		switch {
		case e.err != "":
			ui.Text(c, e.err).FontSize(12).TextColor(d.danger).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		case dirty:
			ui.Text(c, "Unsaved changes").FontSize(12).TextColor(d.textMuted).SingleLine()
		}
		ui.Spacer(c)
		if !e.editing {
			return
		}
		if secondaryButton(c, d, "Cancel", dirty).Clicked() {
			// Not editing, or pickRunConfig would stash the very draft being dropped.
			e.editing, e.unwritten = false, false
			delete(e.stashed, e.sel)
			a.pickRunConfig(e, e.sel)
		}
		if primaryButton(c, d, "Save", dirty).Clicked() {
			if msg := a.saveRunDraft(e); msg != "" {
				c.Toast(msg)
			}
		}
	})
}

// saveRunDraft writes the draft, and keeps the dialog on the saved
// configuration, or on the draft when it could not be saved. It returns
// what to tell the user, "" when nothing was saved.
func (a *App) saveRunDraft(e *runEditState) string {
	old, existed := a.runStore.ByID(e.draft.ID)
	cfg, err := a.runStore.Upsert(e.draft)
	if err != nil {
		e.err = err.Error()
		return ""
	}
	delete(e.stashed, cfg.ID)
	e.sel, e.draft, e.editing, e.err = cfg.ID, cfg, true, ""
	if a.runConfig == "" {
		a.runConfig = cfg.ID
		a.runStore.Select(cfg.ID)
	}
	e.unwritten = !a.saveRunConfigs()
	switch {
	case e.unwritten:
		e.err = "Not saved to disk"
		return ""
	case existed && old.Name != cfg.Name:
		return "Renamed to “" + cfg.Name + "”"
	}
	return "Saved “" + cfg.Name + "”"
}

// runConfigList is the configurations by kind. Duplicate and Delete are in
// a row's context menu.
func (a *App) runConfigList(c *ui.Context, d *dialogLook, e *runEditState) {
	ui.Column(c).Width(220).Shrink(0).MinHeight(0).Padding(12, 10).Gap(6).Background(d.sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(d.panelBorder).Children(func() {
		ui.Row(c).FillWidth().Height(28).Shrink(0).Padding(0, 0, 0, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Run Configurations").FontSize(13).FontWeight(600).TextColor(d.text).SingleLine()
			ui.Spacer(c)
			if iconButton(c, &d.colors, "plus", "Add", 26, 15).Clicked() {
				e.stash()
				e.sel, e.adding, e.editing, e.err = "", true, false, ""
			}
		})
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			all := a.runStore.All()
			for _, sp := range runcfg.Specs() {
				headed := false
				for _, cfg := range all {
					if cfg.Kind != sp.Kind {
						continue
					}
					if !headed {
						headed = true
						ui.Text(c.Key("kind-"+string(sp.Kind)), sp.Label).FontSize(11).TextColor(d.textMuted).SingleLine().Padding(8, 8, 4, 8)
					}
					a.runConfigRow(c, d, e, cfg)
				}
			}
		})
	})
}

func (a *App) runConfigRow(c *ui.Context, d *dialogLook, e *runEditState, cfg runcfg.Config) {
	c.Key(cfg.ID)
	row := ui.Row(c).FillWidth().Height(30).Padding(0, 8).Gap(8).AlignItems(ui.Center).Radius(8).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(cfg.Name)
	if cfg.ID == e.sel {
		row.Background(d.selected)
	} else if row.Hovered() {
		row.Background(d.hover)
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	row.Children(func() {
		ui.Text(c, cfg.Name).FontSize(12.5).TextColor(d.text).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		if a.runConfigDirty(e, cfg) {
			ui.Box(c).Size(7, 7).Radius(3.5).Shrink(0).Background(d.accent).Label("Unsaved changes")
		}
	})
	row.OnClick(func() { a.pickRunConfig(e, cfg.ID) })
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Duplicate").Chosen() {
			if _, err := a.runStore.Duplicate(cfg.ID); err == nil {
				a.saveRunConfigs()
			}
		}
		if m.Item("Delete").Chosen() {
			a.deleteRunConfig(e, cfg.ID)
		}
	})
}

func (a *App) deleteRunConfig(e *runEditState, id string) {
	a.runStore.Delete(id)
	delete(e.stashed, id)
	a.runConfig = a.runStore.Selected()
	if e.sel == id {
		e.editing, e.unwritten = false, false
		a.pickRunConfig(e, a.runConfig)
	}
	a.saveRunConfigs()
}

func (a *App) runConfigForm(c *ui.Context, d *dialogLook, e *runEditState) {
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(12, 0, 0, 20).Children(func() {
		if !e.editing && !e.adding {
			if _, ok := a.runStore.ByID(e.sel); ok {
				// Open with no form yet, e.g. the dialog was made around a
				// selection: show it rather than ask for an Edit click.
				a.pickRunConfig(e, e.sel)
			}
		}
		// The room on the right is the scroll bar's as well.
		ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 12, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			switch {
			case e.editing:
				fieldLook(d, ui.TextInputBase(c, &e.draft.Name).Label("Name").Placeholder("Name").
					FontSize(15).FontWeight(600).TextColor(d.text).Grow(1).MinWidth(0).Height(34).Padding(0, 10))
			case e.adding:
				ui.Text(c, "New configuration").FontSize(15).FontWeight(600).TextColor(d.text)
				ui.Spacer(c)
			default:
				ui.Spacer(c)
			}
			if iconButton(c, &d.colors, "x", "Close", 26, 15).Shrink(0).Clicked() {
				e.open = false
			}
		})
		switch {
		case e.editing:
			a.runConfigFields(c, d, e)
		case e.adding:
			a.runKindPicker(c, d, e)
		default:
			ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
				ui.Text(c, "Select a configuration, or add one.").FontSize(12.5).TextColor(d.textMuted)
			})
		}
	})
}

// runKindPicker is the first step of adding a configuration: its kind.
func (a *App) runKindPicker(c *ui.Context, d *dialogLook, e *runEditState) {
	ui.Column(c).FillWidth().Padding(10, 12, 0, 0).Gap(2).Children(func() {
		for _, sp := range runcfg.Specs() {
			c.Key(string(sp.Kind))
			row := ui.Row(c).FillWidth().Height(34).Padding(0, 10).AlignItems(ui.Center).Radius(8).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(sp.Label)
			if row.Hovered() {
				row.Background(d.hover)
			}
			row.Children(func() { ui.Text(c, sp.Label).FontSize(13).TextColor(d.text) })
			row.OnClick(func() {
				e.draft = runcfg.Config{Kind: sp.Kind, Name: "New " + sp.Label}
				e.adding, e.editing, e.err = false, true, ""
			})
		}
	})
}

func (a *App) runConfigFields(c *ui.Context, d *dialogLook, e *runEditState) {
	spec := specFor(e.draft.Kind)
	ui.Text(c, spec.Label).FontSize(12).TextColor(d.textMuted).Padding(6, 0, 0, 0).Shrink(0)
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).Gap(8).FillWidth().Padding(2, 20, 16, 0).Children(func() {
			section := ""
			for _, f := range spec.Fields {
				if f.Section != section {
					section = f.Section
					ui.Text(c.Key("section-"+section), section).FontSize(12).FontWeight(600).TextColor(d.text).Padding(10, 0, 0, 0)
				}
				c.Key(f.Label)
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Row(c).Width(runLabelW).Height(fieldH).Shrink(0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, f.Label).FontSize(12).TextColor(d.textMuted).SingleLine()
					})
					a.runConfigField(c, d, e, f)
				})
			}
		})
	})
}

func (a *App) runConfigField(c *ui.Context, d *dialogLook, e *runEditState, f runcfg.Field) {
	switch {
	case f.Pick:
		a.mainClassField(c, d, e, f)
	case f.Env:
		a.runEnvField(c, d, e, f.Hint)
	case f.Multi:
		fieldLook(d, ui.TextAreaBase(c, f.Ptr(&e.draft)).Label(f.Label).Placeholder(f.Hint).
			Font(code.family()).FontSize(12).TextColor(d.text).
			Lines(1, 6).MinHeight(fieldH).Grow(1).MinWidth(0).Padding(5, 9))
	default:
		fieldLook(d, ui.TextInputBase(c, f.Ptr(&e.draft)).Label(f.Label).Placeholder(f.Hint).
			Font(code.family()).FontSize(12).TextColor(d.text).
			Grow(1).MinWidth(0).Height(fieldH).Padding(0, 9))
	}
}

// mainClassField picks one of the classes the Java server found, and says
// why when there are none.
func (a *App) mainClassField(c *ui.Context, d *dialogLook, e *runEditState, f runcfg.Field) {
	value := f.Ptr(&e.draft)
	sel := ui.SelectBase(c, value)
	tr := fieldLook(d, sel.Trigger.Row().Height(fieldH).Grow(1).MinWidth(0).Padding(0, 8, 0, 9).Gap(6).
		AlignItems(ui.Center).Justify(ui.Start).Cursor(ui.CursorPointer).Label(f.Label))
	tr.Children(func() {
		text, col := *value, d.text
		if text == "" {
			text, col = f.Hint, d.textFaint
		}
		ui.Text(c, text).Font(code.family()).FontSize(12).TextColor(col).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
		ui.Icon(c, icon("chevron-down")).Size(14, 14).TextColor(d.iconMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Margin(4, 0, 0, 0).Padding(4).MinWidth(240).Radius(10).Background(d.panel).Border(1, d.panelBorder).
			Shadow(0, 8, 24, 0, d.shadowFocused)
		if len(a.mainClasses) == 0 {
			ui.Text(c, a.mainClassesNote()).FontSize(12).TextColor(d.textMuted).MaxWidth(360).Padding(6, 8)
		}
		for _, m := range a.mainClasses {
			item := sel.Item(m.MainClass).Row().Height(28).Padding(0, 8).AlignItems(ui.Center).Radius(7)
			if item.Highlighted() {
				item.Background(d.selected)
			}
			item.Children(func() {
				ui.Text(c, m.MainClass).Font(code.family()).FontSize(12).TextColor(d.text).SingleLine()
			})
		}
	})
}

// mainClassesNote is why the picker has no class to offer.
func (a *App) mainClassesNote() string {
	switch {
	case a.java.status == javaFailed && a.java.srv == nil:
		return "The Java server failed to start."
	case a.java.status == javaOff:
		return "The Java server is not running."
	case a.mainClassesBusy, a.java.srv == nil, a.java.status == javaStarting, a.java.status == javaImporting:
		return "Looking for main classes…"
	case a.mainClassesErr != nil:
		return "Couldn't list main classes: " + a.mainClassesErr.Error()
	}
	return "No main class found in this project."
}
