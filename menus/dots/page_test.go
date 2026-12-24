package dots

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const page = "../../docs/me/face.js"

// some is a picture of its own, written: light from one side, a dark round in it.
func some(t int) []byte {
	b := somePoints()
	r := newEnc()
	newLive(b, t).code(r, nil)
	z := r.end()
	c := check(t, z)
	return append([]byte{byte(t<<5 | c>>8), byte(c)}, z...)
}

func somePoints() []int {
	b := make([]int, many)
	w := spiral()
	for k := range b {
		l := .5 + w.x[k]/200
		if math.Hypot(w.x[k]+20, w.y[k]-10) < 25 {
			l = .1
		}
		if l > w.thr[k] {
			b[k] = 1
		}
	}
	return b
}

// What is written is read back to the point: nothing is guessed from what
// the reader does not know yet.
func TestReadBack(t *testing.T) {
	for _, turn := range []int{0, 3, 6} {
		if b, at := read(some(turn)); at != turn || !slices.Equal(b, somePoints()) {
			t.Errorf("turn %d (%d): other points", turn, at)
		}
	}
}

// The page has our net, and reads a picture to the very points we do: by
// node, where there is one.
func TestPage(t *testing.T) {
	js, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(js, []byte(base64.StdEncoding.EncodeToString(netFile))) {
		t.Fatal("the page's net is another")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	for _, turn := range []int{0, 6} {
		z := some(turn)
		want, _ := read(z)
		cmd := exec.Command(node, "-", hex.EncodeToString(z))
		cmd.Stdin = strings.NewReader(string(js) + `
sayFace(new Uint8Array(Buffer.from(process.argv[2], "hex"))).then(function (f) { console.log(f ? f.turn + ":" + f.points.join("") + Buffer.from(sayFace.pixels(f)).toString("hex") : "none"); });`)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		var s strings.Builder
		s.WriteByte(byte('0' + turn))
		s.WriteByte(':')
		for _, v := range want {
			s.WriteByte(byte('0' + v))
		}
		s.WriteString(hex.EncodeToString(Read(z).(*image.NRGBA).Pix)) // and shows the same picture
		if got := strings.TrimSpace(string(out)); got != s.String() {
			t.Fatalf("turn %d: the page reads other points (%d long, want %d)", turn, len(got), s.Len())
		}
	}
}

// Every processor writes the same: the bytes as they were on an arm64.
func TestSame(t *testing.T) {
	const want = "fc7503ae8d57ca5a5aceaf44c3ff51b04522983b982e162036658414d72bc0f8"
	z := some(6)
	if got := fmt.Sprintf("%x", sha256.Sum256(z)); got != want {
		t.Fatalf("%d bytes %s, want %s", len(z), got, want)
	}
}

// Cut short, changed or empty it is no picture.
func TestNotWhole(t *testing.T) {
	z := some(3)
	for i, q := range [][]byte{nil, z[:1], z[:2], z[:len(z)-1], z[1:], append([]byte{z[0], z[1], z[2] ^ 1}, z[3:]...)} {
		if Read(q) != nil {
			t.Errorf("%d: read", i)
		}
	}
	if Read(z) == nil {
		t.Error("whole, and not read")
	}
}
