package app

import "testing"

// The address on the command line: IPv6, bare or [host]:port, or the
// address in Braille (its port in it, or after it); the port given apart
// where it names none. Nothing else: no say:// link, no label@, no IPv4, no
// host name.
func TestDialTarget(t *testing.T) {
	const host = "201:325b:31e1:3135:9918:303a:f9e5:ebb"
	for _, c := range []struct {
		arg  string
		port int
	}{
		{"[" + host + "]:7001", 7001},
		{"[" + host + "]", 7005}, // the port given apart
		{host, 7005},
		{"⠜⡏⠚⣽⡺⠒⡋⣞⡫⣽⡿⣪⢇⠍⠤⢷", 7777},      // the address alone: the usual port
		{"⠜⡏⠚⣽⡺⠒⡋⣞⡫⣽⡿⣪⢇⠍⠤⢷:7001", 7001}, // then its port
	} {
		if !isLikelyDial(c.arg) {
			t.Errorf("%q: not an address", c.arg)
			continue
		}
		h, port, err := dialTarget(c.arg, 7005)
		if err != nil || h != host || port != c.port {
			t.Errorf("%q: %s %d %v, want %s %d", c.arg, h, port, err, host, c.port)
		}
	}
	for _, bad := range []string{
		"say://[" + host + "]:7001", "say:[" + host + "]", "say://⠜⡏⠚⣽⡺⠒⡋⣞⡫⣽⡿⣪⢇⠍⠤⢷",
		"ноутбук@[" + host + "]:7001", "10.0.0.1", "10.0.0.1:7004", "[10.0.0.1]:7004", "example.org:7003",
	} {
		if _, _, err := dialTarget(bad, 7005); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
	for _, name := range []string{"Bob", "Боб", "7777"} {
		if isLikelyDial(name) {
			t.Errorf("%q: a friend's name taken for an address", name)
		}
	}
}
