// Package utf8dfa 用 shift-DFA 校验 UTF-8，思路来自 https://orlp.net/blog/utf8-dfa/ 。
//
// 每个字节的状态转移是 s = dfa[b] >> (s & 31)：查表只依赖输入字节，可以提前并行完成，
// 串行依赖链上只剩一次移位。再把每个块拆成多路交错执行，进一步利用指令级并行。
package utf8dfa

import "encoding/binary"

//go:generate go run ./internal/gen
//go:generate go run ./internal/genlanes
//go:generate go run ./internal/gen64

const hiBits = 0x8080808080808080

func isASCII64(b *[64]byte) bool {
	le := binary.LittleEndian
	return (le.Uint64(b[0:])|le.Uint64(b[8:])|le.Uint64(b[16:])|le.Uint64(b[24:])|
		le.Uint64(b[32:])|le.Uint64(b[40:])|le.Uint64(b[48:])|le.Uint64(b[56:]))&hiBits == 0
}

// finish 从状态 s 开始逐字节处理剩余输入。错误状态会一直保持，无需提前退出。
func finish(p []byte, s uint32) bool {
	for _, c := range p {
		s = dfa[c] >> (s & 31)
	}
	return s&31 == stateAcc
}

func validSimple(p []byte) bool { return finish(p, stateAcc) }

// 块循环遇错停下时，剩余部分至少还有一个完整的块；正常结束时剩余不足一个块。
func valid1(p []byte) bool {
	n, s := blocks1(p)
	return len(p)-n < 32 && finish(p[n:], s)
}

func valid2(p []byte) bool {
	n, s := blocks2(p)
	return len(p)-n < 32 && finish(p[n:], s)
}

func valid3(p []byte) bool {
	n, s := blocks3(p)
	return len(p)-n < 64 && finish(p[n:], s)
}

func valid4(p []byte) bool {
	n, s := blocks4(p)
	return len(p)-n < 64 && finish(p[n:], s)
}

func valid3ASCII(p []byte) bool {
	n, s := blocks3ASCII(p)
	return len(p)-n < 64 && finish(p[n:], s)
}

func valid4ASCII(p []byte) bool {
	n, s := blocks4ASCII(p)
	return len(p)-n < 64 && finish(p[n:], s)
}
