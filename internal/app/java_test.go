package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"megafactory/internal/javalang"
	"megafactory/internal/runcfg"
	"megafactory/internal/setup"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// fakeJava is the language server tests give instead of jdtls: it
// records what the app sends, and does what a test tells it.
type fakeJava struct {
	project string
	diag    func(string, uint64, []javalang.Diagnostic)
	status  func(javalang.Status, string)

	opened  map[string]uint64
	changes map[string]uint64
	sent    map[string]uint64
	saves   []string
	closes  []string
	build   [][]string
	stopped int

	// completion, hover and definition answer as a test says; the path
	// and offset asked about are kept for the test to check.
	format    func(path string, version uint64, start, end int) ([]javalang.TextEdit, error)
	imports   func(path string, version uint64) ([]javalang.TextEdit, error)
	complete  func(path string, offset int) (int, []javalang.Item, error)
	hover     func(path string, offset int) (int, int, string, error)
	define    func(path string, offset int) ([]javalang.Location, error)
	implement func(path string, offset int) ([]javalang.Location, error)
	actions   func(path string, version uint64, start, end int, ds []javalang.Diagnostic) ([]javalang.Action, error)
	refer     func(path string, offset int) ([]javalang.Location, error)
	asked     string
	at        int

	mainClasses []javalang.MainClass
	classPaths  [][]string
	resolveErr  error
	resolved    string
	// built is what BuildWorkspace was asked for; buildStatus and buildErr
	// are its answer, a success when unset.
	built       string
	buildStatus javalang.BuildStatus
	buildErr    error

	// debugPort is what startDebugSession answers; 0 fails the session.
	debugPort int
}

func (f *fakeJava) StartDebugSession() (int, error) {
	if f.debugPort == 0 {
		return 0, errors.New("no debug port")
	}
	return f.debugPort, nil
}

func newFakeJava() *fakeJava {
	return &fakeJava{
		opened:  map[string]uint64{},
		changes: map[string]uint64{},
		sent:    map[string]uint64{},
	}
}

func (f *fakeJava) Open(path, languageID string, text javalang.Text) error {
	if languageID != "java" {
		return fmt.Errorf("language %q", languageID)
	}
	f.opened[path] = text.Version()
	f.sent[path] = text.Version()
	return nil
}

func (f *fakeJava) Change(path string, text javalang.Text) error {
	f.changes[path] = text.Version()
	f.sent[path] = text.Version()
	return nil
}

func (f *fakeJava) Save(path string) error {
	f.saves = append(f.saves, path)
	return nil
}

func (f *fakeJava) Close(path string) error {
	f.closes = append(f.closes, path)
	return nil
}

func (f *fakeJava) CompleteContext(ctx context.Context, path string, offset int) (int, []javalang.Item, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	f.asked, f.at = path, offset
	if f.complete == nil {
		return 0, nil, nil
	}
	return f.complete(path, offset)
}

func (f *fakeJava) Hover(path string, offset int) (int, int, string, error) {
	f.asked, f.at = path, offset
	if f.hover == nil {
		return 0, 0, "", nil
	}
	return f.hover(path, offset)
}

func (f *fakeJava) Definition(path string, offset int) ([]javalang.Location, error) {
	f.asked, f.at = path, offset
	if f.define == nil {
		return nil, nil
	}
	return f.define(path, offset)
}

func (f *fakeJava) References(path string, offset int) ([]javalang.Location, error) {
	if f.refer == nil {
		return nil, nil
	}
	return f.refer(path, offset)
}

func (f *fakeJava) CodeActions(path string, version uint64, start, end int, ds []javalang.Diagnostic) ([]javalang.Action, error) {
	if f.actions == nil {
		return nil, nil
	}
	return f.actions(path, version, start, end, ds)
}

// Implementation is asked together with Definition, which records the
// request: writing it here too would race.
func (f *fakeJava) Implementation(path string, offset int) ([]javalang.Location, error) {
	if f.implement == nil {
		return nil, nil
	}
	return f.implement(path, offset)
}

func (f *fakeJava) BuildFilesChanged(paths ...string) error {
	f.build = append(f.build, slices.Clone(paths))
	return nil
}

func (f *fakeJava) ResolveMainClasses() ([]javalang.MainClass, error) {
	return f.mainClasses, f.resolveErr
}

func (f *fakeJava) BuildWorkspace(mainClass, projectName string) (javalang.BuildStatus, error) {
	f.built = mainClass + "/" + projectName
	return f.buildStatus, f.buildErr
}

func (f *fakeJava) ResolveClasspath(mainClass, projectName string) ([]string, []string, error) {
	f.resolved = mainClass + "/" + projectName
	if f.resolveErr != nil {
		return nil, nil, f.resolveErr
	}
	var modules, classes []string
	if len(f.classPaths) > 0 {
		modules = f.classPaths[0]
	}
	if len(f.classPaths) > 1 {
		classes = f.classPaths[1]
	}
	return modules, classes, nil
}

func (f *fakeJava) starter(_ context.Context, project string, diag func(string, uint64, []javalang.Diagnostic), status func(javalang.Status, string)) (langServer, func(), error) {
	f.project, f.diag, f.status = project, diag, status
	return f, func() { f.stopped++ }, nil
}

// newJavaApp opens the sample with a fake language server whose
// notifications run where they are made, so a frame sends them.
func newJavaApp(t *testing.T, dir string) (*App, *fakeJava, *ui.Tester) {
	t.Helper()
	a := newApp(defaultState)
	a.branch = "dev"
	f := newFakeJava()
	a.java.syncQueue = true
	a.java.starter = f.starter
	a.OpenProject(dir)
	return a, f, ui.NewTester(a.View, 1280, 800)
}

// openDemo opens the sample and its DemoApplication.java.
func openDemo(t *testing.T, dir string) (*App, *fakeJava, *ui.Tester) {
	t.Helper()
	a, f, tt := newJavaApp(t, dir)
	click(t, tt, "src", "main", "java", "com", "example", "demo", "DemoApplication.java")
	return a, f, tt
}

const demoRel = "src/main/java/com/example/demo/DemoApplication.java"

func TestJavaStartsAndOpensDocument(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := newJavaApp(t, dir)
	if f.project != dir {
		t.Fatalf("starter project %q, want %q", f.project, dir)
	}
	if a.java.srv != f || a.java.status != javaStarting {
		t.Fatalf("server %v, status %d", a.java.srv, a.java.status)
	}
	click(t, tt, "src", "main", "java", "com", "example", "demo", "DemoApplication.java")
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	if _, ok := f.opened[file]; !ok {
		t.Fatalf("didOpen %v, want %s", f.opened, file)
	}
}

func TestJavaShutdownStopsServerBeforeExit(t *testing.T) {
	a, f, _ := openDemo(t, sampleProject(t))
	a.Shutdown()
	a.WaitForJavaShutdown()
	if f.stopped != 1 || len(f.closes) != 1 {
		t.Fatalf("stopped %d times, closed documents %v", f.stopped, f.closes)
	}
}

func TestJavaShutdownStopsServerAwaitingUI(t *testing.T) {
	a := newApp(defaultState)
	f := newFakeJava()
	a.java.starter = f.starter
	var pending asyncHost
	a.host.Run = pending.run
	a.startJava(t.TempDir())
	apply := pending.jobs[0]()
	a.Shutdown()
	a.WaitForJavaShutdown()
	apply()
	if f.stopped != 1 || a.java.srv != nil {
		t.Fatalf("stopped %d times, server %v", f.stopped, a.java.srv)
	}
}

func TestJavaDocumentSync(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	tb := a.tabs[a.active]
	opened := f.opened[file]
	tb.ed.Insert("// note\n")
	tt.Frame()
	if got, want := f.changes[file], tb.ed.Buffer.Version(); got != want || got <= opened {
		t.Errorf("didChange at %d, buffer at %d, opened at %d", got, want, opened)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Frame()
	if !slices.Contains(f.saves, file) {
		t.Errorf("didSave %v, want %s", f.saves, file)
	}
	click(t, tt, "Close DemoApplication.java")
	if !slices.Contains(f.closes, file) {
		t.Errorf("didClose %v, want %s", f.closes, file)
	}
}

func TestJavaDiagnosticsInProblems(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	tb := a.tabs[a.active]
	snap := tb.ed.Buffer.Snapshot()
	start := snap.LineStart(2)
	f.diag(file, snap.Version(), []javalang.Diagnostic{{Start: start, End: start + 1, Severity: 0, Message: "Type mismatch"}})
	tt.Frame()
	if got := tb.ed.Diagnostics(); len(got) != 1 || got[0].Message != "Type mismatch" {
		t.Fatalf("tab diagnostics %+v", got)
	}
	click(t, tt, "Problems (1)")
	if !tt.HasText("Type mismatch") || !tt.HasText("DemoApplication.java:3") {
		t.Fatalf("problems panel: %v", tt.Texts())
	}
	click(t, tt, "src/main/java/com/example/demo/DemoApplication.java:3")
	tt.Frame()
	if a.tabs[a.active].path != demoRel {
		t.Fatalf("active tab %q", a.tabs[a.active].path)
	}
	if line := a.tabs[a.active].ed.CursorPos().Line; line != 2 {
		t.Errorf("caret on line %d, want 2", line)
	}
}

// A run that does not compile opens Problems, not a dialog, with errors of
// files no tab has open, above the warnings.
func TestCompileErrorsOpenProblems(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := newJavaApp(t, dir)
	var dialogs []string
	a.host.ShowError = func(title, detail string) { dialogs = append(dialogs, title+": "+detail) }
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	f.diag(filepath.Join(dir, "A.java"), 0, []javalang.Diagnostic{{Severity: 1, Message: "Unused"}})
	f.diag(file, 0, []javalang.Diagnostic{{Start: 30, Line: 2, Severity: 0, Message: "Type mismatch"}})
	f.buildStatus = javalang.BuildWithErrors
	cfg, err := a.runStore.Upsert(runcfg.Config{Name: "Demo", Kind: runcfg.Application, MainClass: "com.example.demo.DemoApplication", JDK: os.Args[0]})
	if err != nil {
		t.Fatal(err)
	}
	a.startRun(cfg)
	tt.Frame()
	if len(dialogs) != 0 {
		t.Errorf("dialogs %q", dialogs)
	}
	if a.bottomTab != 3 || !a.showBottom || !tt.HasText("Problems (2)") || !tt.HasText("Couldn't run Demo: 1 compile error") {
		t.Fatalf("panel %d (%v): %v", a.bottomTab, a.showBottom, tt.Texts())
	}
	if ps := a.java.problems(); ps[0].message != "Type mismatch" {
		t.Errorf("first problem %+v, want the error", ps[0])
	}
	click(t, tt, demoRel+":3")
	tt.Frame()
	if len(a.tabs) == 0 || a.tabs[a.active].path != demoRel {
		t.Fatal("the click did not open the file")
	}
	if line := a.tabs[a.active].ed.CursorPos().Line; line != 2 {
		t.Errorf("caret on line %d, want 2", line)
	}
	a.startDebugConfig(cfg)
	if a.bottomTab != 3 || a.debug.phase != debugFailed {
		t.Errorf("debug: panel %d, phase %d, want Problems", a.bottomTab, a.debug.phase)
	}
	tt.Frame()
	if !tt.HasText("Couldn't debug Demo: 1 compile error") {
		t.Errorf("no banner: %v", tt.Texts())
	}
	click(t, tt, "Dismiss Compile Errors")
	tt.Frame()
	if tt.HasText("Couldn't debug Demo: 1 compile error") || !tt.HasText("Type mismatch") {
		t.Errorf("dismissed: %v", tt.Texts())
	}
	a.startRun(cfg)
	f.buildStatus = javalang.BuildSucceeded
	a.startRun(cfg)
	if a.compileFailed != "" {
		t.Errorf("the banner %q outlives a run that compiled", a.compileFailed)
	}
}

func TestJavaStatusBar(t *testing.T) {
	dir := sampleProject(t)
	_, f, tt := newJavaApp(t, dir)
	f.status(javalang.StatusImporting, "Importing Maven project")
	tt.Frame()
	if !tt.HasText("Importing Maven project") {
		t.Fatalf("importing not shown: %v", tt.Texts())
	}
	f.status(javalang.StatusOnline, "ServiceReady")
	tt.Frame()
	if !tt.HasText("jdtls: online") || tt.HasText("jdtls: ready") {
		t.Fatalf("service running without a project status: %v", tt.Texts())
	}
	f.status(javalang.StatusImporting, "Server message")
	tt.Frame()
	if !tt.HasText("jdtls: online") {
		t.Fatalf("server message replaced online status: %v", tt.Texts())
	}
	f.status(javalang.StatusReady, "")
	tt.Frame()
	if !tt.HasText("jdtls: ready") {
		t.Fatalf("status bar: %v", tt.Texts())
	}
	f.status(javalang.StatusOnline, "ServiceReady")
	tt.Frame()
	if !tt.HasText("jdtls: ready") {
		t.Fatalf("late ServiceReady replaced the project status: %v", tt.Texts())
	}
	f.status(javalang.StatusProjectIssues, "WARNING")
	tt.Frame()
	if !tt.HasText("jdtls: project issues") {
		t.Fatalf("project issues not shown: %v", tt.Texts())
	}
}

func TestJavaCompletionPrefersVariablesOnTie(t *testing.T) {
	a, f, tt := openDemo(t, sampleProject(t))
	ed := a.tabs[a.active].ed
	ed.Select(0, 0)
	f.complete = func(string, int) (int, []javalang.Item, error) {
		return 0, []javalang.Item{
			{Label: "Order", Kind: 7},
			{Label: "order", Kind: 6},
		}, nil
	}

	// With an empty query, the class and variable have the same fuzzy score.
	tt.Key(ui.Ctrl, ui.KeySpace)
	tt.Frame()
	if !tt.HasText("Order") || !tt.HasText("order") {
		t.Fatalf("completion list: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyTab)
	if got := ed.Buffer.Snapshot().Slice(0, len("order")); got != "order" {
		t.Fatalf("first completion inserted %q, want the variable", got)
	}
}

func TestJavaEditorFeatures(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	tb := a.tabs[a.active]

	tb.ed.Select(0, 0)
	before := tb.ed.Buffer.Version()
	calls := 0
	f.complete = func(file string, _ int) (int, []javalang.Item, error) {
		calls++
		if f.sent[file] <= before || f.sent[file] != tb.ed.Buffer.Version() {
			t.Errorf("completion saw document version %d, want %d", f.sent[file], tb.ed.Buffer.Version())
		}
		return 0, []javalang.Item{
			{Label: "println", Kind: 2, Insert: "println"},
			{Label: "printModule", Kind: 9},
		}, nil
	}
	var pending asyncHost
	run := a.host.Run
	a.host.Run = pending.run
	tt.Type("p")
	tt.Type("r")
	tt.Type("i")
	pending.flush(tt)
	a.host.Run = run
	if calls != 1 {
		t.Fatalf("sent %d completion requests for one burst of typing, want 1", calls)
	}
	tt.Frame()
	if f.asked != file || f.at != 3 {
		t.Errorf("completion asked of %q at %d", f.asked, f.at)
	}
	if !tt.HasText("println") || !tt.HasText("{}") {
		t.Fatalf("completion not shown: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyTab)
	if got := tb.ed.Buffer.Snapshot().Slice(0, len("println")); got != "println" {
		t.Fatalf("completion inserted %q, want println", got)
	}

	f.hover = func(string, int) (int, int, string, error) { return 0, 5, "String java.lang.String", nil }
	tb.ed.OnHover(editor.HoverRequest{Offset: 0, Version: tb.ed.Buffer.Version()})
	tt.Frame()
	if !tt.HasText("String java.lang.String") {
		t.Fatalf("hover not shown: %v", tt.Texts())
	}

	helloRel := "src/main/java/com/example/demo/HelloController.java"
	hello := filepath.Join(dir, filepath.FromSlash(helloRel))
	data, err := os.ReadFile(hello)
	if err != nil {
		t.Fatal(err)
	}
	offset := bytes.Index(data, []byte("public String hello"))
	if offset < 0 {
		t.Fatal("hello() not found")
	}
	// The server's location is the name's, where the caret goes.
	offset += len("public String ")
	line := bytes.Count(data[:offset], []byte("\n"))
	col := offset - (bytes.LastIndexByte(data[:offset], '\n') + 1)
	f.define = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: hello, Start: offset}}, nil
	}
	tb.ed.OnDefinition(0)
	tt.Frame()
	if a.tabs[a.active].path != helloRel {
		t.Fatalf("definition opened %q, want %q", a.tabs[a.active].path, helloRel)
	}
	if got := a.tabs[a.active].ed.CursorPos(); got != (editor.Pos{Line: line, Col: col}) {
		t.Errorf("caret at %+v, want line %d col %d", got, line, col)
	}
}

func TestBodyless(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"hello(String a);\n", true},
		{"hello(@Size(max = 3) String a) throws IOException;\n", true},
		{"hello(String a) {\n  x();\n}\n", false},
		{"hello = 3;\n", false},
		{"hello;\n", false},
	} {
		if got := bodyless([]byte(c.src), 0); got != c.want {
			t.Errorf("bodyless(%q) = %v", c.src, got)
		}
	}
	if bodyless(nil, 0) || bodyless([]byte("a();"), 9) {
		t.Error("bodyless out of range")
	}
}

func TestJavaDefinitionToImplementation(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	tb := a.tabs[a.active]

	ifaceRel := "src/main/java/com/example/demo/Greeter.java"
	implRel := "src/main/java/com/example/demo/GreeterImpl.java"
	iface := filepath.Join(dir, filepath.FromSlash(ifaceRel))
	impl := filepath.Join(dir, filepath.FromSlash(implRel))
	ifaceSrc := "package com.example.demo;\npublic interface Greeter {\n    String greet();\n}\n"
	implSrc := "package com.example.demo;\npublic class GreeterImpl implements Greeter {\n    public String greet() {\n        return \"hi\";\n    }\n}\n"
	os.WriteFile(iface, []byte(ifaceSrc), 0o644)
	os.WriteFile(impl, []byte(implSrc), 0o644)
	f.define = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: iface, Start: strings.Index(ifaceSrc, "greet")}}, nil
	}
	other := filepath.Join(dir, "Other.java")
	os.WriteFile(other, []byte("class Other {}\n"), 0o644)

	for _, c := range []struct {
		name  string
		impls []javalang.Location
		want  string
		line  int
	}{
		{"one implementation", []javalang.Location{{Path: impl, Start: strings.Index(implSrc, "greet")}}, implRel, 2},
		{"none", nil, ifaceRel, 2},
	} {
		// Each starts from the demo file, where a definition is asked.
		a.openAt(demoRel, 0)
		tt.Frame()
		tb = a.tabs[a.active]
		f.implement = func(string, int) ([]javalang.Location, error) { return c.impls, nil }
		tb.ed.OnDefinition(0)
		tt.Frame()
		if got := a.tabs[a.active].path; got != c.want {
			t.Errorf("%s: opened %q, want %q", c.name, got, c.want)
		}
		if got := a.tabs[a.active].ed.CursorPos().Line; got != c.line {
			t.Errorf("%s: caret on line %d, want %d", c.name, got, c.line)
		}
	}

	// Several: a list of them below the caret, and Enter opens the one
	// chosen.
	a.openAt(demoRel, 0)
	tt.Frame()
	tb = a.tabs[a.active]
	f.implement = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: impl, Start: strings.Index(implSrc, "greet")}, {Path: other}}, nil
	}
	tb.ed.OnDefinition(0)
	tt.Frame()
	tt.Frame()
	if a.tabs[a.active] != tb || !tb.ed.PopupShown() || !tt.HasText("Implementations  2") || !tt.HasText("GreeterImpl.java:3") || !tt.HasText("Other.java:1") {
		t.Fatalf("several: no list of them, %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.tabs[a.active].path; got != implRel {
		t.Errorf("several: Enter opened %q, want %q", got, implRel)
	}
	if got := a.tabs[a.active].ed.CursorPos(); got != (editor.Pos{Line: 2, Col: strings.Index("    public String greet", "greet")}) {
		t.Errorf("several: caret at %+v", got)
	}
}

// On a declaration's name, where a go to would stay, Cmd+click and the
// shortcut both list its usages: one opens it, several a list, none says
// so.
func TestGoToOnDeclarationListsUsages(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	demo := filepath.Join(dir, filepath.FromSlash(demoRel))
	data, _ := os.ReadFile(demo)
	name := bytes.Index(data, []byte("DemoApplication {"))
	userRel := "src/main/java/com/example/demo/User.java"
	user := filepath.Join(dir, filepath.FromSlash(userRel))
	userSrc := "package com.example.demo;\nclass User {\n    DemoApplication app;\n    DemoApplication other;\n}\n"
	os.WriteFile(user, []byte(userSrc), 0o644)
	f.define = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: demo, Start: name, End: name + len("DemoApplication")}}, nil
	}
	first := strings.Index(userSrc, "DemoApplication app")
	second := strings.Index(userSrc, "DemoApplication other")
	at := func(off int) javalang.Location {
		return javalang.Location{Path: user, Start: off, End: off + len("DemoApplication")}
	}
	ask := func(goTo func(), refs ...javalang.Location) *tab {
		t.Helper()
		a.openAt(demoRel, 0)
		tt.Frame()
		tb := a.tabs[a.active]
		tb.ed.Select(name+3, name+3)
		f.refer = func(string, int) ([]javalang.Location, error) { return refs, nil }
		goTo()
		tt.Frame()
		tt.Frame()
		return tb
	}
	click := func() { a.tabs[a.active].ed.OnDefinition(name + 3) }

	ask(click, at(first))
	if got := a.tabs[a.active].path; got != userRel {
		t.Fatalf("one usage: opened %q, want %q", got, userRel)
	}
	if got := a.tabs[a.active].ed.CursorPos(); got != (editor.Pos{Line: 2, Col: 4}) {
		t.Errorf("one usage: caret at %+v", got)
	}

	tb := ask(click, at(first), at(second))
	if a.tabs[a.active] != tb || !tt.HasText("Usages  2") || !tt.HasText("DemoApplication other;") {
		t.Fatalf("several usages: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.tabs[a.active].ed.CursorPos(); a.tabs[a.active].path != userRel || got != (editor.Pos{Line: 3, Col: 4}) {
		t.Errorf("several usages: Down, Enter opened %q at %+v", a.tabs[a.active].path, got)
	}

	// The shortcut, on a declaration with no implementations.
	tb = ask(a.GoToImplementation)
	if a.tabs[a.active] != tb || !tt.HasText("Nothing found") {
		t.Fatalf("no usages: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tb.ed.PopupShown() {
		t.Error("Escape left the list open")
	}
}

func TestGoToImplementationShortcut(t *testing.T) {
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	// A method with a body: Cmd+click stays on it, the shortcut goes on.
	baseRel := "src/main/java/com/example/demo/Base.java"
	subRel := "src/main/java/com/example/demo/Sub.java"
	base := filepath.Join(dir, filepath.FromSlash(baseRel))
	sub := filepath.Join(dir, filepath.FromSlash(subRel))
	baseSrc := "package com.example.demo;\npublic class Base {\n    public void run() { }\n}\n"
	subSrc := "package com.example.demo;\npublic class Sub extends Base {\n    @Override\n    public void run() { }\n}\n"
	os.WriteFile(base, []byte(baseSrc), 0o644)
	os.WriteFile(sub, []byte(subSrc), 0o644)
	f.define = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: base, Start: strings.Index(baseSrc, "run")}}, nil
	}
	f.implement = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: sub, Start: strings.Index(subSrc, "run")}}, nil
	}
	a.tabs[a.active].ed.OnDefinition(0)
	tt.Frame()
	if got := a.tabs[a.active].path; got != baseRel {
		t.Fatalf("click opened %q, want %q", got, baseRel)
	}
	a.openAt(demoRel, 0)
	tt.Frame()
	a.GoToImplementation()
	tt.Frame()
	if got := a.tabs[a.active].path; got != subRel {
		t.Errorf("shortcut opened %q, want %q", got, subRel)
	}
}

func TestGoToDoesNotWaitForSlowImplementation(t *testing.T) {
	defer func(d time.Duration) { implementationWait = d }(implementationWait)
	implementationWait = 50 * time.Millisecond
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	ifaceRel := "src/main/java/com/example/demo/Greeter.java"
	iface := filepath.Join(dir, filepath.FromSlash(ifaceRel))
	ifaceSrc := "package com.example.demo;\npublic interface Greeter {\n    String greet();\n}\n"
	os.WriteFile(iface, []byte(ifaceSrc), 0o644)
	f.define = func(string, int) ([]javalang.Location, error) {
		return []javalang.Location{{Path: iface, Start: strings.Index(ifaceSrc, "greet")}}, nil
	}
	release := make(chan struct{})
	defer close(release)
	f.implement = func(string, int) ([]javalang.Location, error) {
		<-release
		return []javalang.Location{{Path: filepath.Join(dir, "Other.java")}}, nil
	}
	a.tabs[a.active].ed.OnDefinition(0)
	tt.Frame()
	if got := a.tabs[a.active].path; got != ifaceRel {
		t.Errorf("opened %q, want the definition %q", got, ifaceRel)
	}
}

func TestInlineErrorsSetting(t *testing.T) {
	defer func(d string) { dataDir = d }(dataDir)
	dataDir = t.TempDir()
	defer func() { prefs = defaultSettings }()
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	tb := a.tabs[a.active]
	snap := tb.ed.Buffer.Snapshot()
	start := snap.LineStart(4)
	f.diag(file, snap.Version(), []javalang.Diagnostic{{Start: start, End: start + 1, Severity: 1, Message: "Unused import\nmore"}})
	tt.Frame()
	if n := len(a.java.inlays[demoRel]); n != 1 {
		t.Fatalf("inlays %d, want 1", n)
	}
	// The panel takes the room the Java section would need.
	click(t, tt, "Hide Panel  ⌘J · ⌃`", "Settings  ⌘,", "Show problems inline")
	tt.Frame()
	if prefs.InlineErrors || len(a.java.inlays[demoRel]) != 0 {
		t.Errorf("setting %v, inlays %d", prefs.InlineErrors, len(a.java.inlays[demoRel]))
	}
	if LoadSettings().InlineErrors {
		t.Error("the setting was not kept")
	}
	click(t, tt, "Show problems inline")
	tt.Frame()
	if !prefs.InlineErrors || len(a.java.inlays[demoRel]) != 1 {
		t.Errorf("back on: setting %v, inlays %d", prefs.InlineErrors, len(a.java.inlays[demoRel]))
	}
}

func TestInlineErrorsOnePerLine(t *testing.T) {
	defer func() { prefs = defaultSettings }()
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	snap := a.tabs[a.active].ed.Buffer.Snapshot()
	start := snap.LineStart(4)
	f.diag(file, snap.Version(), []javalang.Diagnostic{
		{Start: start, End: start + 1, Severity: 1, Message: "Generating equals"},
		{Start: start, End: start, Severity: 0, Message: "Cannot resolve"},
		{Start: start, End: start + 1, Severity: 1, Message: "Generating equals"},
	})
	tt.Frame()
	inlays := a.java.inlays[demoRel]
	if len(inlays) != 1 || inlays[0].Text != " Cannot resolve (+2)" {
		t.Errorf("inlays %+v, want the error alone, counting the rest", inlays)
	}
	if n := len(a.java.problems()); n != 3 {
		t.Errorf("problems %d, want all 3 listed", n)
	}
}

func TestInlineErrorsSkipTasks(t *testing.T) {
	defer func() { prefs = defaultSettings }()
	dir := sampleProject(t)
	a, f, tt := openDemo(t, dir)
	file := filepath.Join(dir, filepath.FromSlash(demoRel))
	snap := a.tabs[a.active].ed.Buffer.Snapshot()
	f.diag(file, snap.Version(), []javalang.Diagnostic{
		{Start: snap.LineStart(4), End: snap.LineStart(4) + 1, Severity: 2, Message: "TODO fix this", Code: jdtTaskProblem},
		{Start: snap.LineStart(5), End: snap.LineStart(5) + 1, Severity: 0, Message: "Cannot resolve"},
	})
	tt.Frame()
	inlays := a.java.inlays[demoRel]
	if len(inlays) != 1 || inlays[0].Text != " Cannot resolve" {
		t.Errorf("inlays %+v, want the error alone, not the task", inlays)
	}
	if n := len(a.java.problems()); n != 2 {
		t.Errorf("problems %d, want the task still listed", n)
	}
}

func TestBuildPageTasks(t *testing.T) {
	dir := sampleProject(t)
	// A wrapper, so the command line is the project's own, not PATH's.
	if err := os.WriteFile(filepath.Join(dir, "mvnw"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a, _, tt := newJavaApp(t, dir)
	click(t, tt, "Build")
	tt.Frame()
	if !tt.HasText("compile") || !tt.HasText("package") {
		t.Fatalf("no tasks: %v", tt.Texts())
	}
	click(t, tt, "package")
	tt.Frame()
	if a.builds.selectedTask != "package" {
		t.Errorf("selected task %q", a.builds.selectedTask)
	}
	if !tt.HasText("mvnw package") {
		t.Errorf("no command line: %v", tt.Texts())
	}
	// A JDK's download, then its failure, show in the status bar.
	a.java.status, a.java.downloading = javaStarting, true
	a.java.progress = setup.Progress{Name: "jdk", Done: 3 << 20, Total: -1}
	tt.Frame()
	if !tt.HasText("Downloading jdk 3 MB") {
		t.Fatalf("no progress: %v", tt.Texts())
	}
	a.java.err = errors.New("no JDK 25 found")
	a.javaSetStatus(javalang.StatusError, "")
	tt.Frame()
	if !tt.HasText("jdtls: failed") {
		t.Errorf("failure not shown: %v", tt.Texts())
	}
}

func TestBuildPageWithoutBuildSystem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(defaultState)
	a.OpenProject(dir)
	tt := ui.NewTester(a.View, 1280, 800)
	click(t, tt, "Build")
	tt.Frame()
	if !tt.HasText("No Maven or Gradle build") {
		t.Fatalf("no explanation: %v", tt.Texts())
	}
}

func TestBuildFilesChangedOffersSync(t *testing.T) {
	dir := sampleProject(t)
	a := newApp(defaultState)
	a.branch = "dev"
	var changed func([]string)
	a.host.Watch = func(_ string, fn func([]string)) func() { changed = fn; return func() {} }
	f := newFakeJava()
	a.java.syncQueue = true
	a.java.starter = f.starter
	a.OpenProject(dir)
	tt := ui.NewTester(a.View, 1280, 800)
	pom := filepath.Join(dir, "pom.xml")
	data, err := os.ReadFile(pom)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pom, append(data, []byte("<!-- edited -->\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	changed([]string{"."})
	tt.Frame()
	if !tt.HasText("Build files changed — Sync") {
		t.Fatalf("no sync offer: %v", tt.Texts())
	}
	click(t, tt, "Build files changed — Sync")
	tt.Frame()
	if len(f.build) != 1 || !slices.Contains(f.build[0], pom) {
		t.Fatalf("BuildFilesChanged %v, want %s", f.build, pom)
	}
	if a.java.buildChanged {
		t.Error("the offer stayed after the sync")
	}
}
