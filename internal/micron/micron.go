// Package micron renders a bounded, non-executable subset of NomadNet Micron.
// It never resolves a destination. The consumer decides which links are safe.
package micron

import (
	"strings"
	"unicode"
)

type Line struct {
	Field   string `json:"field,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Checked bool   `json:"checked,omitempty"`
	Value   string `json:"value,omitempty"`
	Submit  string `json:"submit,omitempty"`
	Text    string `json:"text"`
	Heading bool   `json:"heading,omitempty"`
	Target  string `json:"target,omitempty"`
}

// Lines extracts text, headings, fields and link captions. In particular an
// input field, form or variable list is never converted into a plain GET.
func Lines(source string) []Line {
	var out []Line
	literal := false
	for _, line := range strings.Split(source, "\n") {
		if len(out) >= 128 {
			break
		}
		if line == "`=" {
			literal = !literal
			continue
		}
		if literal {
			out = append(out, Line{Text: clean(line)})
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		head := strings.HasPrefix(line, ">")
		if head {
			line = strings.TrimLeft(line, ">")
		} else {
			line = strings.TrimPrefix(line, "<")
		}
		if line == "-" {
			continue
		}
		var text strings.Builder
		emit := func() {
			if s := clean(text.String()); s != "" {
				out = append(out, Line{Text: s, Heading: head})
			}
			text.Reset()
		}
		for len(line) > 0 && len(out) < 128 {
			if line[0] == '\\' && len(line) > 1 && strings.ContainsRune("\\`<>#-", rune(line[1])) {
				text.WriteByte(line[1])
				line = line[2:]
				continue
			}
			if line[0] != '`' || len(line) < 2 {
				text.WriteByte(line[0])
				line = line[1:]
				continue
			}
			cmd := line[1]
			line = line[2:]
			switch cmd {
			case '[':
				part, rest, ok := strings.Cut(line, "]")
				if !ok {
					text.WriteString("`[")
					text.WriteString(line)
					line = ""
					continue
				}
				line = rest
				label, ref, hasLabel := strings.Cut(part, "`")
				if !hasLabel {
					ref = label
				}
				dest, args, form := strings.Cut(ref, "`")
				if label == "" {
					label = dest
				}
				emit()
				item := Line{Text: clean(label)}
				if strings.HasPrefix(dest, ":/page/") && !strings.ContainsFunc(dest, unicode.IsControl) {
					if !form {
						item.Target = dest[1:]
					} else if _, _, ok := selection(args); ok {
						item.Submit = args
						item.Target = dest[1:]
					}
				}
				if item.Text != "" {
					out = append(out, item)
				}
			case '<':
				spec, tail, ok := strings.Cut(line, "`")
				data, rest, end := strings.Cut(tail, ">")
				if !ok || !end {
					text.WriteString("`<" + line)
					line = ""
					continue
				}
				line = rest
				if field, valid := input(spec, data); valid {
					if label := clean(text.String()); label != "" && field.Kind == "" {
						field.Text = label
						text.Reset()
					}
					emit()
					out = append(out, field)
				} else {
					text.WriteString("[…]")
				}
			case 'F', 'B':
				if len(line) >= 3 && isColor(line[:3]) {
					line = line[3:]
				} else {
					text.WriteString("`" + string(cmd))
				}
			case '*', '_', '!', 'f', 'b', 'c', 'l', 'r', 'a', '`':
			default:
				text.WriteByte('`')
				text.WriteByte(cmd)
			}
		}
		emit()
	}
	if len(out) > 128 {
		out = out[:128]
	}
	for i, l := range out {
		if l.Submit != "" {
			if _, ok := Values(out, i, nil); !ok {
				out[i].Target = ""
				out[i].Submit = ""
			}
		}
	}
	return out
}

func isColor(s string) bool {
	return strings.Trim(s, "0123456789abcdefABCDEFg") == ""
}

func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
}
