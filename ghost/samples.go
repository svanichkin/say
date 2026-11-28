package ghost

import (
	"embed"
	"encoding/binary"
	"os"
)

// The samples the voices are heard on in the settings (8 kHz mono 16-bit
// little-endian). Made with macOS's speech voices while building: to be
// replaced with licence-clean ones before a release (.wiki/todo.md).
//
//go:embed samples/*.raw
var samples embed.FS

func pcm(b []byte) []int16 {
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

func embedded(name string) []int16 {
	b, err := samples.ReadFile("samples/" + name + ".raw")
	if err != nil {
		return nil
	}
	return pcm(b)
}

// gender is the generated voice that goes with the chosen sample (our own:
// the male one says the names).
func gender() string {
	if Sample() == SampleFemale {
		return "female"
	}
	return "male"
}

// SamplePCM is the chosen sample: a generated voice, or our own recording
// (the male voice while there is none).
func SamplePCM() []int16 { return SampleOf(Sample()) }

// SampleOf is one of the samples (SampleFemale, SampleMale, SampleOwn).
func SampleOf(kind string) []int16 {
	switch kind {
	case SampleOwn:
		if s := OwnSample(); len(s) > 0 {
			return s
		}
	case SampleFemale:
		return embedded("female")
	}
	return embedded("male")
}

// NamePCM is a built-in voice's name said ("ghost filter"), to be heard
// through it as it is chosen in the list; the sample for the user's voices.
func NamePCM(id string) []int16 {
	if s := embedded(id + "-" + gender()); len(s) > 0 {
		return s
	}
	return SamplePCM()
}

// OwnSample is our recorded sample (nil: none yet).
func OwnSample() []int16 {
	path := OwnSamplePath()
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return pcm(b)
}

// SaveOwnSample keeps a recorded sample.
func SaveOwnSample(s []int16) error {
	path := OwnSamplePath()
	if path == "" {
		return os.ErrInvalid
	}
	b := make([]byte, 2*len(s))
	for i, v := range s {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	return os.WriteFile(path, b, 0o600)
}
