package lang

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var verb = regexp.MustCompile(`%[a-z]`)

// keys are the texts' keys as lang.go names them (its constants).
func keys(t *testing.T) []Key {
	f, err := parser.ParseFile(token.NewFileSet(), "lang.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []Key
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
			for _, sp := range g.Specs {
				if v, ok := sp.(*ast.ValueSpec); ok && fmt.Sprint(v.Type) == "Key" {
					out = append(out, Key(v.Names[0].Name))
				}
			}
		}
	}
	return out
}

// Every text lang.go names has its key as its value and an English text;
// every language says every text, with the same values put in, in the
// same order, and with as many lines as English (the status screens'
// heading is the first line); no file has a text lang.go does not name.
func TestTablesComplete(t *testing.T) {
	ks := keys(t)
	known := map[Key]bool{}
	for _, k := range ks {
		known[k] = true
		if en[k] == "" {
			t.Errorf("%s: no English text", k)
		}
	}
	if len(tables) != 40 {
		t.Errorf("%d languages, want 40", len(tables))
	}
	for code, table := range tables {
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
				t.Errorf("%s: text %s that lang.go does not name", code, k)
			}
		}
	}
}

func TestMatch(t *testing.T) {
	for tag, want := range map[string]string{
		"ru":          "ru",
		"ru-RU":       "ru",
		"ru_RU.UTF-8": "ru",
		"pt-BR":       "pt",
		"zh-Hans-CN":  "zh",
		"zh-TW":       "zh-Hant",
		"zh-Hant-HK":  "zh-Hant",
		"no":          "nb",
		"nn-NO":       "nb",
		"EN-us":       "en",
	} {
		if got, ok := Match(tag); !ok || got != want {
			t.Errorf("Match(%q) = %q, %v; want %q", tag, got, ok, want)
		}
	}
	for _, tag := range []string{"", "C", "xx-YY", "ar"} {
		if got, ok := Match(tag); ok {
			t.Errorf("Match(%q) = %q, want none", tag, got)
		}
	}
}

func TestFlagWins(t *testing.T) {
	defer current.Store(nil)
	Init([]string{"host", "-lang", "de"})
	if Code() != "de" {
		t.Fatalf("-lang de: %s", Code())
	}
	Init([]string{"--lang=ja"})
	if Code() != "ja" || T(Retry, 3) != "3 秒後に再試行" {
		t.Fatalf("--lang=ja: %s %q", Code(), T(Retry, 3))
	}
	current.Store(nil)
	if T(Attempt, 2) != "Attempt #2" {
		t.Fatalf("English by default: %q", T(Attempt, 2))
	}
}
