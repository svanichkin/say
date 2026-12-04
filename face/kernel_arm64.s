//go:build arm64 && !purego

#include "textflag.h"

// func madd8NEON(acc, px, w *float32, n int)
// acc[k] += px[0]*w[k] + px[1]*w[8+k] + ... (n of them), k < 8: four inputs a
// step, each summed apart (the multiply-adds do not wait for each other).
TEXT ·madd8NEON(SB), NOSPLIT, $0-32
	MOVD	acc+0(FP), R0
	MOVD	px+8(FP), R1
	MOVD	w+16(FP), R2
	MOVD	n+24(FP), R3
	VLD1	(R0), [V0.S4, V1.S4]
	SUBS	$4, R3, R3
	BLT	tail
	VEOR	V16.B16, V16.B16, V16.B16
	VEOR	V17.B16, V17.B16, V17.B16
	VEOR	V18.B16, V18.B16, V18.B16
	VEOR	V19.B16, V19.B16, V19.B16
	VEOR	V20.B16, V20.B16, V20.B16
	VEOR	V21.B16, V21.B16, V21.B16
four:
	VLD1R.P	4(R1), [V2.S4]
	VLD1R.P	4(R1), [V3.S4]
	VLD1R.P	4(R1), [V4.S4]
	VLD1R.P	4(R1), [V5.S4]
	VLD1.P	64(R2), [V22.S4, V23.S4, V24.S4, V25.S4]
	VLD1.P	64(R2), [V26.S4, V27.S4, V28.S4, V29.S4]
	VFMLA	V2.S4, V22.S4, V0.S4
	VFMLA	V2.S4, V23.S4, V1.S4
	VFMLA	V3.S4, V24.S4, V16.S4
	VFMLA	V3.S4, V25.S4, V17.S4
	VFMLA	V4.S4, V26.S4, V18.S4
	VFMLA	V4.S4, V27.S4, V19.S4
	VFMLA	V5.S4, V28.S4, V20.S4
	VFMLA	V5.S4, V29.S4, V21.S4
	SUBS	$4, R3, R3
	BGE	four
	FMOVS	$1.0, F30
	VDUP	V30.S[0], V30.S4
	VFMLA	V30.S4, V16.S4, V0.S4
	VFMLA	V30.S4, V17.S4, V1.S4
	VFMLA	V30.S4, V18.S4, V20.S4
	VFMLA	V30.S4, V19.S4, V21.S4
	VFMLA	V30.S4, V20.S4, V0.S4
	VFMLA	V30.S4, V21.S4, V1.S4
tail:
	ADDS	$4, R3, R3
	BEQ	done
one:
	VLD1R.P	4(R1), [V2.S4]
	VLD1.P	32(R2), [V22.S4, V23.S4]
	VFMLA	V2.S4, V22.S4, V0.S4
	VFMLA	V2.S4, V23.S4, V1.S4
	SUBS	$1, R3, R3
	BNE	one
done:
	VST1	[V0.S4, V1.S4], (R0)
	RET

// func mulAddNEON(out, a, b *float32, n int)
// out[i] += a[i]*b[i], i < n (a multiple of 8, over 0).
TEXT ·mulAddNEON(SB), NOSPLIT, $0-32
	MOVD	out+0(FP), R0
	MOVD	a+8(FP), R1
	MOVD	b+16(FP), R2
	MOVD	n+24(FP), R3
loop:
	VLD1.P	32(R1), [V2.S4, V3.S4]
	VLD1.P	32(R2), [V4.S4, V5.S4]
	VLD1	(R0), [V0.S4, V1.S4]
	VFMLA	V2.S4, V4.S4, V0.S4
	VFMLA	V3.S4, V5.S4, V1.S4
	VST1.P	[V0.S4, V1.S4], 32(R0)
	SUBS	$8, R3, R3
	BNE	loop
	RET

// func pointRowNEON(out, px, w, bias *float32, in, eights, pixels, outStep int)
// A row of a 1x1 convolution: for each of the pixels, for each eight of the
// outputs out[k] = bias[k] + px[0]*w[k] + px[1]*w[8+k] + ... (in of them, a
// multiple of 4, over 0); w goes on from eight to eight, out by outStep bytes
// from pixel to pixel (an eight may run over into the next pixel's).
TEXT ·pointRowNEON(SB), NOSPLIT, $0-64
	MOVD	out+0(FP), R0
	MOVD	px+8(FP), R1
	MOVD	in+32(FP), R4
	MOVD	eights+40(FP), R5
	MOVD	pixels+48(FP), R6
	MOVD	outStep+56(FP), R7
	FMOVS	$1.0, F30
	VDUP	V30.S[0], V30.S4
pixel:
	MOVD	w+16(FP), R2
	MOVD	bias+24(FP), R3
	MOVD	R0, R8
	MOVD	R5, R9
eight:
	MOVD	R1, R10
	MOVD	R4, R11
	VLD1.P	32(R3), [V0.S4, V1.S4]
	VEOR	V16.B16, V16.B16, V16.B16
	VEOR	V17.B16, V17.B16, V17.B16
	VEOR	V18.B16, V18.B16, V18.B16
	VEOR	V19.B16, V19.B16, V19.B16
	VEOR	V20.B16, V20.B16, V20.B16
	VEOR	V21.B16, V21.B16, V21.B16
four:
	VLD1R.P	4(R10), [V2.S4]
	VLD1R.P	4(R10), [V3.S4]
	VLD1R.P	4(R10), [V4.S4]
	VLD1R.P	4(R10), [V5.S4]
	VLD1.P	64(R2), [V22.S4, V23.S4, V24.S4, V25.S4]
	VLD1.P	64(R2), [V26.S4, V27.S4, V28.S4, V29.S4]
	VFMLA	V2.S4, V22.S4, V0.S4
	VFMLA	V2.S4, V23.S4, V1.S4
	VFMLA	V3.S4, V24.S4, V16.S4
	VFMLA	V3.S4, V25.S4, V17.S4
	VFMLA	V4.S4, V26.S4, V18.S4
	VFMLA	V4.S4, V27.S4, V19.S4
	VFMLA	V5.S4, V28.S4, V20.S4
	VFMLA	V5.S4, V29.S4, V21.S4
	SUBS	$4, R11, R11
	BNE	four
	VFMLA	V30.S4, V16.S4, V0.S4
	VFMLA	V30.S4, V17.S4, V1.S4
	VFMLA	V30.S4, V18.S4, V20.S4
	VFMLA	V30.S4, V19.S4, V21.S4
	VFMLA	V30.S4, V20.S4, V0.S4
	VFMLA	V30.S4, V21.S4, V1.S4
	VST1.P	[V0.S4, V1.S4], 32(R8)
	SUBS	$1, R9, R9
	BNE	eight
	MOVD	R10, R1
	ADD	R7, R0, R0
	SUBS	$1, R6, R6
	BNE	pixel
	RET
