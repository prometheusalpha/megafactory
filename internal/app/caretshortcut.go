package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const caretDoubleTap = 500 * time.Millisecond

type caretTapPhase uint8

const (
	caretIdle caretTapPhase = iota
	caretFirstDown
	caretFirstUp
	caretSecondDown
)

type caretShortcut struct {
	phase caretTapPhase
	first time.Time
}

func (t *tab) editorView(c *ui.Context) ui.Element {
	t.ed.OnInput = t.cloneCaret
	view := editor.View(c, t.ed).AutoFocus()
	if !view.Focused() || !c.WindowActive() {
		t.caretShortcut.phase = caretIdle
	}
	return view
}

func (t *tab) cloneCaret(ev ui.InputEvent) bool {
	mod, left, right := ui.Ctrl, ui.CodeControlLeft, ui.CodeControlRight
	if runtime.GOOS == "darwin" {
		mod, left, right = ui.Alt, ui.CodeAltLeft, ui.CodeAltRight
	}
	return t.caretShortcut.handle(t.ed, ev, mod, left, right)
}

func (s *caretShortcut) handle(ed *editor.State, ev ui.InputEvent, mod ui.Modifiers, left, right ui.KeyCode) bool {
	switch ev.Kind {
	case ui.InputKeyDown:
		if ev.Code == left || ev.Code == right {
			switch {
			case ev.Mods != mod:
				s.phase = caretIdle
			case ev.Repeat || s.phase == caretFirstDown || s.phase == caretSecondDown:
			case s.phase == caretFirstUp && ev.Time.Sub(s.first) <= caretDoubleTap:
				s.phase = caretSecondDown
			default:
				s.first, s.phase = ev.Time, caretFirstDown
			}
			return false
		}
		if s.phase == caretSecondDown && ev.Mods == mod {
			switch ev.Key {
			case ui.KeyUp:
				ed.Run(editor.AddCursorAbove)
				return true
			case ui.KeyDown:
				ed.Run(editor.AddCursorBelow)
				return true
			}
		}
		s.phase = caretIdle
	case ui.InputKeyUp:
		if ev.Code == left || ev.Code == right {
			if s.phase == caretFirstDown && ev.Mods == 0 {
				s.phase = caretFirstUp
			} else {
				s.phase = caretIdle
			}
		}
	case ui.InputPointerDown, ui.InputText, ui.InputCompose, ui.InputCommand:
		s.phase = caretIdle
	}
	return false
}
