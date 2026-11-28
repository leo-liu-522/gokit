// Package retry 提供带指数退避的重试。
//
// 用法：
//
//	err := retry.Retry(ctx, func(ctx context.Context) error {
//		return callRemote(ctx)
//	}, retry.WithMaxAttempts(5), retry.WithBackoff(200*time.Millisecond, 5*time.Second))
//
// 默认最多执行 3 次，间隔从 100ms 起每次翻倍、上限 2s，带抖动。
// 用 [Permanent] 包住的错误不会被重试。等待期间 ctx 结束会立刻返回。
package retry

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// config 不导出，外面只能通过 Option 修改。
type config struct {
	maxAttempts int
	baseDelay   time.Duration
	maxDelay    time.Duration
	jitter      bool
	retryIf     func(error) bool
	onRetry     func(attempt int, err error, next time.Duration)
}

// Option 是一个修改配置的函数。
type Option func(*config)

// WithMaxAttempts 设置最多执行 fn 多少次（包括第一次）。默认 3。
func WithMaxAttempts(n int) Option {
	return func(c *config) {
		c.maxAttempts = n
	}
}

// WithBackoff 设置退避的起始间隔和上限。默认 100ms 起，上限 2s。
// 间隔每次翻倍，到上限后不再增长：100ms、200ms、400ms、…、2s、2s。
// base 大于 max 时，从第一次起就按 max 等待。
func WithBackoff(base, max time.Duration) Option {
	return func(c *config) {
		c.baseDelay = base
		c.maxDelay = max
	}
}

// WithJitter 设置是否给间隔加抖动。默认开。
// 开启时每次实际等待的时间在"名义间隔的 0.5 倍到 1.5 倍"之间随机；关闭时就是名义间隔本身。
// 为什么要抖动：一批客户端同时失败，不抖动就会在完全相同的时刻一起重试，把刚恢复的服务再次打垮。
func WithJitter(on bool) Option {
	return func(c *config) {
		c.jitter = on
	}
}

// WithRetryIf 设置"哪些错误值得重试"：f 返回 false 的错误立即放弃。
// 默认规则：链上有 ErrPermanent 的不重试，其他都重试。
// f 为 nil 时保持默认规则。
func WithRetryIf(f func(error) bool) Option {
	return func(c *config) {
		if f != nil {
			c.retryIf = f
		}
	}
}

// WithOnRetry 设置每次"决定要重试、开始等待之前"的回调，常用来打日志。
// attempt 是刚失败的那次的序号（从 1 开始），err 是那次的错误，next 是接下来实际要等多久。
// 最后一次失败之后不会再重试，所以不调用回调。
func WithOnRetry(f func(attempt int, err error, next time.Duration)) Option {
	return func(c *config) {
		c.onRetry = f
	}
}

// ErrPermanent 是哨兵：链上有它的错误默认不重试。
var ErrPermanent = errors.New("permanent error")

// Permanent 把 err 标记成不可重试：返回的错误 errors.Is(结果, ErrPermanent) 和 errors.Is(结果, err) 都要为 true。
// 文本是 "permanent error: <err 的文本>"。
func Permanent(err error) error {
	return fmt.Errorf("%w: %w", ErrPermanent, err)
}

// Retry 执行 fn，失败后按退避间隔重试，直到成功、次数用尽、遇到不该重试的错误、或 ctx 结束。
//
// 返回值：
//   - fn 成功：nil
//   - 次数用尽，或遇到不该重试的错误：文本为 "retry: gave up after <已执行次数> attempt(s): <最后一次的错误>"，
//     并且用 %w 包住最后一次的错误
//   - ctx 结束（调用 fn 之前发现，或者在等待途中发现）：立刻返回 errors.Join(ctx.Err(), 最后一次的错误)，
//     外面 errors.Is(err, context.Canceled) 或 context.DeadlineExceeded 要能判断出来
//
// 规则：
//   - 每次调用 fn 之前先检查 ctx，已经结束就不再调用
//   - 等待不能用 time.Sleep，ctx 结束要立刻醒
//   - 最后一次失败之后不等待，直接返回
func Retry(ctx context.Context, fn func(ctx context.Context) error, opts ...Option) error {
	cfg := &config{
		maxAttempts: 3,
		baseDelay:   100 * time.Millisecond,
		maxDelay:    2 * time.Second,
		jitter:      true,
		retryIf: func(err error) bool {
			return !errors.Is(err, ErrPermanent)
		},
	}
	for _, opt := range opts {
		opt(cfg)
	}
	var lastErr error
	base := min(cfg.baseDelay, cfg.maxDelay) // 起始值不超过上限
	for attempt := 1; ; attempt++ {
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), lastErr)
		}
		if lastErr = fn(ctx); lastErr == nil {
			return nil
		}
		if attempt >= cfg.maxAttempts || (cfg.retryIf != nil && !cfg.retryIf(lastErr)) {
			return fmt.Errorf("retry: gave up after %d attempt(s): %w", attempt, lastErr)
		}

		wait := base
		if cfg.jitter && base > 0 {
			wait = base/2 + rand.N(base)
		}
		if cfg.onRetry != nil {
			cfg.onRetry(attempt, lastErr, wait)
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(ctx.Err(), lastErr)
		case <-timer.C:
		}
		base = min(cfg.maxDelay, base*2)
	}
}
