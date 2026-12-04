//go:build amd64 && !purego

#include "textflag.h"

// func madd8SSE(acc, px, w *float32, n int)
// acc[k] += px[0]*w[k] + px[1]*w[8+k] + ... (n of them), k < 8: two inputs a
// step, each summed apart.
TEXT ·madd8SSE(SB), NOSPLIT, $0-32
	MOVQ	acc+0(FP), DI
	MOVQ	px+8(FP), SI
	MOVQ	w+16(FP), DX
	MOVQ	n+24(FP), CX
	MOVUPS	(DI), X0
	MOVUPS	16(DI), X1
	XORPS	X2, X2
	XORPS	X3, X3
	SUBQ	$2, CX
	JLT	tail
two:
	MOVSS	(SI), X4
	MOVSS	4(SI), X5
	SHUFPS	$0, X4, X4
	SHUFPS	$0, X5, X5
	MOVUPS	(DX), X6
	MOVUPS	16(DX), X7
	MOVUPS	32(DX), X8
	MOVUPS	48(DX), X9
	MULPS	X4, X6
	MULPS	X4, X7
	MULPS	X5, X8
	MULPS	X5, X9
	ADDPS	X6, X0
	ADDPS	X7, X1
	ADDPS	X8, X2
	ADDPS	X9, X3
	ADDQ	$8, SI
	ADDQ	$64, DX
	SUBQ	$2, CX
	JGE	two
	ADDPS	X2, X0
	ADDPS	X3, X1
tail:
	ADDQ	$2, CX
	JEQ	done
	MOVSS	(SI), X4
	SHUFPS	$0, X4, X4
	MOVUPS	(DX), X6
	MOVUPS	16(DX), X7
	MULPS	X4, X6
	MULPS	X4, X7
	ADDPS	X6, X0
	ADDPS	X7, X1
done:
	MOVUPS	X0, (DI)
	MOVUPS	X1, 16(DI)
	RET

// func mulAddSSE(out, a, b *float32, n int)
// out[i] += a[i]*b[i], i < n (a multiple of 8, over 0).
TEXT ·mulAddSSE(SB), NOSPLIT, $0-32
	MOVQ	out+0(FP), DI
	MOVQ	a+8(FP), SI
	MOVQ	b+16(FP), DX
	MOVQ	n+24(FP), CX
loop:
	MOVUPS	(SI), X0
	MOVUPS	16(SI), X1
	MOVUPS	(DX), X2
	MOVUPS	16(DX), X3
	MOVUPS	(DI), X4
	MOVUPS	16(DI), X5
	MULPS	X2, X0
	MULPS	X3, X1
	ADDPS	X0, X4
	ADDPS	X1, X5
	MOVUPS	X4, (DI)
	MOVUPS	X5, 16(DI)
	ADDQ	$32, SI
	ADDQ	$32, DX
	ADDQ	$32, DI
	SUBQ	$8, CX
	JNE	loop
	RET

// func pointRowSSE(out, px, w, bias *float32, in, eights, pixels, outStep int)
// A row of a 1x1 convolution: for each of the pixels, for each eight of the
// outputs out[k] = bias[k] + px[0]*w[k] + px[1]*w[8+k] + ... (in of them, a
// multiple of 4, over 0); w goes on from eight to eight, out by outStep bytes
// from pixel to pixel (an eight may run over into the next pixel's).
TEXT ·pointRowSSE(SB), NOSPLIT, $0-64
	MOVQ	out+0(FP), DI
	MOVQ	px+8(FP), SI
	MOVQ	in+32(FP), R8
	MOVQ	pixels+48(FP), R10
pixel:
	MOVQ	w+16(FP), DX
	MOVQ	bias+24(FP), BX
	MOVQ	DI, R11
	MOVQ	eights+40(FP), R9
eight:
	MOVQ	SI, R12
	MOVQ	R8, CX
	MOVUPS	(BX), X0
	MOVUPS	16(BX), X1
	ADDQ	$32, BX
	XORPS	X2, X2
	XORPS	X3, X3
two:
	MOVSS	(R12), X4
	MOVSS	4(R12), X5
	SHUFPS	$0, X4, X4
	SHUFPS	$0, X5, X5
	MOVUPS	(DX), X6
	MOVUPS	16(DX), X7
	MOVUPS	32(DX), X8
	MOVUPS	48(DX), X9
	MULPS	X4, X6
	MULPS	X4, X7
	MULPS	X5, X8
	MULPS	X5, X9
	ADDPS	X6, X0
	ADDPS	X7, X1
	ADDPS	X8, X2
	ADDPS	X9, X3
	ADDQ	$8, R12
	ADDQ	$64, DX
	SUBQ	$2, CX
	JNE	two
	ADDPS	X2, X0
	ADDPS	X3, X1
	MOVUPS	X0, (R11)
	MOVUPS	X1, 16(R11)
	ADDQ	$32, R11
	DECQ	R9
	JNE	eight
	MOVQ	R12, SI
	ADDQ	outStep+56(FP), DI
	DECQ	R10
	JNE	pixel
	RET
