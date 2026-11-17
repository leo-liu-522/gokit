// wordfreq 读取文件统计词频，打印出现次数最多的前 N 个词。
//
// 用法：
//
//	go run ./cmd/wordfreq -top 5 -ignore-case cmd/wordfreq/testdata/sample.txt
//
// 行为：
//   - -top N（默认 10）、-ignore-case（默认 false）
//   - 逐行读文件，不一次读进内存
//   - 单词按空白切分，去掉首尾标点；"it's"、"run-time" 中间的标点保留
//   - 按次数降序，次数相同的按字母序
//   - 文件打不开时错误写到 stderr，退出码 1；参数错误退出码 2
//
// 结构：countWords 和 topN 是纯函数，run 把它们串起来，main 只做参数解析和退出码。
package main

import (
	"bufio"
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
)

// entry 是排序后的一项。map 本身无序，要排序就得先倒进 slice。
type entry struct {
	word  string
	count int
}

// countWords 逐行读 r，按空白切词、去首尾标点、按需转小写，返回词频。
// 读取出错（Scanner.Err）要返回，不要吞掉。
func countWords(r io.Reader, ignoreCase bool) (map[string]int, error) {
	m := make(map[string]int)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		words := strings.FieldsSeq(line)
		for word := range words {
			word = strings.TrimFunc(word, unicode.IsPunct)
			if word == "" {
				continue
			}
			if ignoreCase {
				word = strings.ToLower(word)

			}
			m[word]++
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return m, nil
}

// topN 按 count 降序、同 count 按 word 升序排，返回前 n 项；n <= 0 或 n 超过总数时返回全部。
func topN(counts map[string]int, n int) []entry {
	res := make([]entry, 0, len(counts))
	for k, v := range counts {
		res = append(res, entry{k, v})
	}
	slices.SortFunc(res, func(e entry, e2 entry) int {
		return cmp.Or(cmp.Compare(e2.count, e.count), cmp.Compare(e.word, e2.word))
	})
	if n <= 0 || len(res) < n {
		return res
	}
	return res[:n]
}

// run 打开文件、统计、排序，按 "%-12s %d\n" 逐行写到 out。
// 为什么不直接写在 main 里：os.Exit 会跳过 defer，f.Close 放在 main 里配 os.Exit 就不会执行；
// 而且 run 接收 io.Writer，测试可以传 bytes.Buffer 检查输出。
func run(path string, top int, ignoreCase bool, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	counts, err := countWords(file, ignoreCase)
	if err != nil {
		return err
	}
	entries := topN(counts, top)
	for _, e := range entries {
		fmt.Fprintf(out, "%-12s %d\n", e.word, e.count)
	}
	return nil
}

func main() {
	top := flag.Int("top", 10, "打印前 N 个词")
	ignoreCase := flag.Bool("ignore-case", false, "忽略大小写")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: wordfreq [-top N] [-ignore-case] <file>")
		os.Exit(2) // 2 是 flag 包自己用的"用法错误"退出码，跟它保持一致
	}
	if err := run(flag.Arg(0), *top, *ignoreCase, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "wordfreq:", err)
		os.Exit(1)
	}
}
