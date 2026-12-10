package lang_test

import (
	"testing"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/lang/langtest"
)

func TestTextsComplete(t *testing.T) { langtest.Complete(t, "lang.go", lang.Own()) }

func TestFlagWins(t *testing.T) {
	defer lang.Set("en")
	lang.Init([]string{"host", "-lang", "de"})
	if lang.Language() != "de" {
		t.Fatalf("-lang de: %s", lang.Language())
	}
	lang.Init([]string{"--lang=ru"})
	if lang.Language() != "ru" || lang.T(lang.TrayOpen) == "" || lang.T(lang.TrayOpen) == lang.Own().In("en")[lang.TrayOpen] {
		t.Fatalf("--lang=ru: %s %q", lang.Language(), lang.T(lang.TrayOpen))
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
		if got := lang.Match(tag); got != want {
			t.Errorf("Match(%q) = %q; want %q", tag, got, want)
		}
	}
	for _, tag := range []string{"", "C", "xx-YY", "ar"} {
		if got := lang.Match(tag); got != "" {
			t.Errorf("Match(%q) = %q, want none", tag, got)
		}
	}
}

func TestSet(t *testing.T) {
	defer lang.Set("en")
	if !lang.Set("ja-JP") || lang.Language() != "ja" || lang.T(lang.HomeGhost) == "" {
		t.Fatalf("ja: %s %q", lang.Language(), lang.T(lang.HomeGhost))
	}
	if lang.Set("xx") || lang.Language() != "ja" {
		t.Fatal("a language not spoken was set")
	}
	lang.Set("en")
	if got := lang.T(lang.HomeGhost); got != lang.Own().In("en")[lang.HomeGhost] {
		t.Fatalf("English: %q", got)
	}
}
