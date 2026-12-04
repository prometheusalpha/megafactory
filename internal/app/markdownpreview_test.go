package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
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
