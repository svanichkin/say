package hud

import "testing"

// Whatever is cut to a width must still fit it, ellipsis included.
func TestTruncateFits(t *testing.T) {
	texts := []string{
		"30fps TX↑ A0.7kBps V12.3kBps 4ms",
		"Привет, мир! Съешь же ещё этих мягких булок",
		"WWWWWWWWWWWWWWWWWWWWWW iiiiiiiiiiiiii",
		"你好世界 こんにちは 안녕하세요",
		"…………",
	}
	for _, s := range texts {
		for limit := 0; limit <= 60; limit++ {
			got := TextTruncate(s, limit)
			if w := TextWidth(got); w > limit {
				t.Fatalf("TextTruncate(%q, %d) = %q, %d cells", s, limit, got, w)
			}
			if w := TextWidth(TextTail(s, limit)); w > limit {
				t.Fatalf("TextTail(%q, %d): %d cells", s, limit, w)
			}
			for _, line := range TextWrap(s, limit) {
				if w := TextWidth(line); limit > 2 && w > limit {
					t.Fatalf("TextWrap(%q, %d): line %q is %d cells", s, limit, line, w)
				}
			}
		}
	}
}
