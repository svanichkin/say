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

func TestFormBoundary(t *testing.T) {
	radio := Lines("`<^|room|one|*`One>\n`<^|room|two`Two>\n`[Go`:/page/chat.mu`room]")
	if len(radio) != 3 || radio[2].Target == "" {
		t.Fatal(radio)
	}
	if _, ok := Values(radio, 2, map[int]string{1: "1"}); ok {
		t.Fatal("two choices")
	}
	got, ok := Values(radio, 2, map[int]string{0: "0", 1: "1"})
	if !ok || strings.Join(got["room"], ",") != "two" {
		t.Fatal(got)
	}
	for _, i := range []int{-1, 0, 3} {
		if _, ok := Values(radio, i, nil); ok {
			t.Fatal(i)
		}
	}
	for _, entry := range []string{"x|a", "!|a", "?|a", "?|a|", "?|a|1|bad", "?|a|1|*|more", "|a|b", "a b"} {
		if _, ok := input(entry, ""); ok {
			t.Fatal(entry)
		}
	}
	for _, doc := range []string{"`<a`x>\n`<a`y>", "`<a`x>\n`<?|a|1`yes>"} {
		rows := Lines(doc + "\n`[Go`:/page/q.mu`a]")
		last := rows[len(rows)-1]
		if last.Target != "" || last.Submit != "" {
			t.Fatal("ambiguous submission")
		}
	}
	lines := Lines("`<a`preset>\n`[Go`:/page/q.mu`a]")
	for _, bad := range []string{"\n", "\xff", strings.Repeat("x", 1025)} {
		if _, ok := Values(lines, 1, map[int]string{0: bad}); ok {
			t.Fatal("bad edit")
		}
	}
	if v, ok := Values(lines, 1, map[int]string{0: ""}); !ok || len(v["a"]) != 1 || v["a"][0] != "" {
		t.Fatal("default restored")
	}
}

func TestLiteralAndIncompleteMarkup(t *testing.T) {
	for _, s := range []string{"`[open", "`<incomplete", "`Fxyz", "`?`", "`<bad name`x>", "`[`:/page/help.mu]", "`[:/page/help.mu]", "<-\n\n#hide\n`Babc`_hello", "`=\n`[help`:/page/q.mu]\n`="} {
		if len(Lines(s)) != 1 {
			t.Fatalf("lost line %q", s)
		}
	}
}

func FuzzDocument(f *testing.F) {
	f.Add("`<topic`default>\n`[Send`:/page/query.mu`topic]")
	f.Add("#skip\n>Caption\n`=\n`[link]\n`=")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 8192 {
			return
		}
		lines := Lines(s)
		if len(lines) > 128 {
			t.Fatal("row limit")
		}
		for i, line := range lines {
			if line.Target != "" && !strings.HasPrefix(line.Target, "/page/") {
				t.Fatal("non-local action")
			}
			if line.Submit != "" {
				if _, ok := Values(lines, i, nil); !ok || line.Target == "" {
					t.Fatal("invalid form")
				}
			}
		}
	})
}

func TestDocumentLimit(t *testing.T) {
	if _, ok := Values([]Line{{Submit: "a|a"}}, 0, nil); ok {
		t.Fatal("duplicate selector")
	}
	for _, s := range []string{strings.Repeat("text\n", 129), strings.Repeat("text\n", 127) + "last`[extra`:/page/a.mu]"} {
		doc := Lines(s)
		if len(doc) != 128 || doc[127].Target != "" {
			t.Fatal("overflow created an extra action")
		}
	}
}
