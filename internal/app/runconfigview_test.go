package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"megafactory/internal/javalang"
	"megafactory/internal/runcfg"

	"github.com/egoist/mygo/ui"
)

// Save says what it did, and has nothing to do until the draft changes.
func TestRunConfigSaveToasts(t *testing.T) {
	a, tt, _ := phase4App(t)
	one, _ := a.runStore.Upsert(runcfg.Config{Name: "One", Kind: runcfg.Shell, Command: "echo 1"})
	a.editConfigurations()
	tt.Frame()
	if tt.HasText("Unsaved changes") {
		t.Error("an untouched config is unsaved")
	}
	a.runEdit.draft.Name = "First"
	tt.Frame()
	click(t, tt, "Save")
	tt.Frame()
	if !tt.HasText("Renamed to “First”") {
		t.Errorf("no rename toast: %v", tt.Texts())
	}
	if a.runEdit == nil || a.runEdit.sel != one.ID {
		t.Fatal("Save closed the dialog")
	}
	if tt.HasText("Unsaved changes") {
		t.Error("still unsaved after Save")
	}
	a.runEdit.draft.Command = "echo 2"
	tt.Frame()
	click(t, tt, "Save")
	tt.Frame()
	if !tt.HasText("Saved “First”") {
		t.Errorf("no save toast: %v", tt.Texts())
	}
}

// A save that did not reach the file says nothing of success, and can be
// tried again.
func TestRunConfigFailedSaveDoesNotToast(t *testing.T) {
	a, tt, _ := phase4App(t)
	a.runStore.Upsert(runcfg.Config{Name: "One", Kind: runcfg.Shell, Command: "echo 1"})
	// A file where the folder goes.
	idea := filepath.Join(a.project, ".idea")
	if err := os.RemoveAll(idea); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idea, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.editConfigurations()
	a.runEdit.draft.Name = "First"
	tt.Frame()
	click(t, tt, "Save")
	tt.Frame()
	if tt.HasText("Renamed to “First”") || !tt.HasText("Not saved to disk") {
		t.Errorf("after a failed save: %v", tt.Texts())
	}
	if err := os.Remove(idea); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "Save")
	tt.Frame()
	if !tt.HasText("Saved “First”") {
		t.Errorf("the retry did not save: %v", tt.Texts())
	}
}

// The dialog opened before the Java server is up, or while it fails, fills
// its main classes once the server is ready, with no Java file open.
func TestMainClassesLoadOnceServerIsReady(t *testing.T) {
	a := newApp(defaultState)
	f := newFakeJava()
	a.java.syncQueue = true
	a.java.starter = f.starter
	a.OpenProject(sampleProject(t))
	// The server is still starting.
	a.java.srv = nil
	tt := ui.NewTester(a.View, 1280, 800)
	a.editConfigurations()
	tt.Frame()
	if len(a.mainClasses) != 0 {
		t.Fatalf("classes of no server: %v", a.mainClasses)
	}
	f.resolveErr = errors.New("not imported yet")
	a.java.srv = f
	a.java.status = javaImporting
	a.loadMainClasses()
	f.resolveErr = nil
	f.mainClasses = []javalang.MainClass{{MainClass: "com.example.demo.DemoApplication", ProjectName: "demo"}}
	a.javaSetStatus(javalang.StatusReady, "")
	if len(a.mainClasses) != 1 || a.mainClassesErr != nil || len(a.tabs) != 0 {
		t.Errorf("classes %v, err %v, tabs %d", a.mainClasses, a.mainClassesErr, len(a.tabs))
	}
}

// A server that attaches while the dialog is open is asked at once.
func TestMainClassesLoadWhenServerAttaches(t *testing.T) {
	a, _, _ := phase4App(t)
	a.editConfigurations()
	f := newFakeJava()
	f.mainClasses = []javalang.MainClass{{MainClass: "com.example.demo.DemoApplication", ProjectName: "demo"}}
	a.java.syncQueue = true
	a.java.starter = f.starter
	a.startJava(a.project)
	if len(a.mainClasses) != 1 {
		t.Errorf("classes %v", a.mainClasses)
	}
}
