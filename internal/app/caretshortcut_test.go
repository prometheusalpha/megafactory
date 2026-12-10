package app

import (
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestCloneCaretShortcuts(t *testing.T) {
	mod, code := ui.Ctrl, ui.CodeControlLeft
	if runtime.GOOS == "darwin" {
		mod, code = ui.Alt, ui.CodeAltLeft
	}
	for _, tc := range []struct {
		name  string
		arrow ui.Key
		line  int
	}{
		{"above", ui.KeyUp, 1},
		{"below", ui.KeyDown, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := &tab{ed: &editor.State{Buffer: editor.NewBuffer("aaa\nbbb\nccc\nddd\neee")}}
			tt := ui.NewTester(func(c *ui.Context) { tab.editorView(c).Fill() }, 400, 300)
			tt.SetFocused(true)
			tab.ed.Select(9, 9)
			tt.Frame()

			tt.CodeDown(mod, code)
			tt.CodeUp(0, code)
			tt.Advance(100 * time.Millisecond)
			tt.CodeDown(mod, code)
			tt.Key(mod, tc.arrow)
			want := []int{9, tc.line*4 + 1}
			slices.Sort(want)
			sels := tab.ed.Selections()
			if len(sels) != 2 || sels[0].Head != want[0] || sels[1].Head != want[1] {
				t.Fatalf("expected a cloned caret on line %d, got %v", tc.line, sels)
			}
			tt.KeyRepeat(mod, tc.arrow)
			if got := tab.ed.Selections(); len(got) != 3 {
				t.Fatalf("expected a third caret while holding the modifier, got %v", got)
			}
			tt.CodeUp(0, code)

			tab.ed.Select(9, 9)
			tt.CodeDown(mod, code)
			tt.CodeUp(0, code)
			tt.Advance(caretDoubleTap + time.Millisecond)
			tt.CodeDown(mod, code)
			tt.Key(mod, tc.arrow)
			if got := tab.ed.Selections(); len(got) != 1 {
				t.Fatalf("a slow double tap added a caret: %v", got)
			}
			tt.CodeUp(0, code)
			tt.CodeDown(mod, code)
			tt.Key(mod, tc.arrow)
			if got := tab.ed.Selections(); len(got) != 1 {
				t.Fatalf("an intervening arrow left the shortcut armed: %v", got)
			}
		})
	}
}
