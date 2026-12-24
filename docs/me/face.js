// The face in an invitation: what menus/dots writes, read in a browser.
// sayFace(bytes) promises { points, turn } (null: no picture, or not whole);
// sayFace.draw(canvas, face) draws it, clear outside the circle.
//
// Every point is guessed from the ones before it by a net that goes on
// learning, so this must reckon as Go does to the last bit: the same steps in
// the same order as menus/dots (exact.go, spiral.go, coder.go, net.go), only
// + − × / and the square root, and f32 wherever Go has a float32. TestPage in
// menus/dots compares the two.
//
// The net learnt from faces of FairFace (K. Kärkkäinen, J. Joo, 2021,
// https://github.com/joojs/fairface, CC BY 4.0).
var sayFace = (function () {
  "use strict";
  var f32 = Math.fround, floor = Math.floor, abs = Math.abs, min = Math.min, max = Math.max, sqrt = Math.sqrt;

  // --- exact.go
  var LN2 = Math.LN2, PI = Math.PI, TWO_PI = 2 * PI;
  var f64 = new Float64Array(1), u32 = new Uint32Array(f64.buffer); // little-endian, as every browser's machine is
  var factors = [3628800, 362880, 40320, 5040, 720, 120, 24, 6, 2, 1, 1].map(function (v) { return 1 / v; });
  var twos = new Float64Array(2200); // 2^(i-1100)
  twos[1100] = 1;
  for (var i = 1; i < 1100; i++) { twos[1100 + i] = twos[1099 + i] * 2; twos[1100 - i] = twos[1101 - i] / 2; }
  function exp(x) {
    x = max(-700, min(700, x));
    var k = floor(x * (1 / LN2) + .5), r = x - k * 6.93147180369123816490e-01 - k * 1.90821492927058770002e-10, v = 1 / 39916800;
    for (var i = 0; i < 11; i++) v = factors[i] + v * r;
    return v * twos[1100 + k];
  }
  function log(x) {
    f64[0] = x;
    var k = (u32[1] >>> 20) - 1023;
    u32[1] = u32[1] & 0xfffff | 1023 << 20;
    var m = f64[0];
    if (m > Math.SQRT2) { m = m / 2; k++; }
    var s = (m - 1) / (m + 1), q = s * s, v = 0;
    for (var i = 23; i > 0; i -= 2) v = 1 / i + v * q;
    return k * LN2 + 2 * s * v;
  }
  function sincos(x) {
    var k = floor(x * (2 / PI) + .5), r = x - k * 1.5707963267341256 - k * 6.077100506506192e-11, q = r * r, s = 1, c = 1;
    for (var i = 16; i > 0; i -= 2) {
      s = 1 - s * q / ((i + 1) * i);
      c = 1 - c * q / (i * (i - 1));
    }
    s *= r;
    switch (k & 3) {
      case 1: return [c, -s];
      case 2: return [-s, -c];
      case 3: return [-c, s];
    }
    return [s, c];
  }
  function sq(x) { return 1 / (1 + exp(-x)); }
  function st(p) { p = min(.999, max(.001, p)); return log(p / (1 - p)); }
  function within(v, most) { return max(-most, min(most, v)); }

  // --- spiral.go
  var SIDE = 160, MANY = 20106, MID = 79.5, BACK = 85;
  function turnOf(k) { return sqrt(2 * TWO_PI * (k + .5)); }
  function wind() {
    var w = { x: new Float64Array(MANY), y: new Float64Array(MANY), thr: new Float64Array(MANY),
      back: new Int32Array(MANY * BACK).fill(-1), frac: new Float32Array(MANY * 3), at: new Int32Array(MANY + 1) };
    var CELLS = 31, cells = [], tk = [], tx = [], ty = [], i, j, k, a, n;
    for (i = 0; i < CELLS * CELLS; i++) cells.push([]);
    var cell = function (v) { return floor(v / 7) + 15; };
    for (k = 0; k < MANY; k++) {
      var f = turnOf(k), r = f / TWO_PI, sc = sincos(f);
      w.x[k] = r * sc[1]; w.y[k] = r * sc[0];
      cells[cell(w.x[k]) * CELLS + cell(w.y[k])].push(k);
    }
    for (k = 0; k < MANY; k++) {
      var cx = cell(w.x[k]), cy = cell(w.y[k]);
      for (i = -1; i <= 1; i++) for (j = -1; j <= 1; j++) {
        var os = cells[(cx + i) * CELLS + cy + j];
        for (n = 0; n < os.length; n++) {
          var o = os[n], dx = f32(w.x[o] - w.x[k]), dy = f32(w.y[o] - w.y[k]);
          if (o !== k && dx * dx + dy * dy <= 49) { tk.push(o); tx.push(dx); ty.push(dy); }
        }
      }
      w.at[k + 1] = tk.length;
      var t = turnOf(k), c = k * BACK;
      for (j = 0; j <= 6; j++) {
        var at = -100, g = t - TWO_PI * j;
        if (g > 0) at = g * g / (2 * TWO_PI) - .5;
        var b = floor(at + .5);
        if (j >= 1 && j <= 3) w.frac[k * 3 + j - 1] = at - b;
        for (a = -6; a <= 6 && (j > 0 || a < 0); a++) w.back[c++] = b + a >= 0 && b + a < k ? b + a : -1;
      }
    }
    w.k = Int32Array.from(tk); w.dx = Float64Array.from(tx); w.dy = Float64Array.from(ty);
    blue(w);
    squares(w);
    return w;
  }
  // --- grid.go: every point is one pixel; px, py its place in half pixels
  function squares(w) {
    var all = [], ks = [], i, j, k, x, y, n = SIDE;
    for (y = 1 - n; y < n; y += 2) for (x = 1 - n; x < n; x += 2) if (x * x + y * y <= n * n) all.push([x, y]);
    all.sort(function (a, b) { return a[0] * a[0] + a[1] * a[1] - b[0] * b[0] - b[1] * b[1]; });
    all.length = MANY;
    all.sort(function (a, b) { return a[0] - b[0] || a[1] - b[1]; });
    for (k = 0; k < MANY; k++) ks.push(k);
    var by = function (v) { return function (a, b) { return v[a] - v[b] || a - b; }; };
    ks.sort(by(w.x));
    w.px = new Int32Array(MANY); w.py = new Int32Array(MANY);
    for (i = 0; i < MANY;) {
      for (j = i; j < MANY && all[j][0] === all[i][0];) j++;
      var part = ks.slice(i, j).sort(by(w.y));
      for (k = 0; i < j; i++, k++) { w.px[part[k]] = all[i][0]; w.py[part[k]] = all[i][1]; }
    }
    var off = function (k, x, y) { var dx = w.x[k] - x / 2, dy = w.y[k] - y / 2; return dx * dx + dy * dy; };
    for (var again = true; again;) {
      again = false;
      for (k = 0; k < MANY; k++) for (i = w.at[k]; i < w.at[k + 1]; i++) {
        var o = w.k[i], ax = w.px[k], ay = w.py[k], bx = w.px[o], by1 = w.py[o];
        if (o < k) continue;
        if (off(k, bx, by1) + off(o, ax, ay) < off(k, ax, ay) + off(o, bx, by1) - 1e-6) {
          w.px[k] = bx; w.py[k] = by1; w.px[o] = ax; w.py[o] = ay;
          again = true;
        }
      }
    }
  }
  function blue(w) {
    var BLOCK = 64, blocks = floor((MANY + BLOCK - 1) / BLOCK), n = w.k.length, i, k, r, c;
    var pull = new Float64Array(n), full = new Float64Array(MANY), on = new Uint8Array(MANY), e = new Float64Array(MANY);
    for (k = 0; k < MANY; k++) {
      full[k] = 1;
      for (i = w.at[k]; i < w.at[k + 1]; i++) {
        pull[i] = exp(-(w.dx[i] * w.dx[i] + w.dy[i] * w.dy[i]) / 4.5);
        full[k] += pull[i];
      }
    }
    var old = new Uint8Array(blocks).fill(1), bAt = new Int32Array(2 * blocks), bV = new Float64Array(2 * blocks);
    function flip(k) {
      var s = on[k] ? -1 : 1;
      on[k] ^= 1;
      e[k] += s;
      old[k >> 6] = 1;
      for (var i = w.at[k], z = w.at[k + 1]; i < z; i++) { e[w.k[i]] += s * pull[i]; old[w.k[i] >> 6] = 1; }
    }
    function find(of) {
      var c = -1, v = 0;
      for (var i = 0; i < blocks; i++) {
        if (old[i]) {
          var p0 = -1, p1 = -1, v0 = 0, v1 = 0;
          for (var k = i * BLOCK, z = min(MANY, k + BLOCK); k < z; k++) {
            var x = e[k] / full[k];
            if (on[k]) { if (p1 < 0 || x > v1) { p1 = k; v1 = x; } }
            else if (p0 < 0 || x < v0) { p0 = k; v0 = x; }
          }
          bAt[2 * i] = p0; bAt[2 * i + 1] = p1; bV[2 * i] = v0; bV[2 * i + 1] = v1; old[i] = 0;
        }
        var a = bAt[2 * i + of], b = bV[2 * i + of];
        if (a >= 0 && (c < 0 || (of ? b > v : b < v))) { c = a; v = b; }
      }
      return c;
    }
    var seed = 1, first = floor(MANY / 10);
    for (i = 0; i < first;) {
      seed = Math.imul(seed, 1664525) + 1013904223 >>> 0;
      k = (seed >>> 8) % MANY;
      if (!on[k]) { flip(k); i++; }
    }
    for (i = 0; i < 5000; i++) {
      c = find(1); flip(c);
      k = find(0); flip(k);
      if (k === c) break;
    }
    var on0 = on.slice(), e0 = e.slice();
    for (r = first - 1; r >= 0; r--) { c = find(1); flip(c); w.thr[c] = (r + .5) / MANY; }
    on.set(on0); e.set(e0); old.fill(1);
    for (r = first; r < MANY; r++) { c = find(0); flip(c); w.thr[c] = (r + .5) / MANY; }
  }
  function turned(t) { return sincos(TWO_PI * (t % 4) / 4); }

  // --- net.go
  var GRID = 32, FAR = 18, INPUTS = 13 + 2 * BACK + FAR, H1 = 96, H2 = 24, RATE = f32(.0015), TENTH = f32(.1), F3 = f32(.3), F13 = f32(1.3), F16 = f32(1.6);
  function getNet() {
    var s = atob(NET), z = new DataView(new ArrayBuffer(s.length)), at = 0, i, j, m;
    for (i = 0; i < s.length; i++) z.setUint8(i, s.charCodeAt(i));
    function num() { at += 4; return z.getFloat32(at - 4, true); }
    function nums(a) { for (var i = 0; i < a.length; i++) a[i] = num(); return a; }
    var w = { inp: new Float32Array(INPUTS * H1), mid: new Float32Array(H2 * H1) };
    for (j = 0; j < H1; j++) for (m = num(), i = 0; i < INPUTS; i++) w.inp[i * H1 + j] = f32(z.getInt8(at++) * m) / 127;
    for (j = 0; j < H2; j++) for (m = num(), i = 0; i < H1; i++) w.mid[j * H1 + i] = f32(z.getInt8(at++) * m) / 127;
    w.b1 = nums(new Float32Array(H1)); w.b2 = nums(new Float32Array(H2)); w.out = nums(new Float32Array(H2)); w.b3 = num();
    return w;
  }
  function guess(w, x, a, b, base) {
    var i, j, r, v, inp = w.inp, mid = w.mid;
    a.set(w.b1);
    for (i = 0; i < INPUTS; i++) {
      v = x[i];
      if (v !== 0) for (j = 0, r = i * H1; j < H1; j++) a[j] = f32(a[j] + f32(inp[r + j] * v));
    }
    for (j = 0; j < H1; j++) if (a[j] < 0) a[j] = f32(a[j] * TENTH);
    var z = base;
    for (j = 0; j < H2; j++) {
      v = w.b2[j];
      for (i = 0, r = j * H1; i < H1; i++) v = f32(v + f32(mid[r + i] * a[i]));
      if (v < 0) v = f32(v * TENTH);
      b[j] = v;
      z = f32(z + f32(v * w.out[j]));
    }
    return f32(z + w.b3);
  }
  var back = new Float32Array(H1);
  function step(w, x, a, b, e) {
    var i, j, r, f, v, inp = w.inp, mid = w.mid;
    w.b3 = f32(w.b3 - f32(RATE * e));
    back.fill(0);
    for (j = 0; j < H2; j++) {
      v = b[j];
      f = f32(e * w.out[j]);
      if (v < 0) f = f32(f * TENTH);
      w.out[j] = f32(w.out[j] - f32(RATE * f32(e * v)));
      w.b2[j] = f32(w.b2[j] - f32(RATE * f));
      for (i = 0, r = j * H1; i < H1; i++) {
        back[i] = f32(back[i] + f32(f * mid[r + i]));
        mid[r + i] = f32(mid[r + i] - f32(RATE * f32(f * a[i])));
      }
    }
    for (j = 0; j < H1; j++) {
      if (a[j] < 0) back[j] = f32(back[j] * TENTH);
      w.b1[j] = f32(w.b1[j] - f32(RATE * back[j]));
    }
    for (i = 0; i < INPUTS; i++) {
      v = x[i];
      if (v !== 0) for (j = 0, r = i * H1; j < H1; j++) inp[r + j] = f32(inp[r + j] - f32(RATE * f32(back[j] * v)));
    }
  }
  function farView(w, b, t) {
    var sum = new Float32Array(GRID * GRID), n = new Float32Array(GRID * GRID), upTo = 0, sc = turned(t), S = sc[0], C = sc[1], per = f32(F3 * f32(25)), out, c;
    function at(x, y) {
      var gx = (x + MID + .5) * GRID / SIDE - .5, gy = (y + MID + .5) * GRID / SIDE - .5, i0 = floor(gx + .5), j0 = floor(gy + .5), s = 0, m = 0;
      for (var j = j0 - 1; j <= j0 + 1; j++) for (var i = i0 - 1; i <= i0 + 1; i++) {
        if (i < 0 || j < 0 || i >= GRID || j >= GRID) continue;
        var dx = i - gx, dy = j - gy, g = f32(exp(-(dx * dx + dy * dy) / .7));
        s = f32(s + f32(g * sum[j * GRID + i]));
        m = f32(m + f32(g * n[j * GRID + i]));
      }
      return f32(F16 * f32(f32(s - f32(.5 * m)) / f32(m + per)));
    }
    function set(v) { out[c++] = f32(Math.trunc(max(-127, min(127, f32(v * 127))))) / 100; }
    function own(x, y) { return at(x * C + y * S, y * C - x * S); }
    return function (k, o, from) {
      for (; upTo < k; upTo++) {
        var q = max(0, min(GRID - 1, Math.trunc((w.y[upTo] + MID + .5) * GRID / SIDE))) * GRID + max(0, min(GRID - 1, Math.trunc((w.x[upTo] + MID + .5) * GRID / SIDE)));
        sum[q] += b[upTo]; n[q]++;
      }
      out = o; c = from;
      var x = w.x[k], y = w.y[k], r = sqrt(x * x + y * y) + 1e-9, ix = -x / r, iy = -y / r, tx = iy, ty = -ix;
      for (var i = 0; i < 3; i++) for (var j = 0; j < 3; j++) {
        var d = [9, 15, 24][i], a = d * [-.7, 0, .7][j];
        set(at(x + ix * d + tx * a, y + iy * d + ty * a));
      }
      set(at(x + ix * 5 + tx * 14, y + iy * 5 + ty * 14));
      set(at(x + ix * 5 - tx * 14, y + iy * 5 - ty * 14));
      var px = x * C - y * S, py = x * S + y * C;
      set(own(-px, py));
      set(own(-px * .85, py * .85));
      set(own(px * .8, py * .8));
      set(f32(px / 80));
      set(f32(py / 80));
      set(f32(abs(px / 80)));
      set(f32(py * py / 80 / 80));
    };
  }

  // --- coder.go
  function Decoder(buf) {
    var x1 = 0, x2 = 0xffffffff, x = 0, pos = 0;
    function next() { return pos < buf.length ? buf[pos++] : 0; }
    for (var i = 0; i < 4; i++) x = (x << 8 | next()) >>> 0;
    return function (p) {
      var q = floor(min(65535 - 32, max(32, p * 65536))), m = x1 + floor((x2 - x1) * q / 65536), b = x <= m ? 1 : 0;
      if (b) x2 = m; else x1 = m + 1;
      while ((x1 ^ x2) >>> 24 === 0) {
        x = (x << 8 | next()) >>> 0;
        x1 = x1 << 8 >>> 0;
        x2 = (x2 << 8 | 255) >>> 0;
      }
      return b;
    };
  }
  // The points beside: how many, where, how far, their thresholds, themselves.
  var nn = 0, nx = new Float64Array(180), ny = new Float64Array(180), nd = new Float64Array(180), nt = new Float64Array(180), nv = new Float64Array(180), ws = new Float64Array(180);
  function lightOf(far, s, slope, from) {
    var i;
    for (i = 0; i < nn; i++) { var w = exp(-nd[i] / far); ws[i] = w >= .02 ? w : 0; }
    var l = from, gx = 0, gy = 0;
    for (var turn = 0; turn < 5; turn++) {
      var g = (from - l) * 1.5, h = 1.5, ax = -(gx * 60), ay = -(gy * 60), hx = 60, hy = 60, hxy = 0, lx = 0, ly = 0;
      for (i = 0; i < nn; i++) {
        if (ws[i] === 0) continue;
        var dx = nx[i], dy = ny[i], at = slope ? l + gx * dx + gy * dy : l;
        var q = sq((at - nt[i]) / s), e = ws[i] * (nv[i] - q) / s, c = ws[i] * max(.02, q * (1 - q)) / s / s;
        g += e; h += c;
        if (slope) {
          ax += e * dx; ay += e * dy;
          hx += c * dx * dx; hy += c * dy * dy; hxy += c * dx * dy;
          lx += c * dx; ly += c * dy;
        }
      }
      if (!slope) l += within(g / h, .3);
      else {
        var m1 = hx * hy - hxy * hxy, m2 = lx * hy - hxy * ly, m3 = lx * hxy - hx * ly;
        var n1 = ax * hy - hxy * ay, n2 = ax * hxy - hx * ay, n3 = lx * ay - ax * ly;
        var d = h * m1 - lx * m2 + ly * m3;
        l += within((g * m1 - lx * n1 + ly * n2) / d, .3);
        gx += within((h * n1 - g * m2 + ly * n3) / d, .1);
        gy += within((-(h * n2) - lx * n3 + g * m3) / d, .1);
      }
      l = max(-.25, min(1.25, l));
    }
    return l;
  }
  function cut(v, k) { return max(0, min(k - 1, Math.trunc((v + 3) / 6 * k))); }
  function lv(v) { return max(0, min(11, Math.trunc((v + .1) / 1.2 * 12))); }

  // reader gives a step that reads the next points, n of them; false: all read.
  function reader(z, t, b) {
    var L = 4, M = 11, CTX = 324, IN = L + M, w = spiral, net = getNet(), bit = Decoder(z), far = farView(w, b, t), i, j;
    var cp = new Float64Array(M * CTX), cn = new Float64Array(M * CTX), mix = new Float64Array(12 * IN), lp = new Float64Array(33 * 24), ln = new Float64Array(33 * 24).fill(6);
    for (i = 0; i < 12 * IN; i++) mix[i] = i % IN < L ? .13 : .06;
    for (i = 0; i < 33; i++) for (j = 0; j < 24; j++) lp[i * 24 + j] = sq((j - 11.5) / 2);
    var x = new Float32Array(INPUTS), h1 = new Float32Array(H1), h2 = new Float32Array(H2), inp = new Float64Array(IN), c = new Int32Array(M), a = .95, y = .05, k = 0;
    return function (n) {
      for (; n > 0 && k < MANY; n--, k++) {
        var t = w.thr[k], up = 2, dn = 2, like = 2, bu = 9, bd = 9, bl = 9, some = 0, i, j, v;
        nn = 0;
        for (i = w.at[k]; i < w.at[k + 1]; i++) {
          var o = w.k[i];
          if (o >= k) continue;
          var dx = w.dx[i], dy = w.dy[i], d = dx * dx + dy * dy, q = w.thr[o];
          v = b[o];
          nx[nn] = dx; ny[nn] = dy; nd[nn] = d; nt[nn] = q; nv[nn++] = v;
          if (d > 18.5) continue;
          some |= 1 << v;
          var f = .012 * d, e = abs(q - t) + f;
          if (e < bl) { bl = e; like = v; }
          if (q >= t && (e = q - t + f) < bu) { bu = e; up = v; }
          if (q < t && (e = t - q + f) < bd) { bd = e; dn = v; }
        }
        var B = k * BACK, look = function (i, j) { var o = w.back[B + (j > 0 ? 6 + (j - 1) * 13 : 0) + i + 6]; return o >= 0 ? b[o] : 0; };
        var broad = lightOf(14, .12, false, .6), middle = lightOf(6, .08, false, broad), close = lightOf(2.5, .07, false, middle), tilt = lightOf(8, .08, true, middle);
        var i0 = inp[0] = within((broad - t) / .12 * .9, 7), i1 = inp[1] = within((middle - t) / .1 * .9, 7), i2 = inp[2] = within((close - t) / .12 * .9, 7), i3 = inp[3] = within((tilt - t) / .1 * .9, 7);
        var c4 = look(-1, 0) | look(0, 1) << 1 | look(-1, 1) << 2 | look(1, 1) << 3, ud = up * 3 + dn, tb = Math.trunc(t * 11.99);
        c[0] = c4; c[1] = c4 | look(-2, 0) << 4 | look(0, 2) << 5;
        c[2] = lv(middle) * 12 + tb; c[3] = lv(close) * 12 + tb; c[4] = ud * 3 + like;
        c[5] = cut(i1, 24); c[6] = cut(i3, 24) * 4 + some; c[7] = cut(i2, 16) * 16 + cut(i1, 16);
        c[8] = cut(i3, 12) * 27 + ud * 3 + like; c[9] = c4 * 8 + cut(i3, 8); c[10] = cut(i0, 12) * 12 + cut(i3, 12);
        var set = (some !== 3 ? 1 + (some & 1) : 0) * 4 + min(3, Math.trunc(abs(middle - broad) * 20)), z = 0;
        for (i = 0; i < M; i++) {
          j = c[i] += i * CTX;
          if (cn[j] === 0) { cp[j] = sq(i3 * .8); cn[j] = 1; }
          inp[L + i] = st(cp[j]) * min(1, .35 + cn[j] / 12);
        }
        var W = set * IN;
        for (i = 0; i < IN; i++) z += mix[W + i] * inp[i];
        var p = sq(z), h = max(0, min(31.99, (within(z, 8) + 8) * 2)), hi = Math.trunc(h), fr = h - hi;
        var a0 = hi * 24 + (set >> 2) * 8 + (like < 2 ? 1 + like : 0), a1 = a0 + 24;
        if (ln[a0] === 6) { lp[a0] = sq(hi / 2 - 8); ln[a0] = 6.01; }
        if (ln[a1] === 6) { lp[a1] = sq((hi + 1) / 2 - 8); ln[a1] = 6.01; }
        var first = st(.6 * p + .4 * (lp[a0] * (1 - fr) + lp[a1] * fr)), base = f32(first);
        // what the net sees (net.go: look)
        var g0 = f32(i0), g1 = f32(i1), g2 = f32(i2), T = f32(t), u = f32(f32(T * 2) - 1);
        x[0] = f32(base * F3); x[1] = f32(g0 * F3); x[2] = f32(g1 * F3); x[3] = f32(g2 * F3); x[4] = f32(f32(i3) * F3);
        x[5] = w.frac[k * 3]; x[6] = w.frac[k * 3 + 1]; x[7] = w.frac[k * 3 + 2];
        x[8] = u; x[9] = f32(u * u); x[10] = sqrt(k / MANY);
        x[11] = f32(f32(abs(g0 - g2)) * F3); x[12] = f32(f32(abs(g1 - g2)) * F3);
        for (i = 0; i < BACK; i++) {
          o = w.back[B + i];
          x[13 + 2 * i] = o >= 0 && b[o] ? f32(F3 + f32(w.thr[o])) : 0;
          x[14 + 2 * i] = o >= 0 && !b[o] ? f32(F13 - f32(w.thr[o])) : 0;
        }
        far(k, x, 13 + 2 * BACK);
        var X = within(guess(net, x, h1, h2, base), 9), Q = sq(a * X + y * first);
        v = b[k] = bit(Q);
        // and what it learns
        var miss = v - Q;
        a += .008 * miss * X;
        y += .008 * miss * first;
        if (abs(miss) > .01) step(net, x, h1, h2, f32(-miss));
        lp[a0] += (v - lp[a0]) * (1 - fr) / (ln[a0] + 1.3);
        lp[a1] += (v - lp[a1]) * fr / (ln[a1] + 1.3);
        ln[a0] = min(ln[a0] + 1 - fr, 120); ln[a1] = min(ln[a1] + fr, 120);
        for (i = 0; i < IN; i++) mix[W + i] += .004 * (v - p) * inp[i];
        for (i = 0; i < M; i++) { j = c[i]; cp[j] += (v - cp[j]) / (cn[j] + 1.3); cn[j] = min(cn[j] + 1, 255); }
      }
      return k < MANY;
    };
  }

  // --- dots.go
  var spiral = null;
  function face(z) {
    if (z.length < 3) return Promise.resolve(null);
    var t = z[0] >> 5, c = t + 1;
    for (var i = 2; i < z.length; i++) c = (c * 193 + z[i] + 1) % 8191;
    if (c !== ((z[0] & 31) << 8 | z[1])) return Promise.resolve(null);
    return new Promise(function (done, failed) { // a little at a time: the page stays alive
      setTimeout(function () {
        try {
          spiral = spiral || wind();
          var b = new Uint8Array(MANY), read = reader(z.slice(2), t, b);
          (function go() {
            try {
              if (read(400)) setTimeout(go, 0); else done({ points: b, turn: t });
            } catch (e) { failed(e); }
          })();
        } catch (e) { failed(e); }
      }, 0);
    });
  }
  // The picture, 160 by 160, a point a pixel (4 bytes each, RGBA).
  face.pixels = function (f) {
    var o = new Uint8ClampedArray(SIDE * SIDE * 4), w = spiral;
    for (var k = 0; k < MANY; k++) {
      var a = w.px[k], b = w.py[k], c;
      for (var t = f.turn % 4; t > 0; t--) { c = a; a = -b; b = c; }
      if (f.turn >= 4) a = -a;
      c = ((b + SIDE - 1) / 2 * SIDE + (a + SIDE - 1) / 2) * 4;
      o[c] = o[c + 1] = o[c + 2] = 255 * f.points[k];
      o[c + 3] = 255;
    }
    return o;
  };
  // On a canvas of 160 by 160 pixels, each as many of the screen's, whole.
  face.draw = function (canvas, f) {
    var dpr = window.devicePixelRatio || 1;
    canvas.width = canvas.height = SIDE;
    canvas.style.width = canvas.style.height = SIDE * max(1, Math.round(dpr)) / dpr + "px";
    canvas.getContext("2d").putImageData(new ImageData(face.pixels(f), SIDE, SIDE), 0, 0);
  };

  // menus/dots/net.bin, never changed: links given away are read by it.
  var NET = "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";
  return face;
})();
