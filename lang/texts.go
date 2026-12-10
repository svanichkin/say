package lang

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	locale "github.com/jeandeaual/go-locale"
)

// Key names a text: its name in the texts' files (texts/<code>.json, one
// a language, English the default; the same files every project of Say
// takes its texts from).
type Key string

// The texts, by language code (texts/<code>.json). The status screens
// take a heading (in capitals, where the script has them) on the first
// line and the details below it. A language written right to left is not
// among them: the terminal's grid lays text out left to right.
//
//go:embed texts/*.json
var files embed.FS

var own = Load(files)

// Texts are Say's texts: a table a language.
type Texts struct{ tables map[string]map[Key]string }

// Load reads texts/<code>.json of files, one a language, English (en)
// filling any gap.
func Load(files fs.FS) *Texts {
	out := map[string]map[Key]string{}
	names, err := fs.Glob(files, "texts/*.json")
	if err != nil {
		panic(err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			panic(err)
		}
		t := map[Key]string{}
		if err := json.Unmarshal(data, &t); err != nil {
			panic(fmt.Sprintf("lang: %s: %v", name, err))
		}
		out[strings.TrimSuffix(path.Base(name), ".json")] = t
	}
	return &Texts{out}
}

// T is the text for k in the language in use (English where it has none),
// with args put in as fmt does.
func (t *Texts) T(k Key, args ...any) string {
	s := t.tables[Language()][k]
	if s == "" {
		s = t.tables["en"][k]
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Own are Say's texts, for the tests.
func Own() *Texts { return own }

// In is the table of a language (nil: none), for the tests.
func (t *Texts) In(code string) map[Key]string { return t.tables[code] }

var current atomic.Pointer[string]

// Language is the language in use (its code: ru, en, zh-Hant).
func Language() string {
	if c := current.Load(); c != nil {
		return *c
	}
	return "en"
}

// T is the text for k in the language in use, with args put in as fmt does.
func T(k Key, args ...any) string { return own.T(k, args...) }

// Supported lists the language codes Say speaks.
func Supported() []string {
	out := make([]string, 0, len(own.tables))
	for c := range own.tables {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Match finds the language Say speaks for a tag (ru, pt-BR, zh_TW.UTF-8 and
// the like); "": it speaks none of it.
func Match(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(t, ".@"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(t, "_", "-")
	if t == "" {
		return ""
	}
	base, region, _ := strings.Cut(t, "-")
	switch base {
	case "zh":
		if strings.Contains(t, "hant") || slices.Contains([]string{"tw", "hk", "mo"}, region) {
			return "zh-Hant"
		}
		return "zh"
	case "no", "nn":
		base = "nb"
	}
	if _, ok := own.tables[base]; ok {
		return base
	}
	return ""
}

// Set picks the language for a tag; false when Say does not speak it.
func Set(tag string) bool {
	code := Match(tag)
	ok := code != ""
	if ok {
		current.Store(&code)
	}
	return ok
}

// UseSystem picks the first of the system's preferred languages that Say
// speaks, else leaves English.
func UseSystem() {
	tags, _ := locale.GetLocales()
	if len(tags) == 0 {
		if t, err := locale.GetLocale(); err == nil {
			tags = []string{t}
		}
	}
	for _, t := range tags {
		if Set(t) {
			return
		}
	}
}

// SetLanguages picks the language from an app's preferred ones (the
// system's, comma-separated, as "ru-RU,en-US"): the first Say speaks, else
// English. Before the menus are made: their words are made in it.
func SetLanguages(tags string) {
	for _, t := range strings.Split(tags, ",") {
		if Set(strings.TrimSpace(t)) {
			return
		}
	}
}
