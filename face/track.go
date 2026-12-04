package face

import (
	"math"
	"sync"
)

// Following a face from frame to frame, as MediaPipe's face landmarker
// does: BlazeFace finds it (Find) when there is none yet; then the
// landmarks model (478 points: the face's mesh, the eyes' contours and the
// irises) runs on a square around the face of the frame before, turned
// with the head, which holds through turns and tilts; when the model says
// there is no face there, BlazeFace looks again.

// The eyes' points in the mesh: their contours and the irises.
var eyePoints = []int{
	33, 7, 163, 144, 145, 153, 154, 155, 133, 173, 157, 158, 159, 160, 161, 246, // the right eye
	263, 249, 390, 373, 374, 380, 381, 382, 362, 398, 384, 385, 386, 387, 388, 466, // the left
	468, 469, 470, 471, 472, 473, 474, 475, 476, 477, // the irises
}

const (
	meshSize  = 256 // the landmarks model's input
	roiScale  = 1.5 // the square around the face, of the face's size
	presentAt = 0.5 // the model's "a face is there" from this on
)

var (
	meshOnce sync.Once
	mesh     *model
	meshErr  error
)

// roi is the square the landmarks model looks at: its centre, side and
// turn (radians) in the frame.
type roi struct{ cx, cy, side, angle float64 }

// A Tracker follows one face through the frames of one camera.
type Tracker struct {
	roi  roi
	have bool
}

// Eyes is where the eyes are in a frame: the box round both, level, in the
// frame's pixels (x0, y0, x1, y1), and the points it was made of; false:
// no face.
func (t *Tracker) Eyes(rgb []byte, w, h int) (box [4]float64, points [][2]float64, ok bool) {
	meshOnce.Do(func() { mesh, meshErr = loadModel(landmarkData) })
	if meshErr != nil {
		return box, nil, false
	}
	if !t.have {
		f, found := Find(rgb, w, h)
		if !found {
			return box, nil, false
		}
		// the square from BlazeFace: its box, turned as the eyes are
		dx, dy := f.Eyes[1][0]-f.Eyes[0][0], f.Eyes[1][1]-f.Eyes[0][1]
		t.roi = roi{f.X + f.W/2, f.Y + f.H/2, math.Max(f.W, f.H) * roiScale, math.Atan2(dy, dx)}
		t.have = true
	}
	pts, present := t.landmarks(rgb, w, h)
	if !present {
		t.have = false
		return box, nil, false
	}
	// the next square: round all the points, turned as the eye corners are
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x0, y0 = math.Min(x0, p[0]), math.Min(y0, p[1])
		x1, y1 = math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	r, l := pts[33], pts[263]
	t.roi = roi{(x0 + x1) / 2, (y0 + y1) / 2, math.Max(x1-x0, y1-y0) * roiScale, math.Atan2(l[1]-r[1], l[0]-r[0])}

	box = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, i := range eyePoints {
		p := pts[i]
		points = append(points, p)
		box[0], box[1] = math.Min(box[0], p[0]), math.Min(box[1], p[1])
		box[2], box[3] = math.Max(box[2], p[0]), math.Max(box[3], p[1])
	}
	return box, points, true
}

// landmarks runs the model on the tracker's square and gives the mesh's
// points in the frame's pixels, and whether a face is there.
func (t *Tracker) landmarks(rgb []byte, w, h int) ([][2]float64, bool) {
	cos, sin := math.Cos(t.roi.angle), math.Sin(t.roi.angle)
	k := t.roi.side / meshSize
	// a point of the square (u, v in 0..meshSize) in the frame
	toFrame := func(u, v float64) (float64, float64) {
		du, dv := (u-meshSize/2)*k, (v-meshSize/2)*k
		return t.roi.cx + du*cos - dv*sin, t.roi.cy + du*sin + dv*cos
	}
	in := make([]float32, meshSize*meshSize*3)
	for v := 0; v < meshSize; v++ {
		for u := 0; u < meshSize; u++ {
			x, y := toFrame(float64(u)+0.5, float64(v)+0.5)
			xi, yi := int(x), int(y)
			if x < 0 || y < 0 || xi >= w || yi >= h {
				continue // black outside the frame
			}
			p := rgb[3*(yi*w+xi):]
			q := in[3*(v*meshSize+u):]
			q[0], q[1], q[2] = float32(p[0])/255, float32(p[1])/255, float32(p[2])/255
		}
	}
	outs, err := mesh.run(in)
	if err != nil || len(outs) < 2 {
		return nil, false
	}
	var coords []float32
	for _, o := range outs {
		if len(o) == 478*3 {
			coords = o
		}
	}
	if coords == nil || 1/(1+math.Exp(-float64(outs[1][0]))) < presentAt {
		return nil, false
	}
	pts := make([][2]float64, 478)
	for i := range pts {
		pts[i][0], pts[i][1] = toFrame(float64(coords[3*i]), float64(coords[3*i+1]))
	}
	return pts, true
}
