//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package surface

import (
	"fmt"
	"image"
	"reflect"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GL belongs to one current desktop OpenGL context. The host supplies its
// framebuffer. No window, event loop or readback is needed for presentation.
type GL struct {
	es bool
	api
	program, vao uint32
	textures     map[*Texture]uint32
	uniforms     map[string]int32
}
type api struct {
	CreateShader          func(uint32) uint32
	ShaderSource          func(uint32, int32, **byte, *int32)
	CompileShader         func(uint32)
	GetShaderiv           func(uint32, uint32, *int32)
	GetShaderInfoLog      func(uint32, int32, *int32, *byte)
	DeleteShader          func(uint32)
	CreateProgram         func() uint32
	AttachShader          func(uint32, uint32)
	LinkProgram           func(uint32)
	GetProgramiv          func(uint32, uint32, *int32)
	UseProgram            func(uint32)
	DeleteProgram         func(uint32)
	GetUniformLocation    func(uint32, string) int32
	Uniform1i             func(int32, int32)
	Uniform4fv            func(int32, int32, *float32)
	GenVertexArrays       func(int32, *uint32)
	BindVertexArray       func(uint32)
	DeleteVertexArrays    func(int32, *uint32)
	GenTextures           func(int32, *uint32)
	DeleteTextures        func(int32, *uint32)
	ActiveTexture         func(uint32)
	BindTexture           func(uint32, uint32)
	TexParameteri         func(uint32, uint32, int32)
	TexImage2D            func(uint32, int32, int32, int32, int32, int32, uint32, uint32, *byte)
	PixelStorei           func(uint32, int32)
	Enable                func(uint32)
	Disable               func(uint32)
	BlendFuncSeparate     func(uint32, uint32, uint32, uint32)
	BlendEquationSeparate func(uint32, uint32)
	Viewport              func(int32, int32, int32, int32)
	ClearColor            func(float32, float32, float32, float32)
	Clear                 func(uint32)
	DrawArrays            func(uint32, int32, int32)
	GetError              func() uint32
}

const vertex = `#version 150
uniform vec4 screen,box,turn;
out vec2 uv;
void main(){
    uv=vec2(gl_VertexID&1,gl_VertexID>>1);
    vec2 d=(uv-.5)*box.zw;
    vec2 pos=box.xy+mat2(turn.x,turn.y,-turn.y,turn.x)*d;
    gl_Position=vec4((pos*2./screen.xy-1.)*vec2(1.,screen.z),0.,1.);
}`
const fragment = `#version 150
uniform sampler2D picture,mask;
uniform vec4 screen,box,turn,scan;
uniform int op,masked;
in vec2 uv;
out vec4 colour;
void main(){
    vec4 c=texture(picture,uv);
    if(op==1){
        vec3 m=texture(mask,uv).rgb;
        c.rgb=c.bgr;
        if(all(equal(c.rgb,vec3(0.)))) c.rgb=vec3(m.r>0.?m.r:m.b);
        c=vec4(mix(vec3(m.r),c.rgb,m.g),1.);
    }else if(op==2){
        ivec2 p=ivec2(uv*box.zw);
        ivec2 sz=textureSize(picture,0);
        vec3 rgb=texelFetch(picture,p*sz/ivec2(box.zw),0).rgb;
        if(scan.w>0.){
            ivec2 q=p+ivec2(box.xy-box.zw*.5);
            int stepX=int(screen.w), row=stepX/2,size=max(1,(stepX+4)/8);
            if(q.y%row<size && (q.x+q.y/row%2*row)%stepX<size)
                rgb=mix(rgb,vec3(128./255.),scan.w);
        }else if(scan.x>0.){
            float y=mod(float(p.y),scan.x);
            if(y<scan.y) rgb*=1.-scan.z*(1.-.5*y/max(1.,scan.y-1.));
        }
        float a=texture(mask,uv).r;
        c=vec4(rgb*a,a);
    }else if(masked!=0){
        c*=texture(mask,(box.xy+(uv-.5)*box.zw)/screen.xy).g;
    }
    colour=c*turn.z;
}`

func NewGL(proc func(string) uintptr, es bool) (*GL, error) {
	g := &GL{es: es, textures: make(map[*Texture]uint32), uniforms: make(map[string]int32)}
	v := reflect.ValueOf(&g.api).Elem()
	for i := 0; i < v.NumField(); i++ {
		name := "gl" + v.Type().Field(i).Name
		addr := proc(name)
		if addr == 0 {
			return nil, fmt.Errorf("missing %s", name)
		}
		purego.RegisterFunc(v.Field(i).Addr().Interface(), addr)
	}
	g.program = g.CreateProgram()
	if g.program == 0 {
		return nil, fmt.Errorf("no GL program")
	}
	var ok int32
	for kind, source := range map[uint32]string{0x8b31: vertex, 0x8b30: fragment} {
		if es {
			source = strings.Replace(source, "#version 150", "#version 300 es\nprecision highp float;\nprecision highp int;", 1)
		}
		sh := g.CreateShader(kind)
		p := unsafe.StringData(source)
		n := int32(len(source))
		g.ShaderSource(sh, 1, &p, &n)
		g.CompileShader(sh)
		g.GetShaderiv(sh, 0x8b81, &ok)
		if ok == 0 {
			var msg [1024]byte
			g.GetShaderInfoLog(sh, 1024, &n, &msg[0])
			g.DeleteShader(sh)
			g.Close()
			return nil, fmt.Errorf("GL shader: %s", msg[:n])
		}
		g.AttachShader(g.program, sh)
		g.DeleteShader(sh)
	}
	g.LinkProgram(g.program)
	g.GetProgramiv(g.program, 0x8b82, &ok)
	if ok == 0 {
		g.Close()
		return nil, fmt.Errorf("GL link failed")
	}
	for _, name := range []string{"screen", "box", "turn", "scan", "op", "masked", "picture", "mask"} {
		g.uniforms[name] = g.GetUniformLocation(g.program, name)
	}
	var vao uint32
	g.GenVertexArrays(1, &vao)
	g.vao = vao
	return g, nil
}

func (g *GL) Close() {
	for _, id := range g.textures {
		g.DeleteTextures(1, &id)
	}
	clear(g.textures)
	if g.vao != 0 {
		id := g.vao
		g.DeleteVertexArrays(1, &id)
	}
	g.DeleteProgram(g.program)
}

const (
	texture2D       = 0x0de1
	texture0        = 0x84c0
	linear          = 0x2601
	nearest         = 0x2600
	add             = 0x8006
	reverseSubtract = 0x800b
)

func (g *GL) bind(t *Texture, unit uint32, filter int32) {
	g.ActiveTexture(texture0 + unit)
	id, ok := g.textures[t]
	if !ok {
		g.GenTextures(1, &id)
		g.textures[t] = id
	}
	g.BindTexture(texture2D, id)
	if ok {
		return
	}
	g.TexParameteri(texture2D, 0x2801, filter)
	g.TexParameteri(texture2D, 0x2800, filter)
	g.TexParameteri(texture2D, 0x2802, 0x812f)
	g.TexParameteri(texture2D, 0x2803, 0x812f)
	format := [...]uint32{0x1908, 0x1907, 0x1907, 0x1903}[t.Format]
	internal := int32(0x8058)
	if t.Format == RGB || t.Format == BGR {
		internal = 0x8051
	}
	if t.Format == Alpha {
		internal = 0x8229
	}
	g.TexImage2D(texture2D, 0, internal, int32(t.Width), int32(t.Height), 0, format, 0x1401, &t.Pixels[0])
	runtime.KeepAlive(t)
}

// Draw uses top-down coordinates in an IOSurface, bottom-up in a window.
func (g *GL) Draw(scene *Scene, viewport image.Rectangle, topDown bool) error {
	if viewport.Empty() {
		return nil
	}
	g.Disable(0x0c11) // scissor
	g.Disable(0x0b71) // depth
	if !g.es {
		g.Disable(0x8db9)
	} // framebuffer sRGB, Classic already supplies encoded colours
	g.ClearColor(0, 0, 0, 1)
	g.Clear(0x4000)
	g.Viewport(int32(viewport.Min.X), int32(viewport.Min.Y), int32(viewport.Dx()), int32(viewport.Dy()))
	g.UseProgram(g.program)
	g.BindVertexArray(g.vao)
	g.PixelStorei(0x0cf5, 1)
	g.Enable(0x0be2)
	g.Uniform1i(g.uniforms["picture"], 0)
	g.Uniform1i(g.uniforms["mask"], 1)
	set := func(name string, a, b, c, d float32) {
		v := [4]float32{a, b, c, d}
		g.Uniform4fv(g.uniforms[name], 1, &v[0])
	}
	sign := float32(-1)
	if topDown {
		sign = 1
	}
	used := make(map[*Texture]bool)
	for _, l := range scene.Layers {
		if l.Image == nil || l.Box.Empty() {
			continue
		}
		filter := int32(nearest)
		if l.Op == Add || l.Op == Subtract {
			filter = linear
		}
		g.bind(l.Image, 0, filter)
		used[l.Image] = true
		masked := int32(0)
		if l.Mask != nil {
			g.bind(l.Mask, 1, nearest)
			used[l.Mask] = true
			masked = 1
		}
		g.Uniform1i(g.uniforms["masked"], masked)
		g.Uniform1i(g.uniforms["op"], int32(l.Op))
		set("screen", float32(scene.Width), float32(scene.Height), sign, float32(l.CellWidth))
		x, y := float32(l.Box.Min.X+l.Box.Max.X)/2, float32(l.Box.Min.Y+l.Box.Max.Y)/2
		if t := l.Light; t != nil {
			x, y = t.X, t.Y
			set("turn", t.DX, t.DY, t.Intensity, 0)
		} else {
			set("turn", 1, 0, 1, 0)
		}
		set("box", x, y, float32(l.Box.Dx()), float32(l.Box.Dy()))
		g.Uniform4fv(g.uniforms["scan"], 1, &l.Scan[0])
		dst, eq := uint32(0x0303), uint32(add)
		if l.Op == Add || l.Op == Subtract {
			dst = 1
		}
		if l.Op == Subtract {
			eq = reverseSubtract
		}
		g.BlendFuncSeparate(1, dst, 0, 1)
		g.BlendEquationSeparate(eq, add)
		g.DrawArrays(5, 0, 4)
	}
	for t, id := range g.textures {
		if !used[t] {
			g.DeleteTextures(1, &id)
			delete(g.textures, t)
		}
	}
	g.ActiveTexture(texture0)
	g.BindVertexArray(0)
	g.UseProgram(0)
	g.Disable(0x0be2)
	if err := g.GetError(); err != 0 {
		return fmt.Errorf("OpenGL error %#x", err)
	}
	return nil
}
