//go:build plan9

package device

// PlayTone plays nothing on Plan 9 yet: the ring and the fail sound are
// the other systems'.
func PlayTone(pcm []int16, rate int, loop bool) (stop func()) { return func() {} }

// WarmTones does nothing on Plan 9.
func WarmTones(rate int) {}

// PlayStream is a sound made as it plays; Plan 9 plays no tones.
func PlayStream(gen func(dst []int16), rate int) (stop func()) { return func() {} }

// PlayEffect is a short sound over the rest; Plan 9 plays no tones.
func PlayEffect(pcm []int16, rate int) {}
