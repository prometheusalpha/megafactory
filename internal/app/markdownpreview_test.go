package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestMarkdownPreviewFollowsEditor(t *testing.T) {
	a, tt := openSample(t)
	a.addFileTab("README.md", "README.md", []byte("# Project overview\n"))
	md := a.tabs[a.active]
	tt.Frame()
	if r, ok := tt.Find("Project overview"); !ok || r.X < 640 || md.ed.ViewportHeight() <= 0 {
		t.Fatalf("expected an editor and a rendered heading on the right, got heading %v (%v)", r, ok)
	}

	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("# Updated while typing")
	if !md.ed.Buffer.Modified() || !tt.HasText("Updated while typing") {
		t.Fatal("preview did not show the unsaved edit")
	}

	click(t, tt, "Source")
	if tt.HasText("Updated while typing") {
		t.Fatal("source mode still shows the rendered heading")
	}
	click(t, tt, "Preview")
	if r, ok := tt.Find("Updated while typing"); !ok || r.X >= 640 {
		t.Fatalf("expected a full-width preview, got heading %v (%v)", r, ok)
	}

	a.addFileTab("notes.txt", "notes.txt", []byte("Plain text"))
	tt.Frame()
	if tt.HasText("Preview") {
		t.Fatal("plain text tab shows Markdown controls")
	}
	click(t, tt, "● README.md")
	if md.markdown.mode != markdownRendered || !tt.HasText("Updated while typing") {
		t.Fatal("returning to the tab did not restore its preview mode")
	}
	click(t, tt, "Split")
	if r, ok := tt.Find("Updated while typing"); !ok || r.X < 640 {
		t.Fatalf("expected split mode to restore the preview on the right, got heading %v (%v)", r, ok)
	}
}

func TestMarkdownDefaultsToPreviewInNarrowEditor(t *testing.T) {
	a := newApp(defaultState)
	a.addFileTab("guide.MARKDOWN", "guide.MARKDOWN", []byte("# Narrow guide\n"))
	tt := ui.NewTester(a.View, 600, 600)
	if !tt.HasText("Narrow guide") || a.tabs[a.active].ed.ViewportHeight() != 0 {
		t.Fatal("expected to see only the rendered preview in a narrow editor")
	}
	click(t, tt, "Source")
	if a.tabs[a.active].ed.ViewportHeight() <= 0 || tt.HasText("Narrow guide") {
		t.Fatal("expected Source to show the editor in a narrow window")
	}
}

func TestMarkdownSplitScrollFollowsRenderedBlocks(t *testing.T) {
	a, tt := openSample(t)
	// Blank source lines add height to the editor without adding rendered
	// paragraphs, so equal scroll percentages would miss these headings.
	beforeSecond := "# Start\n\nFirst paragraph.\n" + strings.Repeat("\n", 100)
	beforeThird := beforeSecond + "# Second section\n\nSecond paragraph.\n\n"
	doc := beforeThird + "# Third section\n\n" + strings.Repeat("A paragraph below the headings.\n\n", 80)
	a.addFileTab("README.md", "README.md", []byte(doc))
	tt.Frame()
	md := a.tabs[a.active]
	secondLine := strings.Count(beforeSecond, "\n")
	thirdLine := strings.Count(beforeThird, "\n")
	start, ok := tt.Find("Start")
	if !ok {
		t.Fatal("missing first rendered heading")
	}
	second, ok := tt.Find("Second section")
	if !ok {
		t.Fatal("missing second rendered heading")
	}
	third, ok := tt.Find("Third section")
	if !ok {
		t.Fatal("missing third rendered heading")
	}
	assertAligned := func(heading string, line int) {
		t.Helper()
		for range 2 {
			tt.Frame()
			r, ok := tt.Find(heading)
			if !ok || math.Abs(float64(r.Y-start.Y)) > 24 {
				t.Fatalf("rendered heading %q is not near the top of the preview: %v (%v)", heading, r, ok)
			}
			if y, want := md.ed.ScrollY(), md.ed.LineTop(line); math.Abs(y-want) > 1 {
				t.Fatalf("source scroll at %v, want line %d at %v", y, line, want)
			}
		}
	}

	tt.Scroll(second.X-100, start.Y+100, 0, float32(md.ed.LineTop(secondLine)))
	assertAligned("Second section", secondLine)

	tt.Scroll(third.X+20, start.Y+100, 0, third.Y-second.Y)
	assertAligned("Third section", thirdLine)

	md.ed.Buffer.Edit(editor.Edit{Text: "\n\n"})
	tt.Frame()
	tt.Scroll(second.X-100, start.Y+100, 0, float32(md.ed.LineTop(secondLine+2)-md.ed.ScrollY()))
	assertAligned("Second section", secondLine+2)

	click(t, tt, "Preview")
	sourceY := md.ed.ScrollY()
	previewY := md.markdown.scroll.preview.Y
	tt.Scroll(640, start.Y+100, 0, 200)
	if md.markdown.scroll.preview.Y <= previewY {
		t.Fatal("the standalone preview did not scroll")
	}
	if md.ed.ScrollY() != sourceY {
		t.Fatal("scrolling the standalone preview moved the hidden source")
	}
	click(t, tt, "Split")
	assertAligned("Second section", secondLine+2)
}
