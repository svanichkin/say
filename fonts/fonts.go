// Package fonts holds the fonts Say draws its text in, built in: GNU
// Unifont (LICENSE.txt), a pixel font (8x16, twice as wide for Chinese,
// Japanese and Korean) with a glyph for almost every character. Every
// screen takes it from here (the window, Plan 9's, the desktop GUI's).
package fonts

import _ "embed"

// Unifont is the Basic Multilingual Plane's glyphs, an OpenType font
// compressed with zstd.
//
//go:embed unifont.otf.zst
var Unifont []byte

// UnifontUpper is the glyphs beyond it (emoji, old scripts), the same way.
//
//go:embed unifont_upper.otf.zst
var UnifontUpper []byte
