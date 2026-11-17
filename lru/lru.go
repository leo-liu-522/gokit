// Package lru 实现固定容量的lru缓存
package lru

import (
	"container/list"
	"fmt"
)

// Cache 不是并发安全的
type Cache[K comparable, V any] struct {
	capacity int
	list     *list.List
	cache    map[K]*list.Element
}
type entry[K comparable, V any] struct {
	key   K
	value V
}

// New 当cap<=0时，会返回error
func New[K comparable, V any](cap int) (*Cache[K, V], error) {
	if cap <= 0 {
		return nil, fmt.Errorf("lru: capacity must be positive, got %d", cap)
	}
	return &Cache[K, V]{
		capacity: cap,
		list:     list.New(),
		cache:    make(map[K]*list.Element),
	}, nil
}

// Put key已经存在时更新值，并当作最近使用，超出容量时淘汰最近没使用的
func (c *Cache[K, V]) Put(key K, value V) {
	if elem, ok := c.cache[key]; ok {
		elem.Value.(*entry[K, V]).value = value
		c.list.MoveToFront(elem)
		return
	}
	ent := &entry[K, V]{
		key:   key,
		value: value,
	}
	element := c.list.PushFront(ent)
	c.cache[key] = element

	if c.list.Len() > c.capacity {
		back := c.list.Back()
		c.list.Remove(back)
		delete(c.cache, back.Value.(*entry[K, V]).key)
	}
}

// Get 命中会把key变成最近使用
func (c *Cache[K, V]) Get(key K) (V, bool) {
	var zero V
	elem, ok := c.cache[key]
	if !ok {
		return zero, false
	}
	c.list.MoveToFront(elem)
	return elem.Value.(*entry[K, V]).value, true
}

// Len 返回缓存中当前的元素个数
func (c *Cache[K, V]) Len() int {
	return len(c.cache)
}
