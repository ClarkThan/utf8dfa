# utf8dfa

用 shift-DFA 实现的 Go 版 UTF-8 校验器，纯 Go、无汇编、无 `unsafe`，结果与标准库 `unicode/utf8.Valid` 一致。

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

```go
ok := utf8dfa.Valid(data) // data 为 []byte
```

只返回是否合法，不给出出错位置。

## 性能

Apple M3、Go 1.26.8，1 MiB 输入，语料由程序生成：

| 语料 | 相对标准库 |
|---|---|
| 纯中文 | 约 2.5 倍 |
| 中英混排 | 约 4 倍 |
| 含中文的 JSON | 约 2 倍 |
| 1 到 4 字节字符随机混合 | 约 13 倍 |
| 纯 ASCII | 约 1.3 倍 |

1 到 4 字节的极短输入与标准库基本持平。尚未在 x86 上实测。

```bash
go test -run xxx -bench 'Corpus/.*/(std|dfa-2lane|final)$' .
```

## 目录

| 文件 | 内容 |
|---|---|
| `wide.go` | 最终实现，入口 `Valid` |
| `table64.go`、`lanes64.go` | 64 位表和多路循环，由 `internal/gen64` 生成 |
| `utf8dfa.go`、`table.go`、`lanes.go` | 按原文方案实现的 32 位版本，用于基准对比 |

修改生成器后运行 `go generate ./...`。
