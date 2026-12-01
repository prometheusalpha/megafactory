package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"megafactory/internal/javalang"

	"github.com/egoist/mygo/ui/editor"
)

func TestLombokBuilderAnnotation(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"@SuperBuilder", true},
		{"@Builder", true},
		{"@lombok.experimental.SuperBuilder", true},
		{" @Builder(builderMethodName = \"builder\") ", true},
		{"@Getter", false},
		{"name", false},
	} {
		data := []byte(c.src)
		loc := javalang.Location{Start: 0, End: len(data)}
		if got := lombokBuilderAnnotation(data, loc); got != c.want {
			t.Errorf("lombokBuilderAnnotation(%q) = %v, want %v", c.src, got, c.want)
		}
	}
	if lombokBuilderAnnotation([]byte("@Builder"), javalang.Location{Start: -1, End: 3}) ||
		lombokBuilderAnnotation([]byte("@Builder"), javalang.Location{Start: 9, End: 3}) {
		t.Error("out of range annotation accepted")
	}
}

func TestJavaIdentifierAt(t *testing.T) {
	const src = `Child c = Child.builder().name("x").age(1).build();`
	buf := editor.NewBuffer(src)
	for _, c := range []struct {
		at   int
		want string
	}{
		{strings.Index(src, "name(\"x\")") + 1, "name"},
		{strings.Index(src, "name(\"x\")") + 3, "name"},
		{strings.Index(src, ".age(1)") + 2, "age"},
		{strings.Index(src, ".builder()"), ""},
		{-1, ""},
		{len(src), ""},
	} {
		if got := javaIdentifierAt(buf, c.at); got != c.want {
			t.Errorf("javaIdentifierAt(%d) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestLombokFieldRange(t *testing.T) {
	const src = `package p;

@SuperBuilder
public class Base {
    private String name;
    private final int age = 1;
    private String first, second;

    public void name(int x) {
        int local = x;
    }
}
`
	for _, c := range []struct {
		name  string
		depth int
		want  string
	}{
		{"name", 1, "private String name;"},
		{"age", 1, "private final int age"},
		{"second", 1, "private String first, second;"},
		{"local", 1, ""},
		{"name", 2, ""},
		{"", 1, ""},
	} {
		start, end, ok := lombokFieldRange([]byte(src), c.name, c.depth)
		if c.want == "" {
			if ok {
				t.Errorf("lombokFieldRange(%q, %d) = %q, want none", c.name, c.depth, src[start:end])
			}
			continue
		}
		if !ok || src[start:end] != c.name {
			t.Errorf("lombokFieldRange(%q, %d) = (%d,%d,%v), want a %q field", c.name, c.depth, start, end, ok, c.name)
			continue
		}
		if line := strings.TrimSpace(src[strings.LastIndexByte(src[:start], '\n')+1:]); !strings.HasPrefix(line, c.want) {
			t.Errorf("lombokFieldRange(%q, %d) found %q, want %q", c.name, c.depth, line, c.want)
		}
	}

	// An annotation in a nested class reaches the field one level deeper.
	const nested = `package p;

class Outer {
    @SuperBuilder
    static class Inner {
        private String code;
    }
}
`
	ann := strings.Index(nested, "@SuperBuilder")
	if depth := javaLineDepth([]byte(nested), ann); depth != 1 {
		t.Fatalf("depth of nested annotation = %d, want 1", depth)
	}
	start, end, ok := lombokFieldRange([]byte(nested), "code", 2)
	if !ok || nested[start:end] != "code" {
		t.Errorf("nested field = (%d,%d,%v), want code", start, end, ok)
	}
}

func TestJavaDefinitionOfLombokBuilderField(t *testing.T) {
	dir := sampleProject(t)
	baseRel := "src/main/java/com/example/demo/Base.java"
	childRel := "src/main/java/com/example/demo/Child.java"
	const baseSrc = `package com.example.demo;

import lombok.experimental.SuperBuilder;

@SuperBuilder
public class Base {
    private String name;
}
`
	const childSrc = `package com.example.demo;

import lombok.experimental.SuperBuilder;

@SuperBuilder
public class Child extends Base {
    private int age;

    public static void main(String[] args) {
        Child c = Child.builder().name("x").age(1).build();
    }
}
`
	for rel, src := range map[string]string{baseRel: baseSrc, childRel: childSrc} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, f, tt := newJavaApp(t, dir)
	click(t, tt, "src", "main", "java", "com", "example", "demo", "Child.java")

	for _, c := range []struct {
		setter string
		rel    string
		src    string
		field  string
	}{
		{`.name("x")`, baseRel, baseSrc, "private String name;"},
		{`.age(1)`, childRel, childSrc, "private int age;"},
	} {
		click(t, tt, "Child.java")
		at := strings.Index(childSrc, c.setter) + 1
		ann := strings.Index(c.src, "@SuperBuilder")
		f.define = func(string, int) ([]javalang.Location, error) {
			return []javalang.Location{{
				Path:  filepath.Join(dir, filepath.FromSlash(c.rel)),
				Start: ann,
				End:   ann + len("@SuperBuilder"),
			}}, nil
		}
		a.tabs[a.active].ed.OnDefinition(at)
		tt.Frame()
		if f.at != at {
			t.Errorf("definition asked at %d, want %d", f.at, at)
		}
		if got, want := a.tabs[a.active].path, c.rel; got != want {
			t.Fatalf("definition opened %q, want %q", got, want)
		}
		field := strings.Index(c.src, c.field) + len("private ")
		field += strings.Index(c.src[field:], " ") + 1
		line := strings.Count(c.src[:field], "\n")
		col := field - (strings.LastIndexByte(c.src[:field], '\n') + 1)
		if got, want := a.tabs[a.active].ed.CursorPos(), (editor.Pos{Line: line, Col: col}); got != want {
			t.Errorf("caret at %+v, want line %d col %d", got, line, col)
		}
	}
}
