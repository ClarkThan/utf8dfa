package utf8dfa

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

var impls = []struct {
	name string
	fn   func([]byte) bool
}{
	{"std", utf8.Valid},
	{"dfa-simple", validSimple},
	{"dfa-1lane", valid1},
	{"dfa-2lane", valid2},
	{"dfa-3lane", valid3},
	{"dfa-4lane", valid4},
	{"dfa-3lane+ascii", valid3ASCII},
	{"dfa-4lane+ascii", valid4ASCII},
	{"dfa64-simple", simple64},
	{"wide1", wide1},
	{"wide2", wide2},
	{"wide3", wide3},
	{"wide4", wide4},
	{"wide5", wide5},
	{"wide6", wide6},
	{"final", Valid},
}

func check(t *testing.T, p []byte) {
	t.Helper()
	want := utf8.Valid(p)
	for _, im := range impls[1:] {
		if got := im.fn(p); got != want {
			t.Fatalf("%s(%x) = %v, want %v", im.name, p, got, want)
		}
	}
}

// 穷举所有 1~3 字节序列，以及 4 字节序列的全部边界组合。
func TestExhaustiveShort(t *testing.T) {
	buf := make([]byte, 0, 4)
	for n := 0; n < 1<<24; n++ {
		p := append(buf[:0], byte(n>>16), byte(n>>8), byte(n))
		if want := utf8.Valid(p); validSimple(p) != want || simple64(p) != want || Valid(p) != want {
			t.Fatalf("mismatch on %x", p)
		}
	}
	edge := []byte{0x00, 0x7F, 0x80, 0x8F, 0x90, 0x9F, 0xA0, 0xBF, 0xC0, 0xC1, 0xC2, 0xDF, 0xE0, 0xE1, 0xEC, 0xED, 0xEE, 0xEF, 0xF0, 0xF1, 0xF3, 0xF4, 0xF5, 0xFF}
	for _, a := range edge {
		check(t, []byte{a})
		for _, b := range edge {
			check(t, []byte{a, b})
			for _, c := range edge {
				for _, d := range edge {
					check(t, []byte{a, b, c, d})
				}
			}
		}
	}
}

// 把每种边界短序列放到块内每个位置，重点覆盖各路之间的接缝。
func TestSeams(t *testing.T) {
	edge := []byte{0x41, 0x80, 0x8F, 0x90, 0x9F, 0xA0, 0xBF, 0xC1, 0xC2, 0xE0, 0xE4, 0xED, 0xF0, 0xF1, 0xF4, 0xF5}
	var seqs [][]byte
	for _, a := range edge {
		for _, b := range edge {
			for _, c := range edge {
				for _, d := range edge {
					seqs = append(seqs, []byte{a, b, c, d})
				}
			}
		}
	}
	for _, fill := range []string{"a", "é", "中", "😀"} {
		t.Run(fill, func(t *testing.T) {
			t.Parallel()
			testSeams(t, fill, seqs)
		})
	}
}

func testSeams(t *testing.T, fill string, seqs [][]byte) {
	buf := make([]byte, 140)
	{
		for pos := 0; pos+4 <= 132; pos++ {
			for i := range buf {
				buf[i] = 'a'
			}
			for i := pos - len(fill); i >= 0; i -= len(fill) { // 向左紧贴 pos 填充
				copy(buf[i:], fill)
			}
			for i := pos + 4; i+len(fill) <= len(buf); i += len(fill) {
				copy(buf[i:], fill)
			}
			for _, s := range seqs {
				copy(buf[pos:], s)
				want := utf8.Valid(buf)
				for _, im := range impls[1:] {
					if im.fn(buf) != want {
						t.Fatalf("%s: fill %q pos %d seq %x want %v", im.name, fill, pos, s, want)
					}
				}
			}
		}
	}
}

// 不超过 8 字节的输入走 Valid 的短输入分支：穷举 1~7 字节的全部边界字节组合；8~16 字节由 TestRandomShort 覆盖。
func TestShortEdges(t *testing.T) {
	edge := []byte{0x41, 0x80, 0x8F, 0x90, 0x9F, 0xA0, 0xBF, 0xC2, 0xE0, 0xE4, 0xED, 0xF0, 0xF1, 0xF4, 0xFF}
	for _, a := range edge {
		t.Run(fmt.Sprintf("%x", a), func(t *testing.T) {
			t.Parallel()
			var p [8]byte
			p[0] = a
			var rec func(int)
			rec = func(k int) {
				if got, want := Valid(p[:k]), utf8.Valid(p[:k]); got != want {
					t.Fatalf("Valid(%x) = %v", p[:k], got)
				}
				if k == 7 {
					return
				}
				for _, c := range edge {
					p[k] = c
					rec(k + 1)
				}
			}
			rec(1)
		})
	}
}

// 任意长度的连续后续字节不能被 SYNC 路吞掉。
func TestContinuationRuns(t *testing.T) {
	for start := 0; start < 130; start++ {
		for n := 1; n < 130; n++ {
			p := bytes.Repeat([]byte{'a'}, 260)
			for i := 0; i < n; i++ {
				p[start+i] = 0x80
			}
			check(t, p)
		}
	}
}

func TestRandomMutations(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	valid := 0
	for i := 0; i < 500000; i++ {
		p := randomText(r, r.Intn(300))
		p = p[:r.Intn(len(p)+1)] // 可能在字符中间截断
		for k := r.Intn(3); k > 0 && len(p) > 0; k-- {
			p[r.Intn(len(p))] = byte(r.Intn(256))
		}
		if utf8.Valid(p) {
			valid++
		}
		check(t, p)
	}
	t.Logf("%d/500000 inputs were valid", valid)
}

func TestRandomShort(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(2))
	edge := []byte{0x41, 0x80, 0x8F, 0x90, 0x9F, 0xA0, 0xBF, 0xC2, 0xE0, 0xE4, 0xED, 0xF0, 0xF1, 0xF4, 0xFF}
	valid := 0
	for i := 0; i < 8_000_000; i++ {
		var a [16]byte
		p := a[:1+r.Intn(16)]
		if i&1 == 0 {
			for k := range p {
				p[k] = edge[r.Intn(len(edge))]
			}
		} else { // 合法文本，偶尔改坏一个字节
			p = p[:copy(p, trim(randomText(r, 16), len(p)))]
			if i&2 == 0 && len(p) > 0 {
				p[r.Intn(len(p))] = edge[r.Intn(len(edge))]
			}
		}
		want := utf8.Valid(p)
		if want {
			valid++
		}
		if Valid(p) != want {
			t.Fatalf("Valid(%x) want %v", p, want)
		}
	}
	t.Logf("%d valid", valid)
}

func FuzzValid(f *testing.F) {
	f.Add([]byte("hello, 世界 😀"))
	f.Add([]byte(strings.Repeat("中文", 40)))
	f.Fuzz(func(t *testing.T, p []byte) { check(t, p) })
}

func randomText(r *rand.Rand, n int) []byte {
	var p []byte
	for len(p) < n {
		var c rune
		switch r.Intn(4) {
		case 0:
			c = rune(r.Intn(0x80))
		case 1:
			c = rune(0x80 + r.Intn(0x780))
		case 2:
			c = rune(0x4E00 + r.Intn(0x5000))
		default:
			c = rune(0x10000 + r.Intn(0x100000))
		}
		p = utf8.AppendRune(p, c)
	}
	return p
}

// zhText 生成带标点、数字、英文代码的中文资讯类文本，词长随机，避免分支预测器背下循环。
func zhText(r *rand.Rand, n int, asciiPct int) []byte {
	var p []byte
	words := []string{"AAPL.US", "2026", "ETF", "3.5%", " ", "Q4", "\n", "100", "IPO", "$"}
	for len(p) < n {
		if r.Intn(100) < asciiPct {
			p = append(p, words[r.Intn(len(words))]...)
			continue
		}
		for k := 1 + r.Intn(8); k > 0; k-- {
			p = utf8.AppendRune(p, rune(0x4E00+r.Intn(0x5000)))
		}
		p = append(p, "，"...)
	}
	return p
}

func jsonText(r *rand.Rand, n int) []byte {
	var p []byte
	for len(p) < n {
		p = fmt.Appendf(p, `{"id":%d,"symbol":"%d.HK","name":"%s","price":%.2f,"currency":"HKD"},`,
			r.Intn(1e6), r.Intn(10000), string(zhText(r, 6+r.Intn(12), 0)), r.Float64()*500)
	}
	return p
}

func trim(p []byte, n int) []byte { // 截到不超过 n 的字符边界
	for n > 0 && n < len(p) && !utf8.RuneStart(p[n]) {
		n--
	}
	return p[:min(n, len(p))]
}

func corpus(name string, n int) []byte {
	r := rand.New(rand.NewSource(42))
	var p []byte
	switch name {
	case "ascii":
		p = bytes.Repeat([]byte("The quick brown fox jumps over the lazy dog. "), n/45+1)
	case "zh-pure":
		p = zhText(r, n, 0)
	case "zh-mixed":
		p = zhText(r, n, 40)
	case "json":
		p = jsonText(r, n)
	case "random-1to4":
		p = randomText(r, n)
	}
	return trim(p, n)
}

func BenchmarkCorpus(b *testing.B) {
	for _, c := range []string{"ascii", "zh-pure", "zh-mixed", "json", "random-1to4"} {
		p := corpus(c, 1<<20)
		for _, im := range impls {
			b.Run(c+"/"+im.name, func(b *testing.B) { run(b, im.fn, p) })
		}
	}
}

func BenchmarkSize(b *testing.B) {
	for _, c := range []string{"ascii", "zh-mixed"} {
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 13, 16, 24, 32, 47, 64, 85, 100, 128, 150, 200, 256, 500, 1024, 4096} {
			// 轮换 256 个不同片段，避免分支预测器记住同一段输入。
			big := corpus(c, 1<<20)
			var ps [][]byte
			total := 0
			for i := 0; i < 256; i++ {
				q := big[i*4000:]
				for !utf8.RuneStart(q[0]) {
					q = q[1:]
				}
				q = trim(q, n)
				ps = append(ps, q)
				total += len(q)
			}
			for _, im := range impls {
				if im.name != "std" && im.name != "final" {
					continue
				}
				b.Run(fmt.Sprintf("%s/%d/%s", c, n, im.name), func(b *testing.B) {
					b.SetBytes(int64(total / 256))
					i := 0
					for b.Loop() {
						if !im.fn(ps[i&255]) {
							b.Fatal("invalid")
						}
						i++
					}
				})
			}
		}
	}
}

func run(b *testing.B, fn func([]byte) bool, p []byte) {
	b.SetBytes(int64(len(p)))
	for b.Loop() {
		if !fn(p) {
			b.Fatal("invalid")
		}
	}
}

// BenchmarkShort 轮换 count 个不同短串。count 小时分支预测器能背下整个序列，
// 对依赖分支的实现偏有利；count 大时更接近真实的不可预测输入。
func BenchmarkShort(b *testing.B) {
	big := corpus("zh-mixed", 1<<20)
	for _, count := range []int{256, 16384} {
		for _, n := range []int{1, 3, 4, 6, 7, 8, 9, 10, 12, 13, 16} {
			ps := make([][]byte, count)
			for i := range ps {
				q := big[i*61:]
				for !utf8.RuneStart(q[0]) {
					q = q[1:]
				}
				ps[i] = trim(q, n)
			}
			for _, im := range impls {
				if im.name != "std" && im.name != "final" {
					continue
				}
				b.Run(fmt.Sprintf("%d/%d/%s", count, n, im.name), func(b *testing.B) {
					b.SetBytes(int64(n))
					i := 0
					for b.Loop() {
						if !im.fn(ps[i&(count-1)]) {
							b.Fatal("invalid")
						}
						i++
					}
				})
			}
		}
	}
}
