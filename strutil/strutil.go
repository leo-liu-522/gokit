// Package strutil 提供处理 UTF-8 字符串的工具函数。
// 所有函数按字符（rune）而不是按字节处理，中文和 emoji 不会被切坏。
package strutil

import (
	"slices"
	"strings"
	"unicode"
)

// Reverse 返回 s 按字符反转后的字符串。多字节字符保持完整，例如 "世界" 反转为 "界世"。
func Reverse(s string) string {
	runes := []rune(s)
	var result []rune
	for _, rune := range slices.Backward(runes) {
		result = append(result, rune)
	}
	return string(result)
}

// IsPalindrome 判断 s 是否为回文。忽略大小写和非字母数字字符，
// 所以 "A man, a plan, a canal: Panama" 返回 true。空串和不含字母数字的串视为回文。
func IsPalindrome(s string) bool {
	var runes []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			runes = append(runes, unicode.ToLower(r))
		}
	}

	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		if runes[i] != runes[j] {
			return false
		}
	}
	return true
}

// WordCount 统计每个单词出现的次数，单词按空白分隔，区分大小写。
// 没有单词时返回空 map，不返回 nil。
func WordCount(s string) map[string]int {
	maps := make(map[string]int)

	for _, k := range strings.Fields(s) {
		maps[k] = maps[k] + 1
	}
	return maps
}
