package utf8dfa

import "encoding/binary"

func finish64(p []byte, s uint64) bool {
	for _, c := range p {
		s = dfa64[c] >> (s & 63)
	}
	return s&63 == acc64
}

func simple64(p []byte) bool { return finish64(p, acc64) }

func wide1(p []byte) bool { q, s := wide1x32(p); return finish64(q, s) }
func wide2(p []byte) bool { q, s := wide2x24(p); return finish64(q, s) }
func wide3(p []byte) bool { q, s := wide3x24(p); return finish64(q, s) }
func wide4(p []byte) bool { q, s := wide4x24(p); return finish64(q, s) }
func wide5(p []byte) bool { q, s := wide5x24(p); return finish64(q, s) }
func wide6(p []byte) bool { q, s := wide6x24(p); return finish64(q, s) }

// skipASCII 以 64 字节为单位跳过 p 开头的 ASCII，返回剩余部分。
// 用切片推进而不是下标推进：后者每轮多一次边界检查和指针计算，还会妨碍 arm64 成对读取。
// 条件用 > 而非 >=，切片后不会指向末尾之外，编译器可省掉指针修正。
func skipASCII(p []byte) []byte {
	p = p[:len(p):len(p)]
	for len(p) > 128 {
		b := (*[128]byte)(p)
		if !isASCII64((*[64]byte)(b[:64])) || !isASCII64((*[64]byte)(b[64:])) {
			break
		}
		p = p[128:]
	}
	for len(p) > 64 && isASCII64((*[64]byte)(p)) {
		p = p[64:]
	}
	return p
}

// step8 从状态 s 开始处理 w 的 8 个字节。
func step8(w, s uint64) uint64 {
	s = dfa64[w&0xFF] >> (s & 63)
	s = dfa64[w>>8&0xFF] >> (s & 63)
	s = dfa64[w>>16&0xFF] >> (s & 63)
	s = dfa64[w>>24&0xFF] >> (s & 63)
	s = dfa64[w>>32&0xFF] >> (s & 63)
	s = dfa64[w>>40&0xFF] >> (s & 63)
	s = dfa64[w>>48&0xFF] >> (s & 63)
	return dfa64[w>>56] >> (s & 63)
}

// Valid 报告 p 是否全部由合法的 UTF-8 编码组成，结果与 unicode/utf8.Valid 一致。
//
// 超过 12 字节的输入交给 validLong。更短的输入直接在这里处理，省掉一层函数调用：
// 把输入拼成 64 位字，长度不足时高位补 0。补的 0 等同于 NUL：在字符边界上保持 acc，
// 在字符中间则转为错误，正好对应"输入被截断"。
func Valid(p []byte) bool {
	n := len(p)
	if n > 12 {
		return validLong(p)
	}
	le := binary.LittleEndian
	if n > 8 {
		// 开头 8 字节和末尾 8 字节各走一路，重叠 16-n >= 4 字节。
		v, w := le.Uint64(p), le.Uint64(p[n-8:])
		if (v|w)&hiBits == 0 {
			return true
		}
		s, t := dfa64[v&0xFF]>>acc64, dfa64[w&0xFF]>>sync64
		s, t = dfa64[v>>8&0xFF]>>(s&63), dfa64[w>>8&0xFF]>>(t&63)
		s, t = dfa64[v>>16&0xFF]>>(s&63), dfa64[w>>16&0xFF]>>(t&63)
		s, t = dfa64[v>>24&0xFF]>>(s&63), dfa64[w>>24&0xFF]>>(t&63)
		s, t = dfa64[v>>32&0xFF]>>(s&63), dfa64[w>>32&0xFF]>>(t&63)
		s, t = dfa64[v>>40&0xFF]>>(s&63), dfa64[w>>40&0xFF]>>(t&63)
		s, t = dfa64[v>>48&0xFF]>>(s&63), dfa64[w>>48&0xFF]>>(t&63)
		s, t = dfa64[v>>56]>>(s&63), dfa64[w>>56]>>(t&63)
		return s&63 != 0 && t&63 == acc64
	}
	if n > 4 {
		// 两路各 6 字节，重叠 4 字节。
		w := uint64(le.Uint32(p)) | uint64(le.Uint32(p[n-4:]))<<(uint(n-4)*8&63)
		if w&hiBits == 0 {
			return true
		}
		s, t := dfa64[w&0xFF]>>acc64, dfa64[w>>16&0xFF]>>sync64
		s, t = dfa64[w>>8&0xFF]>>(s&63), dfa64[w>>24&0xFF]>>(t&63)
		s, t = dfa64[w>>16&0xFF]>>(s&63), dfa64[w>>32&0xFF]>>(t&63)
		s, t = dfa64[w>>24&0xFF]>>(s&63), dfa64[w>>40&0xFF]>>(t&63)
		s, t = dfa64[w>>32&0xFF]>>(s&63), dfa64[w>>48&0xFF]>>(t&63)
		s, t = dfa64[w>>40&0xFF]>>(s&63), dfa64[w>>56]>>(t&63)
		return s&63 != 0 && t&63 == acc64
	}
	s := acc64
	for _, c := range p {
		s = dfa64[c] >> (s & 63)
	}
	return s&63 == acc64
}

func validLong(p []byte) bool {
	full := p
	s := acc64
	if len(p) > 64 {
		p = skipASCII(p)
	}
	if len(p) > 32 {
		b := (*[32]byte)(p)
		le := binary.LittleEndian
		if (le.Uint64(b[0:])|le.Uint64(b[8:])|le.Uint64(b[16:])|le.Uint64(b[24:]))&hiBits == 0 {
			p = p[32:]
		}
	}
	if len(p) > 44 {
		if p, s = wide2x24(p); s&63 == 0 {
			return false
		}
	}
	for len(p) >= 8 {
		w := binary.LittleEndian.Uint64(p)
		p = p[8:]
		if w&hiBits == 0 {
			if s&63 != acc64 {
				return false
			}
			continue
		}
		s = step8(w, s)
	}
	if len(p) == 0 {
		return s&63 == acc64
	}
	// 剩余不足 8 字节：重读整个输入的最后 8 字节，移掉已处理的部分，高位补 0（见 loadShort）。
	w := binary.LittleEndian.Uint64(full[len(full)-8:]) >> (uint(8-len(p)) * 8 & 63)
	if w&hiBits == 0 {
		return s&63 == acc64
	}
	return step8(w, s)&63 == acc64
}
