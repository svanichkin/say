package model

import (
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// Joining is the node coming into the network as Say starts, in words, a
// line each: what is there has ✓ before it, what is waited for ●; addr: our
// address ("": not known yet).
func Joining(addr string, n *api.Net) string {
	mark := func(done bool, text string) string {
		if done {
			return "✓ " + text
		}
		return "● " + text
	}
	lines := []string{lang.T(lang.JackIn)}
	if addr != "" {
		lines = append(lines, mark(true, addr))
	}
	return strings.Join(append(lines, mark(n.Peers > 0, lang.T(lang.Peers, n.Peers)), mark(n.Found(), lang.T(lang.YggMesh))), "\n")
}
