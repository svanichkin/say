package model

import (
	"strings"
	"testing"

	"github.com/svanichkin/saycore/api"
)

// Each line is marked by whether it is there yet; the address once known.
func TestJoining(t *testing.T) {
	marks := func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n")[1:] {
			out = append(out, strings.Fields(l)[0])
		}
		return strings.Join(out, "")
	}
	for _, c := range []struct {
		addr string
		n    api.Net
		want string
	}{{"", api.Net{}, "●●"}, {"200::1", api.Net{Nodes: 1}, "✓●●"}, {"200::1", api.Net{Peers: 16, Nodes: 1}, "✓✓●"}, {"200::1", api.Net{Peers: 16, Nodes: 60}, "✓✓✓"}} {
		got := Joining(c.addr, &c.n)
		if marks(got) != c.want || c.addr != "" && !strings.Contains(got, c.addr) {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
