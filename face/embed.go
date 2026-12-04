package face

import _ "embed"

//go:embed blazeface.blz
var modelData []byte

//go:embed landmarks.blz
var landmarkData []byte
