package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const optionDoubleTap = 500 * time.Millisecond

type caretShortcut struct {
	editor   *editor.State
	tapUntil time.Time
	down     bool
	adding   bool
}

func (s *caretShortcut) input(ev ui.InputEvent) bool {
	if ev.Code == ui.CodeAltLeft || ev.Code == ui.CodeAltRight {
		switch ev.Kind {
		case ui.InputKeyDown:
			pressedAlone := ev.Mods == ui.Alt && !s.down
			s.adding = pressedAlone && ev.Time.Before(s.tapUntil)
			s.tapUntil = time.Time{}
			if pressedAlone && !s.adding {
				s.tapUntil = ev.Time.Add(optionDoubleTap)
			}
			s.down = true
		case ui.InputKeyUp:
			s.down, s.adding = false, false
			if ev.Mods != 0 {
				s.tapUntil = time.Time{}
			}
		}
		return false
	}

	if ev.Kind == ui.InputKeyDown && ev.Mods == ui.Alt && s.adding {
		// Take the arrow even at the document edge, where adding a caret does nothing.
		switch ev.Key {
		case ui.KeyUp:
			s.editor.Run(editor.AddCursorAbove)
			return true
		case ui.KeyDown:
			s.editor.Run(editor.AddCursorBelow)
			return true
		}
	}
	switch ev.Kind {
	case ui.InputKeyDown, ui.InputPointerDown, ui.InputText, ui.InputCommand:
		s.tapUntil = time.Time{}
		s.adding = false
	}
	return false
}
