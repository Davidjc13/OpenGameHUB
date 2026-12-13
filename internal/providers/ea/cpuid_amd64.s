//go:build amd64

#include "textflag.h"

// func cpuidLeaf1() (eax, edx uint32)
TEXT ·cpuidLeaf1(SB), NOSPLIT, $0-8
	MOVL $1, AX
	XORL CX, CX
	CPUID
	MOVL AX, eax+0(FP)
	MOVL DX, edx+4(FP)
	RET
