package pageview

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/svanichkin/say/desk/model"
)

// Every look draws every kind of page and of row the model has: Windows' and
// Linux' name it (model.RowNext, model.PageHello), Apple's and Android's by
// its name in Screen's JSON ("next", "hello"). A kind added to the model and
// left out of one of them is found here, not on that system's screen.
func TestEveryLook(t *testing.T) {
	rows, pages := kindsOf(t, "RowKind"), kindsOf(t, "PageKind")
	if len(rows) != len(kinds) || len(pages) != len(pageKinds) {
		t.Fatalf("the model has %d kinds of row, Screen names %d; of page %d, %d", len(rows), len(kinds), len(pages), len(pageKinds))
	}
	for look, dir := range map[string]string{"Windows": "../win", "Linux": "../gtk"} {
		drawn := namedIn(t, dir)
		for _, k := range append(append([]string{}, rows...), pages...) {
			if !drawn[k] && k != "PageLines" { // no other: its lines
				t.Errorf("%s (%s) does not draw model.%s", look, dir, k)
			}
		}
	}
	const android = "../../mobile/android/app/src/main/java/ru/at/say/Menu.kt"
	for look, file := range map[string]string{"Apple": "../apple/Menu.swift", "Android": android} {
		src := source(t, file)
		for i, k := range rows {
			if name := kinds[model.RowKind(i)]; !drawsRow(src, name) {
				t.Errorf("%s (%s) does not draw %q (model.%s)", look, file, name, k)
			}
		}
		for i, k := range pages {
			if name := pageKinds[model.PageKind(i)]; k != "PageLines" && !regexp.MustCompile(`\bpage\??\.kind == "`+name+`"`).MatchString(src) {
				t.Errorf("%s (%s) does not draw the page %q (model.%s)", look, file, name, k)
			}
		}
	}
}

// Every look has a picture of its own for every sign of the model's
// (model.Icon): none of a tab or a part is a folder on one system alone.
func TestEverySign(t *testing.T) {
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`return "([\w-]+)"`).FindAllStringSubmatch(source(t, "../model/icon.go"), -1) {
		names[m[1]] = m[1] != "folder" // any other part: the rest
	}
	if len(names) < 10 {
		t.Fatalf("the model's signs: %v", names)
	}
	for look, file := range map[string]string{"Windows": "../win/nav_windows.go", "Linux": "../gtk/nav.go", "Apple": "../apple/Menu.swift",
		"Android": "../../mobile/android/app/src/main/java/ru/at/say/Menu.kt"} {
		src := source(t, file)
		for name, own := range names {
			if own && !regexp.MustCompile(`(case )?"`+name+`"(:| ->)`).MatchString(src) {
				t.Errorf("%s (%s) has no picture of %q", look, file, name)
			}
		}
	}
}

// drawsRow: the source has a branch for a line of that kind: a switch's (case
// "link", "bar":; "link", "bar" ->) or a comparison (kind == "next").
func drawsRow(src, name string) bool {
	q := `"` + name + `"`
	return regexp.MustCompile(`(?m)^\s*case ("\w+", )*` + q + `(, "\w+")*:|^\s*("\w+", )*` + q + `(, "\w+")* ->|\bkind == ` + q).MatchString(src) // not a word of an item's: its icon, its act
}

// kindsOf is the names of the model's constants of that type, in order (from 0).
func kindsOf(t *testing.T, typ string) (names []string) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "../model/rows.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		if id, ok := g.Specs[0].(*ast.ValueSpec).Type.(*ast.Ident); !ok || id.Name != typ {
			continue
		}
		for _, s := range g.Specs {
			names = append(names, s.(*ast.ValueSpec).Names[0].Name)
		}
	}
	return names
}

// namedIn is the names of package model the sources in dir use, whatever
// system they are built for, their tests left out.
func namedIn(t *testing.T, dir string) map[string]bool {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	names := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok && x.Name == "model" {
					names[s.Sel.Name] = true
				}
			}
			return true
		})
	}
	return names
}

func source(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
