package strutil

import (
	"maps"
	"testing"
)

func TestReverse(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"ascii", "hello", "olleh"},
		{"empty", "", ""},
		{"single rune", "界", "界"},
		{"chinese", "你好世界", "界世好你"},
		{"emoji and accents", "héllo, 世界👋", "👋界世 ,olléh"}, // é 是单码点 U+00E9；emoji 是 4 字节
		{"spaces kept", "a b  c", "c  b a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Reverse(tt.in); got != tt.want {
				t.Errorf("Reverse(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestIsPalindrome(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"simple", "racecar", true},
		{"with punctuation", "A man, a plan, a canal: Panama", true},
		{"not palindrome", "hello", false},
		{"empty", "", true},
		{"single", "x", true},
		{"mixed case", "Noon", true},
		{"digits", "12321", true},
		{"digits not", "12345", false},
		{"chinese", "上海自来水来自海上", true},
		{"no lemon", "No lemon, no melon", true},
		{"only punctuation", "!!, ..", true}, // 过滤后什么都不剩，按空串处理
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsPalindrome(tt.in); got != tt.want {
				t.Errorf("IsPalindrome(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestWordCount(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]int
	}{
		{"basic", "go is fun go is fast", map[string]int{"go": 2, "is": 2, "fun": 1, "fast": 1}},
		{"empty", "", map[string]int{}},
		{"extra whitespace", "  go\tis\n\nfun  go ", map[string]int{"go": 2, "is": 1, "fun": 1}},
		{"case sensitive", "Go go GO", map[string]int{"Go": 1, "go": 1, "GO": 1}},
		{"punctuation kept", "go, go!", map[string]int{"go,": 1, "go!": 1}}, // strutil 不去标点，wordfreq 才去
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WordCount(tt.in)
			if !maps.Equal(got, tt.want) { // maps.Equal 把 nil map 和空 map 视为相等
				t.Errorf("WordCount(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
