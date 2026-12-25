package utf8dfa

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func checkRunes(t *testing.T, s string) {
	t.Helper()
	if got, want := Runes(s), []rune(s); !slices.Equal(got, want) {
		t.Fatalf("Runes(%x)\n got %x\nwant %x", s, got, want)
	}
}

// 各长度字符的边界码点。
var edgeRunes = []string{"\x00", "\x7f", "\u0080", "\u07ff", "\u0800", "\ud7ff", "\ue000", "\uffff", "\U00010000", "\U0010ffff"}

// 同类字符连续 0~70 个，前后各接一个边界字符：覆盖宽、窄块的进入、退出和尾部。
func TestRunesRuns(t *testing.T) {
	for _, mid := range edgeRunes {
		for n := 0; n <= 70; n++ {
			run := strings.Repeat(mid, n)
			checkRunes(t, run)
			for _, x := range edgeRunes {
				checkRunes(t, x+run)
				checkRunes(t, run+x)
				checkRunes(t, x+run+x+run)
			}
		}
	}
	if Runes("") == nil {
		t.Fatal(`Runes("") is nil, []rune("") is not`)
	}
}

// 遍历全部合法码点，每个重复 9 次，同时经过宽块、窄块和尾部。
func TestRunesAllCodePoints(t *testing.T) {
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		for _, got := range Runes(strings.Repeat(string(r), 9)) {
			if got != r {
				t.Fatalf("%U decoded as %U", r, got)
			}
		}
	}
}

// 在每个位置放一个非法字节或截断，应与标准库一样替换为 RuneError。
func TestRunesInvalid(t *testing.T) {
	base := strings.Repeat("a", 40) + strings.Repeat("中", 20) + "é😀" + strings.Repeat("b", 9)
	for i := range len(base) {
		checkRunes(t, base[:i])
		checkRunes(t, base[i:])
		for _, c := range []string{"\x80", "\xc0", "\xe4", "\xed\xa0\x80", "\xf5", "\xff"} {
			checkRunes(t, base[:i]+c+base[i+1:])
		}
	}
}

func TestRunesRandom(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for i := range 200_000 {
		p := zhText(r, r.Intn(400), []int{0, 40, 100}[i%3])
		if i%4 == 0 {
			p = randomText(r, r.Intn(300))
		}
		if i%5 == 0 && len(p) > 0 {
			p[r.Intn(len(p))] = byte(r.Intn(256))
		}
		checkRunes(t, string(p))
	}
}

func FuzzRunes(f *testing.F) {
	for _, s := range []string{"", "hello, 世界", strings.Repeat("中", 20), strings.Repeat("a", 70) + "é😀", "abc\xff中\xe4\xb8"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { checkRunes(t, s) })
}

var runeSink []rune

func BenchmarkRunes(b *testing.B) {
	for _, n := range []int{24, 64, 256, 4096, 1 << 20} {
		for _, c := range []string{"ascii", "zh-pure", "zh-mixed", "json", "random-1to4"} {
			big := corpus(c, 1<<20)
			ss := make([]string, max(1, min(256, len(big)/n/2)))
			for i := range ss {
				q := big[i*n:]
				for q[0]&0xC0 == 0x80 {
					q = q[1:]
				}
				ss[i] = string(trim(q, min(n, len(q))))
			}
			for _, im := range []struct {
				name string
				fn   func(string) []rune
			}{{"std", func(s string) []rune { return []rune(s) }}, {"final", Runes}} {
				b.Run(fmt.Sprintf("%d/%s/%s", n, c, im.name), func(b *testing.B) {
					b.SetBytes(int64(n))
					i := 0
					for b.Loop() {
						runeSink = im.fn(ss[i%len(ss)])
						i++
					}
				})
			}
		}
	}
}
