#include "textflag.h"

// Loading a global uses R27, which Windows wants kept, so it is parked in R10.

// this=R0 x=F0 y=F1 ret=R1 becomes R0, R1, R2, R3.
TEXT point<>(SB),NOSPLIT|NOFRAME,$0
	MOVD R1, R3
	FMOVD F0, R1
	FMOVD F1, R2
	MOVD R27, R10
	MOVD ·uiaPointTarget(SB), R9
	MOVD R10, R27
	B (R9)

// this=R0 v=F0 becomes R0, R1.
TEXT value<>(SB),NOSPLIT|NOFRAME,$0
	FMOVD F0, R1
	MOVD R27, R10
	MOVD ·uiaValueTarget(SB), R9
	MOVD R10, R27
	B (R9)

DATA ·uiaPointThunkAddr(SB)/8, $point<>(SB)
GLOBL ·uiaPointThunkAddr(SB), NOPTR, $8
DATA ·uiaValueThunkAddr(SB)/8, $value<>(SB)
GLOBL ·uiaValueThunkAddr(SB), NOPTR, $8
