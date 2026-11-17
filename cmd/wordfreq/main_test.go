package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
)

// package main 也能写测试，只要把逻辑从 main() 里拆出来。

func TestCountWords(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		ignoreCase bool
		want       map[string]int
	}{
		{"basic", "go is fun\ngo is fast", false, map[string]int{"go": 2, "is": 2, "fun": 1, "fast": 1}},
		{"case sensitive", "Go go GO", false, map[string]int{"Go": 1, "go": 1, "GO": 1}},
		{"ignore case", "Go go GO", true, map[string]int{"go": 3}},
		{"trim punctuation", `secure, scalable. "quoted" (paren)`, false, map[string]int{"secure": 1, "scalable": 1, "quoted": 1, "paren": 1}},
		{"keep inner punctuation", "it's run-time it's", false, map[string]int{"it's": 2, "run-time": 1}},
		{"blank lines and tabs", "\n\n  a\tb  \n\n b \n", false, map[string]int{"a": 1, "b": 2}},
		{"pure punctuation token dropped", "a - b ...", false, map[string]int{"a": 1, "b": 1}},
		{"empty", "", false, map[string]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := countWords(strings.NewReader(tt.in), tt.ignoreCase) // 传 io.Reader 就不用建临时文件
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("countWords(%q, %v) = %v, want %v", tt.in, tt.ignoreCase, got, tt.want)
			}
		})
	}
}

func TestTopN(t *testing.T) {
	counts := map[string]int{"go": 6, "and": 4, "the": 3, "language": 3, "a": 2}
	all := []entry{{"go", 6}, {"and", 4}, {"language", 3}, {"the", 3}, {"a", 2}}
	tests := []struct {
		name string
		n    int
		want []entry
	}{
		{"top 3, tie broken by word", 3, all[:3]},
		{"n larger than len returns all", 10, all},
		{"n zero returns all", 0, all},
		{"n one", 1, all[:1]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := topN(counts, tt.n)
			if !slices.Equal(got, tt.want) { // entry 是字段全可比较的 struct，slices.Equal 能用
				t.Errorf("topN(n=%d) = %v, want %v", tt.n, got, tt.want)
			}
		})
	}
	if got := topN(map[string]int{}, 5); len(got) != 0 {
		t.Errorf("空 map 应返回空切片，实际 %v", got)
	}
}

// 测试的工作目录是包目录，所以 testdata/ 用相对路径。testdata 是 go 工具链保留的目录名，不会被当成包。
func TestRun_Sample(t *testing.T) {
	var out bytes.Buffer
	if err := run("testdata/sample.txt", 3, true, &out); err != nil {
		t.Fatalf("run 出错: %v", err)
	}
	want := fmt.Sprintf("%-12s %d\n%-12s %d\n%-12s %d\n", "go", 6, "and", 4, "language", 3)
	if out.String() != want {
		t.Errorf("输出不对:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRun_MissingFile(t *testing.T) {
	var out bytes.Buffer
	err := run("testdata/no-such-file.txt", 3, false, &out)
	if err == nil {
		t.Fatal("文件不存在应返回错误，而不是 panic 或静默")
	}
	// 错误要能被 errors.Is 识别：直接返回 os.Open 的错误，或用 %w 包装；用 %v 包装会把原错误抹掉
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("错误应能用 errors.Is(err, fs.ErrNotExist) 识别，实际 %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("出错时不应有输出，实际 %q", out.String())
	}
}
