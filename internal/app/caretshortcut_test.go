package app

import (
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const caretShortcutSource = "alpha\nbravo\ncharlie\ndelta\necho"

func openCaretShortcutEditor(t *testing.T) (*editor.State, *ui.Tester) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS Option shortcut")
	}
	a, tt := openSample(t)
	click(t, tt, "pom.xml")
	ed := a.tabs[a.active].ed
	ed.Buffer.Set(caretShortcutSource)
	ed.GoTo(editor.Pos{Line: 2, Col: 1})
	tt.Frame()
	return ed, tt
}

func TestDoubleOptionAddsCaret(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  ui.Key
		code ui.KeyCode
		want []int
	}{
		{"above", ui.KeyUp, ui.CodeAltLeft, []int{0, 1, 2}},
		{"below", ui.KeyDown, ui.CodeAltRight, []int{2, 3, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ed, tt := openCaretShortcutEditor(t)
			tt.CodeDown(ui.Alt, tc.code)
			tt.CodeUp(0, tc.code)
			tt.Advance(100 * time.Millisecond)
			tt.CodeDown(ui.Alt, tc.code)
			tt.Key(ui.Alt, tc.key)
			tt.Advance(time.Second)
			tt.KeyRepeat(ui.Alt, tc.key)
			tt.KeyRepeat(ui.Alt, tc.key) // The document boundary still consumes the key.
			tt.CodeUp(0, tc.code)

			if got := ed.Buffer.String(); got != caretShortcutSource {
				t.Errorf("double Option moved lines: %q", got)
			}
			var lines []int
			for _, sel := range ed.Selections() {
				lines = append(lines, ed.Buffer.Pos(sel.Head).Line)
			}
			slices.Sort(lines)
			if !slices.Equal(lines, tc.want) {
				t.Errorf("caret lines = %v, want %v", lines, tc.want)
			}
		})
	}
}

func TestSingleOptionStillMovesLines(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before func(*ui.Tester)
	}{
		{"single press", func(*ui.Tester) {}},
		{"after slow taps", func(tt *ui.Tester) {
			tt.CodeDown(ui.Alt, ui.CodeAltLeft)
			tt.CodeUp(0, ui.CodeAltLeft)
			tt.Advance(time.Second)
		}},
		{"after an intervening key", func(tt *ui.Tester) {
			tt.CodeDown(ui.Alt, ui.CodeAltLeft)
			tt.CodeUp(0, ui.CodeAltLeft)
			tt.Key(0, ui.KeyLeft)
		}},
		{"after releasing the double tap", func(tt *ui.Tester) {
			tt.CodeDown(ui.Alt, ui.CodeAltLeft)
			tt.CodeUp(0, ui.CodeAltLeft)
			tt.CodeDown(ui.Alt, ui.CodeAltLeft)
			tt.CodeUp(0, ui.CodeAltLeft)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ed, tt := openCaretShortcutEditor(t)
			tc.before(tt)
			tt.CodeDown(ui.Alt, ui.CodeAltLeft)
			tt.Key(ui.Alt, ui.KeyUp)
			tt.CodeUp(0, ui.CodeAltLeft)

			if got := ed.Buffer.String(); got != "alpha\ncharlie\nbravo\ndelta\necho" {
				t.Errorf("Option+Up did not move the line: %q", got)
			}
			if got := len(ed.Selections()); got != 1 {
				t.Errorf("Option+Up left %d carets, want 1", got)
			}
		})
	}
}
