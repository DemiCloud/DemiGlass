#include "textflag.h"

// this=CX x=X1 y=X2 ret=R9 becomes CX, DX, R8, R9.
TEXT point<>(SB),NOSPLIT|NOFRAME,$0
	MOVQ X1, DX
	MOVQ X2, R8
	MOVQ ·uiaPointTarget(SB), AX
	JMP AX

// this=CX v=X1 becomes CX, DX.
TEXT value<>(SB),NOSPLIT|NOFRAME,$0
	MOVQ X1, DX
	MOVQ ·uiaValueTarget(SB), AX
	JMP AX

DATA ·uiaPointThunkAddr(SB)/8, $point<>(SB)
GLOBL ·uiaPointThunkAddr(SB), NOPTR, $8
DATA ·uiaValueThunkAddr(SB)/8, $value<>(SB)
GLOBL ·uiaValueThunkAddr(SB), NOPTR, $8
