package tcp

import "sync/atomic"

// callLinks is told when a call begins and, by what it returns, when the
// call is over (SetCallLinks).
var callLinks atomic.Pointer[func(host string) (end func())]

// SetCallLinks sets what a call does as it begins with the peer at host,
// and returns what it does when the call is over. The callee calls it just
// before its OK, so that whatever the caller asks right after OK finds it
// done (the direct link it asks for, say); the caller once OK has come.
func SetCallLinks(f func(host string) (end func())) {
	callLinks.Store(&f)
}

// beginCallLinks runs SetCallLinks' function for a call with host.
func beginCallLinks(host string) (end func()) {
	if f := callLinks.Load(); f != nil && *f != nil {
		if end := (*f)(host); end != nil {
			return end
		}
	}
	return func() {}
}
