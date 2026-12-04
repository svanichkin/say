// Package face finds a face and its eyes in a camera's frame, for ghost
// mode's black bar: MediaPipe's BlazeFace (short range; Apache 2.0, see
// NOTICE), its graph run here in plain Go, so it works wherever Say does.
// The model is blazeface.blz: the TFLite model's graph and weights in a
// small format of ours (cmd/blazeexport's script makes it).
package face

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
)

// A model is a graph of ops over float32 tensors, NHWC.
type model struct {
	input   int
	outputs []int
	shapes  map[int][]int
	consts  map[int][]float32
	ints    map[int][]int32
	ops     []op
	packed  map[int][]float32 // the CONV_2Ds' weights, laid out (pack)
	arenas  sync.Pool
}

type op struct {
	Op   string `json:"op"`
	In   []int  `json:"in"`
	Out  []int  `json:"out"`
	Pad  string `json:"pad"`
	SH   int    `json:"sh"`
	SW   int    `json:"sw"`
	FH   int    `json:"fh"`
	FW   int    `json:"fw"`
	Act  string `json:"act"`
	Mult int    `json:"mult"`
	Axis int    `json:"axis"`
	P    int    `json:"p"` // EXPLICIT padding: this many each side
}

func loadModel(b []byte) (*model, error) {
	if len(b) < 8 || string(b[:4]) != "BLZ1" {
		return nil, errors.New("face: not a model")
	}
	n := int(binary.LittleEndian.Uint32(b[4:]))
	if 8+n > len(b) {
		return nil, errors.New("face: model cut short")
	}
	var head struct {
		Input   int `json:"input"`
		Outputs []int
		Tensors map[string]struct {
			Shape []int `json:"shape"`
			Off   *int  `json:"off"`
			N     int   `json:"n"`
			Int   bool  `json:"int"`
		} `json:"tensors"`
		Ops []op `json:"ops"`
	}
	if err := json.Unmarshal(b[8:8+n], &head); err != nil {
		return nil, err
	}
	blob := b[8+n:]
	m := &model{input: head.Input, outputs: head.Outputs, shapes: map[int][]int{},
		consts: map[int][]float32{}, ints: map[int][]int32{}, ops: head.Ops}
	for k, t := range head.Tensors {
		var id int
		fmt.Sscan(k, &id)
		m.shapes[id] = t.Shape
		if t.Off == nil {
			continue
		}
		if *t.Off+4*t.N > len(blob) {
			return nil, fmt.Errorf("face: tensor %d outside the model", id)
		}
		raw := blob[*t.Off : *t.Off+4*t.N]
		if t.Int {
			v := make([]int32, t.N)
			for i := range v {
				v[i] = int32(binary.LittleEndian.Uint32(raw[4*i:]))
			}
			m.ints[id] = v
			continue
		}
		v := make([]float32, t.N)
		for i := range v {
			v[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		}
		m.consts[id] = v
	}
	m.packed = map[int][]float32{}
	for _, o := range m.ops {
		if o.Op == "CONV_2D" && m.consts[o.In[1]] != nil {
			m.packed[o.In[1]] = pack(tensor{m.shapes[o.In[1]], m.consts[o.In[1]]})
		}
	}
	return m, nil
}

// tensor is a value: its shape (NHWC, N = 1) and data.
type tensor struct {
	shape []int
	data  []float32
}

// run computes the outputs for in (the input tensor's shape).
func (m *model) run(in []float32) ([][]float32, error) {
	return m.runAt(in, m.shapes[m.input])
}

// runAt is run for an input of another size (a net of convolutions only).
func (m *model) runAt(in []float32, shape []int) ([][]float32, error) {
	ar, _ := m.arenas.Get().(*arena)
	if ar == nil {
		ar = &arena{}
	}
	ar.n = 0
	defer m.arenas.Put(ar)
	vals := map[int]tensor{m.input: {shape, in}}
	get := func(id int) tensor {
		if v, ok := vals[id]; ok {
			return v
		}
		return tensor{m.shapes[id], m.consts[id]}
	}
	for _, o := range m.ops {
		x := get(o.In[0])
		var y tensor
		switch o.Op {
		case "CONV_2D", "DEPTHWISE_CONV_2D":
			if o.Pad == "EXPLICIT" && o.P > 0 {
				x = pad(ar, x, []int32{0, 0, int32(o.P), int32(o.P), int32(o.P), int32(o.P), 0, 0})
			}
			y = conv(ar, x, get(o.In[1]), get(o.In[2]), m.packed[o.In[1]], o.SH, o.SW, o.Pad == "SAME", o.Op == "DEPTHWISE_CONV_2D")
		case "RESIZE_NEAREST_NEIGHBOR": // twice the size
			H, W, C := x.shape[1], x.shape[2], x.shape[3]
			y = tensor{[]int{1, 2 * H, 2 * W, C}, ar.get(4 * H * W * C)}
			for oy := 0; oy < 2*H; oy++ {
				for ox := 0; ox < 2*W; ox++ {
					copy(y.data[(oy*2*W+ox)*C:(oy*2*W+ox+1)*C], x.data[((oy/2)*W+ox/2)*C:((oy/2)*W+ox/2+1)*C])
				}
			}
		case "ADD":
			b := get(o.In[1])
			y = tensor{x.shape, ar.get(len(x.data))}
			if len(b.data) == len(x.data) {
				p, q := x.data[:len(y.data)], b.data[:len(y.data)]
				for i := range y.data {
					y.data[i] = p[i] + q[i]
				}
			} else {
				for i := range y.data {
					y.data[i] = x.data[i] + b.data[i%len(b.data)]
				}
			}
		case "RELU":
			y = tensor{x.shape, ar.get(len(x.data))}
			relu(y.data, x.data)
		case "PRELU": // alpha per channel
			al := get(o.In[1]).data
			y = tensor{x.shape, ar.get(len(x.data))}
			for i, v := range x.data {
				if v < 0 {
					v *= al[i%len(al)]
				}
				y.data[i] = v
			}
		case "LOGISTIC":
			y = tensor{x.shape, ar.get(len(x.data))}
			for i, v := range x.data {
				y.data[i] = float32(1 / (1 + math.Exp(-float64(v))))
			}
		case "PAD":
			y = pad(ar, x, m.ints[o.In[1]])
		case "MAX_POOL_2D":
			y = maxPool(ar, x, o.FH, o.FW, o.SH, o.SW, o.Pad == "SAME")
		case "RESHAPE":
			y = tensor{m.shapes[o.Out[0]], x.data}
		case "CONCATENATION":
			parts := make([]tensor, len(o.In))
			for i, id := range o.In {
				parts[i] = get(id)
			}
			y = concat(ar, parts, o.Axis)
		default:
			return nil, fmt.Errorf("face: op %s not known", o.Op)
		}
		switch o.Act {
		case "RELU":
			relu(y.data, y.data)
		case "RELU6":
			for i, v := range y.data {
				y.data[i] = min(max(v, 0), 6)
			}
		}
		vals[o.Out[0]] = y
	}
	outs := make([][]float32, len(m.outputs))
	for i, id := range m.outputs {
		outs[i] = append([]float32(nil), vals[id].data...) // the buffers are used again
	}
	return outs, nil
}

// relu is max(v, 0), by the sign's bit (no branch).
func relu(out, in []float32) {
	in = in[:len(out)]
	for i, v := range in {
		b := math.Float32bits(v)
		out[i] = math.Float32frombits(b &^ uint32(int32(b)>>31))
	}
}

// same is SAME padding's output size and padding before, for an input of
// size n, a filter of k, a stride of s.
func same(n, k, s int) (out, before int) {
	out = (n + s - 1) / s
	total := max((out-1)*s+k-n, 0)
	return out, total / 2
}

// pack lays a CONV_2D's weights [outC, kh, kw, inC] out for madd8: by eight
// outputs (the last ones made up with zeros), the filter's places, the inputs.
func pack(w tensor) []float32 {
	oc, k, C := w.shape[0], w.shape[1]*w.shape[2], w.shape[3]
	v := make([]float32, (oc+7)/8*8*k*C)
	for o := range oc {
		for i := range k * C {
			v[o/8*8*k*C+8*i+o%8] = w.data[o*k*C+i]
		}
	}
	return v
}

// conv is CONV_2D (w: [outC, kh, kw, inC], packed its weights as pack lays
// them) or DEPTHWISE_CONV_2D (w: [1, kh, kw, C], multiplier 1), with bias b.
// In one thread: a call's other work has the other cores, and on a busy
// machine threads only wait for each other.
func conv(ar *arena, x, w, b tensor, packed []float32, sh, sw int, samePad, depthwise bool) tensor {
	H, W, C := x.shape[1], x.shape[2], x.shape[3]
	kh, kw := w.shape[1], w.shape[2]
	oc := w.shape[0]
	if depthwise {
		oc = w.shape[3]
	}
	var oh, ow, ph, pw int
	if samePad {
		oh, ph = same(H, kh, sh)
		ow, pw = same(W, kw, sw)
	} else {
		oh, ow = (H-kh)/sh+1, (W-kw)/sw+1
	}
	y := ar.get(oh*ow*oc + 7) // pointRow's
	bias := b.data
	if !depthwise {
		bias = ar.get((oc + 7) / 8 * 8)
		clear(bias[copy(bias, b.data):])
	}
	var tiled []float32 // a stride of 1, depthwise: each place's weights over and over, a row of them
	if depthwise && sh == 1 && sw == 1 {
		n := ow * oc
		tiled = ar.get(kh * kw * n)
		for k := range kh * kw {
			for ox := range ow {
				copy(tiled[k*n+ox*oc:(k*n+ox*oc+oc)], w.data[k*oc:])
			}
		}
	}
	for oy := range oh {
		if !depthwise && kh == 1 && kw == 1 && sh == 1 && sw == 1 {
			if pointRow(y[oy*ow*oc:min(len(y), (oy+1)*ow*oc+7)], x.data[oy*W*C:(oy+1)*W*C], packed, bias, C, oc) {
				continue
			}
		}
		if tiled != nil {
			row := y[oy*ow*oc : (oy+1)*ow*oc]
			for ox := range ow {
				copy(row[ox*oc:(ox+1)*oc], b.data)
			}
			for ky := range kh {
				iy := oy + ky - ph
				if iy < 0 || iy >= H {
					continue
				}
				for kx := range kw {
					// the outputs whose input is inside
					a, e := max(0, pw-kx), min(ow, W+pw-kx)
					if e <= a {
						continue
					}
					out := row[a*oc : e*oc]
					px := x.data[(iy*W+a+kx-pw)*C : (iy*W+e+kx-pw)*C]
					wk := tiled[(ky*kw+kx)*ow*oc:][:len(out)]
					for c := mulAddSIMD(out, px, wk); c < len(out); c++ {
						out[c] += px[c] * wk[c]
					}
				}
			}
			continue
		}
		for ox := range ow {
			out := y[(oy*ow+ox)*oc : (oy*ow+ox+1)*oc]
			if depthwise {
				copy(out, b.data)
				for ky := range kh {
					for kx := range kw {
						iy, ix := oy*sh+ky-ph, ox*sw+kx-pw
						if iy < 0 || iy >= H || ix < 0 || ix >= W {
							continue
						}
						px := x.data[(iy*W+ix)*C : (iy*W+ix+1)*C]
						wk := w.data[(ky*kw+kx)*oc : (ky*kw+kx+1)*oc]
						for c := mulAddSIMD(out, px, wk); c < oc; c++ {
							out[c] += px[c] * wk[c]
						}
					}
				}
				continue
			}
			for o := 0; o < oc; o += 8 {
				var acc [8]float32
				copy(acc[:], bias[o:o+8])
				// the filter's places in a row, those inside, at once
				k0, k1 := max(0, pw-ox*sw), min(kw, W+pw-ox*sw)
				for ky := range kh {
					iy := oy*sh + ky - ph
					if iy < 0 || iy >= H || k1 <= k0 {
						continue
					}
					ix := iy*W + ox*sw - pw
					madd8(&acc, x.data[(ix+k0)*C:(ix+k1)*C], packed[(o*kh*kw+8*(ky*kw+k0))*C:])
				}
				copy(out[o:], acc[:])
			}
		}
	}
	return tensor{[]int{1, oh, ow, oc}, y[:oh*ow*oc]}
}

// An arena keeps a run's buffers for the next one, which asks for the same
// ones in the same order.
type arena struct {
	bufs [][]float32
	n    int
}

// get is a buffer of n values, what they were is not told.
func (a *arena) get(n int) []float32 {
	if a.n == len(a.bufs) {
		a.bufs = append(a.bufs, nil)
	}
	if cap(a.bufs[a.n]) < n {
		a.bufs[a.n] = make([]float32, n)
	}
	a.n++
	return a.bufs[a.n-1][:n]
}

// pad is PAD (paddings: [4][2] as before, after for N, H, W, C), zeros.
func pad(ar *arena, x tensor, p []int32) tensor {
	H, W, C := x.shape[1], x.shape[2], x.shape[3]
	t, l, cb := int(p[2]), int(p[4]), int(p[6])
	oh, ow, oc := H+t+int(p[3]), W+l+int(p[5]), C+cb+int(p[7])
	y := ar.get(oh * ow * oc)
	clear(y)
	for iy := 0; iy < H; iy++ {
		for ix := 0; ix < W; ix++ {
			copy(y[((iy+t)*ow+ix+l)*oc+cb:], x.data[(iy*W+ix)*C:(iy*W+ix+1)*C])
		}
	}
	return tensor{[]int{1, oh, ow, oc}, y}
}

// maxPool is MAX_POOL_2D.
func maxPool(ar *arena, x tensor, fh, fw, sh, sw int, samePad bool) tensor {
	H, W, C := x.shape[1], x.shape[2], x.shape[3]
	var oh, ow, ph, pw int
	if samePad {
		oh, ph = same(H, fh, sh)
		ow, pw = same(W, fw, sw)
	} else {
		oh, ow = (H-fh)/sh+1, (W-fw)/sw+1
	}
	y := ar.get(oh * ow * C)
	for i := range y {
		y[i] = float32(math.Inf(-1))
	}
	for oy := 0; oy < oh; oy++ {
		for ox := 0; ox < ow; ox++ {
			out := y[(oy*ow+ox)*C : (oy*ow+ox+1)*C]
			for ky := 0; ky < fh; ky++ {
				iy := oy*sh + ky - ph
				if iy < 0 || iy >= H {
					continue
				}
				for kx := 0; kx < fw; kx++ {
					ix := ox*sw + kx - pw
					if ix < 0 || ix >= W {
						continue
					}
					for c, v := range x.data[(iy*W+ix)*C : (iy*W+ix+1)*C] {
						out[c] = max(out[c], v)
					}
				}
			}
		}
	}
	return tensor{[]int{1, oh, ow, C}, y}
}

// concat is CONCATENATION along axis (negative: from the end).
func concat(ar *arena, parts []tensor, axis int) tensor {
	rank := len(parts[0].shape)
	if axis < 0 {
		axis += rank
	}
	outer := 1
	for _, d := range parts[0].shape[:axis] {
		outer *= d
	}
	shape := append([]int(nil), parts[0].shape...)
	shape[axis] = 0
	inner := make([]int, len(parts))
	for i, p := range parts {
		shape[axis] += p.shape[axis]
		inner[i] = len(p.data) / outer
	}
	y := ar.get(outer * sum(inner))[:0]
	for o := 0; o < outer; o++ {
		for i, p := range parts {
			y = append(y, p.data[o*inner[i]:(o+1)*inner[i]]...)
		}
	}
	return tensor{shape, y}
}

func sum(v []int) int {
	s := 0
	for _, x := range v {
		s += x
	}
	return s
}
