package lang

import (
	"testing"

	core "github.com/svanichkin/saycore/lang"
	"github.com/svanichkin/saycore/lang/langtest"
)

func TestTextsComplete(t *testing.T) { langtest.Complete(t, "lang.go", texts) }

func TestFlagWins(t *testing.T) {
	defer core.Set("en")
	Init([]string{"host", "-lang", "de"})
	if core.Code() != "de" {
		t.Fatalf("-lang de: %s", core.Code())
	}
	Init([]string{"--lang=ru"})
	if core.Code() != "ru" || T(TrayOpen) == "" || T(TrayOpen) == texts.In("en")[TrayOpen] {
		t.Fatalf("--lang=ru: %s %q", core.Code(), T(TrayOpen))
	}
}
