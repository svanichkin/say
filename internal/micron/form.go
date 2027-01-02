package micron

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var nameRE = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")

func validValue(v string) bool {
	return len(v) <= 1024 && utf8.ValidString(v) && !strings.ContainsFunc(v, unicode.IsControl)
}

func input(spec, data string) (Line, bool) {
	parts := strings.Split(spec, "|")
	if len(parts) == 1 {
		parts = []string{"", spec}
	}
	if len(parts) > 4 || !nameRE.MatchString(parts[1]) || !validValue(data) {
		return Line{}, false
	}
	flags := parts[0]
	l := Line{Text: parts[1], Field: parts[1]}
	switch strings.Trim(flags, "0123456789") {
	case "":
		if len(parts) > 2 {
			return Line{}, false
		}
		l.Value = data
	case "?", "^":
		if len(parts) < 3 || parts[2] == "" || !validValue(parts[2]) || len(parts) == 4 && parts[3] != "*" {
			return Line{}, false
		}
		l.Kind = "check"
		if strings.Contains(flags, "^") {
			l.Kind = "radio"
		}
		l.Value = parts[2]
		l.Checked = len(parts) == 4
		if clean(data) != "" {
			l.Text = clean(data)
		}
	default:
		return Line{}, false // no passwords on anonymous public pages
	}
	return l, true
}

func selection(s string) ([]string, map[string]string, bool) {
	var names []string
	vars := map[string]string{}
	seen := map[string]bool{}
	for _, pair := range strings.Split(s, "|") {
		k, v, fixed := strings.Cut(pair, "=")
		if !nameRE.MatchString(k) || seen[k] || len(seen) >= 32 || !validValue(v) {
			return nil, nil, false
		}
		seen[k] = true
		if fixed {
			vars[k] = v
		} else {
			names = append(names, k)
		}
	}
	return names, vars, true
}

// Values only reads explicitly referenced fields on this document. Each
// checkbox has a separate row. An edit overrides even a nonempty default.
func Values(lines []Line, at int, edits map[int]string) (map[string][]string, bool) {
	if at < 0 || at >= len(lines) || lines[at].Submit == "" || len(lines) > 140 {
		return nil, false
	}
	names, _, ok := selection(lines[at].Submit)
	if !ok {
		return nil, false
	}
	fields := map[string][]string{}
	for _, key := range names {
		kind := ""
		found := false
		for i, l := range lines {
			if l.Field != key {
				continue
			}
			if found && (kind != l.Kind || kind == "") {
				return nil, false
			}
			found = true
			kind = l.Kind
			v, edited := edits[i]
			if kind != "" {
				if (!edited && !l.Checked) || (edited && v != "1") {
					continue
				}
				if kind == "radio" && len(fields[key]) > 0 {
					return nil, false
				}
				v = l.Value
			} else if !edited {
				v = l.Value
			}
			if !validValue(v) {
				return nil, false
			}
			fields[key] = append(fields[key], v)
		}
		if !found {
			return nil, false
		}
	}
	return fields, true
}

func Variables(s string) map[string]string { _, v, _ := selection(s); return v }
