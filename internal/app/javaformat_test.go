package app

import (
	"testing"

	"megafactory/internal/javalang"
)

func (f *fakeJava) Format(path string, version uint64, start, end, _ int, _ bool) ([]javalang.TextEdit, error) {
	return f.format(path, version, start, end)
}

func (f *fakeJava) OptimizeImports(path string, version uint64) ([]javalang.TextEdit, error) {
	return f.imports(path, version)
}

func TestReformatJavaSelection(t *testing.T) {
	a, f, tt := openDemo(t, sampleProject(t))
	ed := a.tabs[a.active].ed
	ed.Buffer.Set("class Demo{int x;}")
	ed.Select(11, 17)
	version := ed.Buffer.Version()
	f.format = func(path string, gotVersion uint64, start, end int) ([]javalang.TextEdit, error) {
		if path != a.abs(demoRel) || f.sent[path] != version || gotVersion != version || start != 11 || end != 17 {
			t.Fatalf("format of %s at version %d (sent %d), range %d:%d", path, gotVersion, f.sent[path], start, end)
		}
		return []javalang.TextEdit{{Start: 11, End: 11, NewText: " "}, {Start: 17, End: 17, NewText: " "}}, nil
	}

	key := a.keys.Binding("reformatJava")
	tt.Key(key.Mods, key.Key)
	if got := ed.Buffer.String(); got != "class Demo{ int x; }" {
		t.Fatalf("formatted text %q", got)
	}
	if !ed.Buffer.Undo() || ed.Buffer.String() != "class Demo{int x;}" {
		t.Fatalf("undo left %q", ed.Buffer.String())
	}
}

func TestOptimizeImportsIgnoresLateEdits(t *testing.T) {
	a, f, _ := openDemo(t, sampleProject(t))
	buf := a.tabs[a.active].ed.Buffer
	const source = "import java.util.List;\nclass Demo {}"
	buf.Set(source)
	f.imports = func(path string, version uint64) ([]javalang.TextEdit, error) {
		if path != a.abs(demoRel) || f.sent[path] != version {
			t.Fatalf("imports requested for %s at version %d (sent %d)", path, version, f.sent[path])
		}
		return []javalang.TextEdit{{End: len("import java.util.List;\n")}}, nil
	}

	var pending asyncHost
	a.host.Run = pending.run
	a.OptimizeImports()
	apply := pending.jobs[0]()
	buf.Set(source + "\n")
	apply()
	if got := buf.String(); got != source+"\n" {
		t.Fatalf("late edit changed the buffer to %q", got)
	}

	a.OptimizeImports()
	pending.jobs[1]()()
	if got := buf.String(); got != "class Demo {}\n" {
		t.Fatalf("optimized text %q", got)
	}
	if !buf.Undo() || buf.String() != source+"\n" {
		t.Fatalf("undo left %q", buf.String())
	}
}
