package utf8dfa

import (
	"encoding/binary"
	"unicode/utf8"
	"unsafe"
)

// Runes 把 s 转成 []rune，结果与 []rune(s) 一致，非法字节同样替换为 utf8.RuneError。
//
// 先用 Valid 整体校验，之后计数和解码都不再检查合法性。含非法字节时退回标准库，
// 此时校验的开销是白费的。适合几百字节以上的输入；几十字节的短串直接用 []rune(s) 即可。
func Runes(s string) []rune {
	// 只读地借用字符串的内存，避免拷贝。p 不会被写入，也不会逃出本函数。
	p := unsafe.Slice(unsafe.StringData(s), len(s))
	if !Valid(p) {
		return []rune(s)
	}
	out := make([]rune, countRunes(p))
	decodeValid(out, p)
	return out
}

const lowBits = 0x0101010101010101 // 每字节的最低位

// contBytes 在 w 的每个后续字节（10xxxxxx）处置 1，其余字节为 0。
func contBytes(w uint64) uint64 { return w >> 7 &^ (w >> 6) & lowBits }

// countRunes 返回合法 UTF-8 输入 p 的字符数，即总字节数减去后续字节数。
func countRunes(p []byte) int {
	le := binary.LittleEndian
	n := len(p)
	for len(p) > 32 {
		b := (*[32]byte)(p)
		// 每个字节位置最多累加到 4，乘法把 8 个字节的和（最多 32）汇总到最高字节。
		c := contBytes(le.Uint64(b[0:])) + contBytes(le.Uint64(b[8:])) +
			contBytes(le.Uint64(b[16:])) + contBytes(le.Uint64(b[24:]))
		n -= int(c * lowBits >> 56)
		p = p[32:]
	}
	for len(p) >= 8 {
		n -= int(contBytes(le.Uint64(p)) * lowBits >> 56)
		p = p[8:]
	}
	for _, c := range p {
		if c&0xC0 == 0x80 {
			n--
		}
	}
	return n
}

// decodeValid 把合法的 UTF-8 输入 p 解码到 o，len(o) 必须等于 p 的字符数。
//
// 快速路径先窄后宽：先试 8 个 ASCII 或 4 个三字节字符，命中后才循环尝试 32 个或 8 个。
// 直接从宽块开始试，在中英混排的文本里大多落空，反而更慢。
func decodeValid(o []rune, p []byte) {
	le := binary.LittleEndian
	for len(p) >= 8 && len(o) > 0 {
		w := le.Uint64(p)
		if w&hiBits == 0 {
			// 8 个字节都是 ASCII，合法输入下 o 必然还有至少 8 个位置。
			put8((*[8]rune)(o), w)
			o, p = decodeASCII(o[8:], p[8:])
			continue
		}
		if is3x2(w, w) {
			if len(p) >= 14 && len(o) >= 4 {
				if v := le.Uint64(p[6:]); is3x2(v, v) {
					q := (*[4]rune)(o)
					q[0], q[1] = decode3x2(w)
					q[2], q[3] = decode3x2(v)
					o, p = decode3Byte(o[4:], p[12:])
					continue
				}
			}
			q := (*[2]rune)(o)
			q[0], q[1] = decode3x2(w)
			o, p = o[2:], p[6:]
			continue
		}
		switch c := w & 0xFF; {
		case c < 0x80:
			o[0] = rune(c)
			p = p[1:]
		case c < 0xE0:
			o[0] = rune(w&0x1F<<6 | w>>8&0x3F)
			p = p[2:]
		case c < 0xF0:
			o[0] = rune(w&0x0F<<12 | w>>8&0x3F<<6 | w>>16&0x3F)
			p = p[3:]
		default:
			o[0] = rune(w&0x07<<18 | w>>8&0x3F<<12 | w>>16&0x3F<<6 | w>>24&0x3F)
			p = p[4:]
		}
		o = o[1:]
	}
	for i := 0; len(p) > 0; i++ {
		r, n := utf8.DecodeRune(p)
		o[i] = r
		p = p[n:]
	}
}

// decodeASCII 每次解码 32 个 ASCII 字符，遇到不全是 ASCII 的块就停下，返回剩余部分。
func decodeASCII(o []rune, p []byte) ([]rune, []byte) {
	le := binary.LittleEndian
	for len(p) >= 32 && len(o) >= 32 {
		b := (*[32]byte)(p)
		w0, w1, w2, w3 := le.Uint64(b[0:]), le.Uint64(b[8:]), le.Uint64(b[16:]), le.Uint64(b[24:])
		if (w0|w1|w2|w3)&hiBits != 0 {
			break
		}
		q := (*[32]rune)(o)
		put8((*[8]rune)(q[0:]), w0)
		put8((*[8]rune)(q[8:]), w1)
		put8((*[8]rune)(q[16:]), w2)
		put8((*[8]rune)(q[24:]), w3)
		o, p = o[32:], p[32:]
	}
	return o, p
}

// decode3Byte 每次解码 8 个三字节字符，块中有其他长度的字符就停下，返回剩余部分。
func decode3Byte(o []rune, p []byte) ([]rune, []byte) {
	le := binary.LittleEndian
	for len(p) >= 26 && len(o) >= 8 {
		b := (*[26]byte)(p)
		w0, w1, w2, w3 := le.Uint64(b[0:]), le.Uint64(b[6:]), le.Uint64(b[12:]), le.Uint64(b[18:])
		if !is3x2(w0&w1&w2&w3, w0|w1|w2|w3) {
			break
		}
		q := (*[8]rune)(o)
		q[0], q[1] = decode3x2(w0)
		q[2], q[3] = decode3x2(w1)
		q[4], q[5] = decode3x2(w2)
		q[6], q[7] = decode3x2(w3)
		o, p = o[8:], p[24:]
	}
	return o, p
}

// put8 把 w 的 8 个字节各写成一个 rune。
func put8(q *[8]rune, w uint64) {
	q[0], q[1], q[2], q[3] = rune(w&0xFF), rune(w>>8&0xFF), rune(w>>16&0xFF), rune(w>>24&0xFF)
	q[4], q[5], q[6], q[7] = rune(w>>32&0xFF), rune(w>>40&0xFF), rune(w>>48&0xFF), rune(w>>56)
}

// is3x2 判断一组字的前 6 字节是否都是两个三字节字符，即第 0、3 字节都形如 1110xxxx。
// and、or 分别是这组字的按位与、按位或；只判断一个字时两者相同。
func is3x2(and, or uint64) bool {
	return and&0xE00000E0 == 0xE00000E0 && or&0x10000010 == 0
}

// decode3x2 解码 w 前 6 字节里的两个三字节字符。
func decode3x2(w uint64) (rune, rune) {
	return rune(w&0x0F<<12 | w>>8&0x3F<<6 | w>>16&0x3F),
		rune(w>>24&0x0F<<12 | w>>32&0x3F<<6 | w>>40&0x3F)
}
