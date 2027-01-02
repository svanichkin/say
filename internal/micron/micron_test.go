package micron

import (
	"strings"
	"testing"
)

func TestLines(t *testing.T) {
	got := Lines("#ignored\n>Test\n`Fabc`*Hi`*\n`[Help`:/page/help.mu]\n`[Send`:/page/send.mu`name]\n`[Open`https://x]\n\\>q\x1b\u202e\n`=\n`[not a link`:/page/help.mu]\n`=")
	if len(got) != 7 || !got[0].Heading || got[1].Text != "Hi" || got[2].Target != "/page/help.mu" || got[3].Target != "" || got[4].Target != "" || got[5].Text != ">q" || got[6].Target != "" {
		t.Fatal(got)
	}
	if len(Lines(strings.Repeat("`[x`:/page/help.mu]", 500))) > 128 {
		t.Fatal("row limit")
	}
}

func TestForm(t *testing.T) {
	doc := Lines("Тема `<topic`>\n`<?|opt|one|*`One>\n`<?|opt|two`Two>\n`<other`private>\n`[Find`:/page/q.mu`topic|opt|action=find]")
	if len(doc) != 5 || doc[0].Text != "Тема" || doc[4].Target != "/page/q.mu" {
		t.Fatal(doc)
	}
	fields, ok := Values(doc, 4, map[int]string{0: "звук", 2: "1"})
	if !ok || len(fields) != 2 || fields["topic"][0] != "звук" || strings.Join(fields["opt"], ",") != "one,two" || Variables(doc[4].Submit)["action"] != "find" {
		t.Fatal(fields)
	}
	for _, sel := range []string{"topic|topic", "topic|topic=x", "missing", "action=x|action=y", "*", "topic|"} {
		bad := Lines("`<topic`>\n`[x`:/page/q.mu`" + sel + "]")
		if bad[1].Target != "" {
			t.Fatal(sel, bad)
		}
	}
}
