//go:build darwin && !ios

package apple

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Every question the screens ask has its answer, and none is left over.
func TestEveryQuestionHasItsAnswer(t *testing.T) {
	src := ""
	files, err := filepath.Glob("mac/*.swift")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`Go\.ask\("([^"]+)"`).FindAllStringSubmatch(src, -1) {
		names[m[1]] = true
		if asked[m[1]] == nil {
			t.Errorf("the screens ask %s: no answer", m[1])
		}
	}
	for n := range asked {
		if !names[n] {
			t.Errorf("%s is never asked", n)
		}
	}
}

func TestAsk(t *testing.T) {
	if js, _ := ask("callview.FaceRatio", `["",1.5]`); js != `{"v":1.5}` {
		t.Errorf("a value: %s", js)
	}
	if js, _ := ask("menus.OpenCard", `["/nothing/card.vcf"]`); js == "{}" {
		t.Error("no item, no error")
	}
	if js, _ := ask("nothing", "[]"); js != `{"e":"say: nothing([])"}` {
		t.Errorf("not a question: %s", js)
	}
	if _, b := ask("api.Noise", "[8,4]"); len(b) != 8*4*4 {
		t.Errorf("a picture's bytes: %d", len(b))
	}
}
