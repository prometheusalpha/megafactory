package app

import (
	"errors"

	"megafactory/internal/javalang"

	"github.com/egoist/mygo/ui/editor"
)

func (a *App) ReformatJava()    { a.javaEdit("Reformat Java", false) }
func (a *App) OptimizeImports() { a.javaEdit("Optimize Imports", true) }

func (a *App) javaEdit(title string, imports bool) {
	j := &a.java
	srv := j.srv
	if len(a.tabs) == 0 || srv == nil || (!j.syncQueue && j.ops == nil) {
		return
	}
	t := a.tabs[a.active]
	ed := t.ed
	if ed == nil || ed.ReadOnly || !isJavaPath(t.path) {
		return
	}
	file, version := a.abs(t.path), ed.Buffer.Version()
	sel := ed.Selection()
	size, spaces := ed.TabSize, ed.Indent != editor.IndentTabs
	if size <= 0 {
		size = 4
	}

	// Send the current text before requesting edits, then let later typing
	// reach JDT LS while it computes them.
	a.javaChange(t)
	synced := make(chan struct{})
	a.javaRun(srv, func(langServer) { close(synced) })
	a.host.Run(func() func() {
		<-synced
		var result []javalang.TextEdit
		var err error
		if imports {
			result, err = srv.OptimizeImports(file, version)
		} else {
			result, err = srv.Format(file, version, sel.Start(), sel.End(), size, spaces)
		}
		return func() {
			if j.srv != srv || !a.tabActive(t) || t.ed != ed || ed.ReadOnly ||
				a.abs(t.path) != file || ed.Buffer.Version() != version {
				return
			}
			if err != nil {
				if !errors.Is(err, javalang.ErrStale) {
					a.host.ShowError(title, err.Error())
				}
				return
			}
			if len(result) == 0 {
				return
			}
			edits := make([]editor.Edit, len(result))
			for i, e := range result {
				edits[i] = editor.Edit{Start: e.Start, End: e.End, Text: e.NewText}
			}
			ed.Buffer.Edit(edits...)
			a.javaChange(t)
		}
	})
}
