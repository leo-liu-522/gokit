package lru

import (
	"testing"
)

// mustNew 创建缓存，失败就直接让测试失败。测试里的小工具函数。
// t.Helper() 的作用：失败时报的行号是调用 mustNew 的那一行，而不是这个函数里面。
func mustNew(t *testing.T, cap int) *Cache[string, int] {
	t.Helper()
	c, err := New[string, int](cap)
	if err != nil {
		t.Fatalf("New(%d) 返回错误：%v", cap, err)
	}
	return c
}

// op 描述对缓存做的一步操作，以及这一步期望看到什么。
// 表驱动测试的思路：把"每个用例不一样的东西"抽成数据，"每个用例都一样的流程"只写一遍。
// LRU 的用例是一串操作，所以数据就是一个 []op。
type op struct {
	kind   string // "put" 或 "get"
	key    string
	value  int  // put：要写入的值；get：期望读到的值
	wantOK bool // 只对 get 有意义：期望命中还是未命中
}

// 两个小函数，让用例表读起来像一句话。不写它们就得每行写 op{kind: "put", key: "a", value: 1}
func put(key string, value int) op { return op{kind: "put", key: key, value: value} }
func hit(key string, want int) op  { return op{kind: "get", key: key, value: want, wantOK: true} }
func miss(key string) op           { return op{kind: "get", key: key, wantOK: false} }

func TestCache(t *testing.T) {
	// 用例表：匿名结构体的切片（补课 A struct 第 6 节）。一行是一个用例
	tests := []struct {
		name    string // 用例名，失败时会显示，也能用 -run 单独跑
		cap     int
		ops     []op
		wantLen int // 全部操作做完之后的 Len
	}{
		{
			name:    "放进去能取出来",
			cap:     2,
			ops:     []op{put("a", 1), hit("a", 1)},
			wantLen: 1,
		},
		{
			name:    "取不存在的key",
			cap:     2,
			ops:     []op{miss("a")},
			wantLen: 0,
		},
		{
			name: "超过容量淘汰最旧的",
			cap:  2,
			ops: []op{
				put("a", 1), put("b", 2), put("c", 3), // 放第三个时 a 最旧，被淘汰
				miss("a"), hit("b", 2), hit("c", 3),
			},
			wantLen: 2,
		},
		{
			name: "淘汰机制",
			cap:  2,
			ops: []op{
				put("a", 1), put("b", 2), hit("a", 1), put("c", 3),
				miss("b"), hit("a", 1), hit("c", 3),
			},
			wantLen: 2,
		},
		{
			name: "重复put",
			cap:  2,
			ops: []op{
				put("a", 1), put("a", 2), hit("a", 2),
				put("b", 3), hit("a", 2),
			},
			wantLen: 2,
		},
		{
			name: "重复put同样的key",
			cap:  2,
			ops: []op{
				put("a", 1), put("a", 2), hit("a", 2),
			},
			wantLen: 1,
		},
	}

	// 流程只写一遍：建缓存，按顺序执行每一步，最后查 Len
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { // 每个用例是一个子测试，互不影响
			c := mustNew(t, tt.cap)
			for i, o := range tt.ops {
				switch o.kind {
				case "put":
					c.Put(o.key, o.value)
				case "get":
					got, ok := c.Get(o.key)
					if ok != o.wantOK || got != o.value {
						// 报错里带上是第几步，否则一长串操作里找不到是哪一步错了
						t.Fatalf("第 %d 步 Get(%q) = (%d, %v)，应为 (%d, %v)", i+1, o.key, got, ok, o.value, o.wantOK)
					}
				default:
					t.Fatalf("第 %d 步：不认识的操作 %q", i+1, o.kind)
				}
			}
			if c.Len() != tt.wantLen {
				t.Fatalf("Len() = %d，应为 %d", c.Len(), tt.wantLen)
			}
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		cap     int
		wantErr bool
	}{
		{
			name:    "容量为0",
			cap:     0,
			wantErr: true,
		},
		{
			name:    "容量为1",
			cap:     1,
			wantErr: false,
		}, {
			name:    "容量为-1",
			cap:     -1,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New[string, int](tt.cap)
			if (err != nil) != tt.wantErr {
				t.Errorf("New() error = %v cap = %d, wantErr %v", err, tt.cap, tt.wantErr)
			}
		})
	}
}
