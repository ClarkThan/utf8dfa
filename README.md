# utf8dfa

用 shift-DFA 实现的 Go 版 UTF-8 校验器，以及基于它的 `string` 转 `[]rune`。纯 Go、无汇编，结果与标准库一致。

`Valid` 不使用 `unsafe`；`Runes` 只用它免拷贝地读取字符串。

## 思路来源

整个实现的思路来自 orlp 的文章：

**[A Better UTF-8 Automaton](https://orlp.net/blog/utf8-dfa/)**（https://orlp.net/blog/utf8-dfa/）

取自这篇文章的核心想法：

- 把状态当作位偏移，状态转移就是 `s = dfa[b] >> s`。查表只依赖输入字节，串行依赖链上只剩一次移位。
- 把输入拆成有重叠的两路交错执行，第二路从 SYNC 状态起步，自动对齐到字符边界。
- 32 位表的有效偏移集合和“已读字节数”常量（见 `internal/gen`）。

本项目在此基础上针对 Go 做的调整：

- 改用 64 位表。Go 1.26 在 arm64 上不会消掉 32 位移位的 `& 31`，会让关键路径多一条指令。
- 一次读 8 字节再拆开，减少内存读取。
- 增加 ASCII 快速跳过，以及 12 字节以内短输入的专用路径。

## 用法

需要 Go 1.26 或更高版本。

```bash
go get github.com/ClarkThan/utf8dfa
```

```go
import "github.com/ClarkThan/utf8dfa"

ok := utf8dfa.Valid(data) // data 为 []byte，等价于 utf8.Valid(data)
rs := utf8dfa.Runes(s)    // s 为 string，等价于 []rune(s)
```

`Valid` 只返回是否合法，不给出出错位置。

`Runes` 适合几百字节以上、确实需要 `[]rune` 的输入，以下情况直接用 `[]rune(s)`：

- 只有几十字节的短串：收益很小；结果不逃逸且不超过 32 个字符时，标准库不分配内存，可能更快。
- 经常含非法字节：`Runes` 会退回标准库，白做一次校验。

### `Runes` 的做法

标准库会逐字符遍历两遍，一遍计数、一遍解码。`Runes` 先用 `Valid` 整体校验，之后不再检查合法性：

- 计数每次处理 32 字节。
- 解码先窄后宽：先试 8 个 ASCII 或 4 个三字节字符，命中后才试 32 个或 8 个。直接从宽块开始试，在中英混排文本里反而更慢。

## 性能

Apple M3、Go 1.26.8，语料由程序生成。

`Valid`，1 MiB 输入：

| 语料 | 相对标准库 |
|---|---|
| 纯中文 | 约 2.5 倍 |
| 中英混排 | 约 4 倍 |
| 含中文的 JSON | 约 2 倍 |
| 1 到 4 字节字符随机混合 | 约 13 倍 |
| 纯 ASCII | 约 1.3 倍 |

1 到 4 字节的极短输入与标准库基本持平。尚未在 x86 上实测。

`Runes`，相对 `[]rune(s)`，含内存分配：

| 语料 | 256 B | 4 KB | 1 MiB |
|---|---|---|---|
| 纯中文 | 3.4 倍 | 4.1 倍 | 4.8 倍 |
| 中英混排 | 2.7 倍 | 3.6 倍 | 3.1 倍 |
| 含中文的 JSON | 2.2 倍 | 2.7 倍 | 2.8 倍 |
| 1 到 4 字节字符随机混合 | 1.8 倍 | 2.6 倍 | 2.4 倍 |
| 纯 ASCII | 2.3 倍 | 2.4 倍 | 3.5 倍 |

```bash
go test -run xxx -bench 'Corpus/.*/(std|dfa-2lane|final)$' .
go test -run xxx -bench Runes .
```

## 目录

| 文件 | 内容 |
|---|---|
| `wide.go` | 校验的最终实现，入口 `Valid` |
| `runes.go` | `string` 转 `[]rune`，入口 `Runes` |
| `table64.go`、`lanes64.go` | 64 位表和多路循环，由 `internal/gen64` 生成 |
| `utf8dfa.go`、`table.go`、`lanes.go` | 按原文方案实现的 32 位版本，用于基准对比 |

修改生成器后运行 `go generate ./...`。

## 许可证

[MIT](LICENSE)
