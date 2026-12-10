// Package langtest checks texts (lang.Texts): Say.s.
package langtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/svanichkin/say/lang"
)

var verb = regexp.MustCompile(`%[a-z]`)

// keys are the texts' keys as file names them (its constants of type Key).
func keys(t *testing.T, file string) []lang.Key {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []lang.Key
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, sp := range g.Specs {
			v, ok := sp.(*ast.ValueSpec)
			if !ok {
				continue
			}
			typ := fmt.Sprint(v.Type)
			if s, ok := v.Type.(*ast.SelectorExpr); ok {
				typ = s.Sel.Name
			}
			if typ == "Key" {
				out = append(out, lang.Key(v.Names[0].Name))
			}
		}
	}
	return out
}

// Complete checks that every text file names has an English text and that
// every language Say speaks says every text, with the same values put
// in, in the same order, and with as many lines as English (the status
// screens' heading is the first line); no language has a text file does
// not name.
func Complete(t *testing.T, file string, texts *lang.Texts) {
	t.Helper()
	ks, en := keys(t, file), texts.In("en")
	if len(ks) == 0 {
		t.Fatalf("%s names no texts", file)
	}
	known := map[lang.Key]bool{}
	for _, k := range ks {
		known[k] = true
		if en[k] == "" {
			t.Errorf("%s: no English text", k)
		}
	}
	codes := lang.Supported()
	if len(codes) != 40 {
		t.Errorf("%d languages, want 40", len(codes))
	}
	for _, code := range codes {
		table := texts.In(code)
		for _, k := range ks {
			s, want := table[k], en[k]
			if s == "" {
				t.Errorf("%s: text %s missing", code, k)
				continue
			}
			if got, exp := verb.FindAllString(s, -1), verb.FindAllString(want, -1); !slices.Equal(got, exp) {
				t.Errorf("%s: text %s has %v, English has %v: %q", code, k, got, exp, s)
			}
			if strings.Count(s, "\n") != strings.Count(want, "\n") {
				t.Errorf("%s: text %s has %d lines, English %d: %q", code, k, strings.Count(s, "\n")+1, strings.Count(want, "\n")+1, s)
			}
		}
		for k := range table {
			if !known[k] {
				t.Errorf("%s: text %s that %s does not name", code, k, file)
			}
		}
	}
}
