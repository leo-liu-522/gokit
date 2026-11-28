package retry

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

var errBoom = errors.New("boom")

// failN 返回一个前 n 次失败、之后成功的 fn，以及调用计数。
func failN(n int) (fn func(context.Context) error, calls *int) {
	calls = new(int)
	return func(context.Context) error {
		*calls++
		if *calls <= n {
			return errBoom
		}
		return nil
	}, calls
}

// 所有用例都跑在 synctest 的假时钟里：等待瞬间完成，time.Since 得到的是精确的"名义时间"。
func bubble(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, f)
}

func TestPermanent(t *testing.T) {
	err := Permanent(errBoom)
	if !errors.Is(err, ErrPermanent) || !errors.Is(err, errBoom) {
		t.Fatalf("Permanent(err) 的链上应同时有 ErrPermanent 和原错误，实际 %v", err)
	}
	if err.Error() != "permanent error: boom" {
		t.Fatalf("文本应为 %q，实际 %q", "permanent error: boom", err)
	}
}

func TestRetry_SucceedsFirstTry(t *testing.T) {
	bubble(t, func(t *testing.T) {
		fn, calls := failN(0)
		start := time.Now()
		if err := Retry(context.Background(), fn); err != nil {
			t.Fatalf("第一次就成功应返回 nil，实际 %v", err)
		}
		if *calls != 1 || time.Since(start) != 0 {
			t.Fatalf("应只调用 1 次且不等待，实际 calls=%d elapsed=%v", *calls, time.Since(start))
		}
	})
}

func TestRetry_SucceedsAfterRetries(t *testing.T) {
	bubble(t, func(t *testing.T) {
		fn, calls := failN(2)
		if err := Retry(context.Background(), fn); err != nil {
			t.Fatalf("前 2 次失败第 3 次成功，默认最多 3 次，应返回 nil，实际 %v", err)
		}
		if *calls != 3 {
			t.Fatalf("应调用 3 次，实际 %d", *calls)
		}
	})
}

func TestRetry_GivesUp(t *testing.T) {
	bubble(t, func(t *testing.T) {
		fn, calls := failN(100)
		err := Retry(context.Background(), fn)
		if *calls != 3 {
			t.Fatalf("默认最多 3 次，实际调用 %d 次", *calls)
		}
		if !errors.Is(err, errBoom) {
			t.Fatalf("放弃时要用 %%w 包住最后一次的错误，实际 %v", err)
		}
		if want := "retry: gave up after 3 attempt(s): boom"; err.Error() != want {
			t.Fatalf("文本应为 %q，实际 %q", want, err)
		}

		fn, calls = failN(100)
		err = Retry(context.Background(), fn, WithMaxAttempts(5))
		if *calls != 5 || err.Error() != "retry: gave up after 5 attempt(s): boom" {
			t.Fatalf("WithMaxAttempts(5)：calls=%d err=%v", *calls, err)
		}

		fn, calls = failN(100)
		start := time.Now()
		_ = Retry(context.Background(), fn, WithMaxAttempts(1))
		if *calls != 1 || time.Since(start) != 0 {
			t.Fatalf("只许 1 次时失败后不该等待，实际 calls=%d elapsed=%v", *calls, time.Since(start))
		}

		fn, calls = failN(100)
		_ = Retry(context.Background(), fn, WithMaxAttempts(5), WithMaxAttempts(2))
		if *calls != 2 {
			t.Fatalf("选项按顺序应用，后面的覆盖前面的，应调用 2 次，实际 %d", *calls)
		}
	})
}

func TestRetry_PermanentStopsImmediately(t *testing.T) {
	bubble(t, func(t *testing.T) {
		calls := 0
		start := time.Now()
		err := Retry(context.Background(), func(context.Context) error {
			calls++
			return Permanent(errBoom)
		}, WithMaxAttempts(5))
		if calls != 1 || time.Since(start) != 0 {
			t.Fatalf("不可重试的错误应立即返回，实际 calls=%d elapsed=%v", calls, time.Since(start))
		}
		if !errors.Is(err, ErrPermanent) || !errors.Is(err, errBoom) {
			t.Fatalf("返回的错误链上应有 ErrPermanent 和原错误，实际 %v", err)
		}
		if want := "retry: gave up after 1 attempt(s): permanent error: boom"; err.Error() != want {
			t.Fatalf("文本应为 %q，实际 %q", want, err)
		}
	})
}

func TestRetry_RetryIf(t *testing.T) {
	bubble(t, func(t *testing.T) {
		errBadRequest := errors.New("bad request")
		onlyBoom := func(err error) bool { return errors.Is(err, errBoom) }

		calls := 0
		err := Retry(context.Background(), func(context.Context) error {
			calls++
			if calls == 1 {
				return errBoom // 值得重试
			}
			return errBadRequest // 不值得
		}, WithMaxAttempts(5), WithRetryIf(onlyBoom))
		if calls != 2 || !errors.Is(err, errBadRequest) {
			t.Fatalf("第 2 次的错误不在重试范围内，应在第 2 次后放弃，实际 calls=%d err=%v", calls, err)
		}

		// 自定义规则替换了默认规则：现在 Permanent 包过的 errBoom 也会被重试
		calls = 0
		_ = Retry(context.Background(), func(context.Context) error {
			calls++
			return Permanent(errBoom)
		}, WithRetryIf(onlyBoom))
		if calls != 3 {
			t.Fatalf("WithRetryIf 替换默认规则后应重试到 3 次，实际 %d", calls)
		}
	})
}

func TestRetry_RetryIfNilKeepsDefault(t *testing.T) {
	bubble(t, func(t *testing.T) {
		fn, calls := failN(100)
		err := Retry(context.Background(), fn, WithRetryIf(nil))
		if *calls != 3 || !errors.Is(err, errBoom) {
			t.Fatalf("WithRetryIf(nil) 应保持默认规则，普通错误重试到 3 次，实际 calls=%d err=%v", *calls, err)
		}

		calls2 := 0
		_ = Retry(context.Background(), func(context.Context) error {
			calls2++
			return Permanent(errBoom)
		}, WithRetryIf(nil))
		if calls2 != 1 {
			t.Fatalf("WithRetryIf(nil) 应保持默认规则，Permanent 的错误不重试，实际调用 %d 次", calls2)
		}
	})
}

func TestRetry_BackoffBaseAboveMax(t *testing.T) {
	bubble(t, func(t *testing.T) {
		var waits []time.Duration
		fn, _ := failN(100)
		_ = Retry(context.Background(), fn,
			WithJitter(false),
			WithBackoff(5*time.Second, time.Second),
			WithOnRetry(func(_ int, _ error, next time.Duration) { waits = append(waits, next) }),
		)
		if want := []time.Duration{time.Second, time.Second}; !slices.Equal(waits, want) {
			t.Fatalf("起始值大于上限时每次都按上限等待：%v，实际 %v", want, waits)
		}
	})
}

func TestRetry_BackoffSequence(t *testing.T) {
	bubble(t, func(t *testing.T) {
		var attempts []int
		var waits []time.Duration
		fn, calls := failN(100)
		start := time.Now()
		_ = Retry(context.Background(), fn,
			WithMaxAttempts(5),
			WithJitter(false),
			WithBackoff(100*time.Millisecond, 400*time.Millisecond),
			WithOnRetry(func(attempt int, err error, next time.Duration) {
				if !errors.Is(err, errBoom) {
					t.Errorf("回调拿到的应是刚失败那次的错误，实际 %v", err)
				}
				attempts = append(attempts, attempt)
				waits = append(waits, next)
			}),
		)
		ms := time.Millisecond
		if want := []time.Duration{100 * ms, 200 * ms, 400 * ms, 400 * ms}; !slices.Equal(waits, want) {
			t.Fatalf("间隔应每次翻倍、到上限封顶：%v，实际 %v", want, waits)
		}
		if !slices.Equal(attempts, []int{1, 2, 3, 4}) {
			t.Fatalf("5 次尝试之间有 4 次等待，回调的序号应为 [1 2 3 4]（最后一次失败后不回调），实际 %v", attempts)
		}
		if *calls != 5 {
			t.Fatalf("应调用 5 次，实际 %d", *calls)
		}
		if got := time.Since(start); got != 1100*ms {
			t.Fatalf("总共应等 100+200+400+400 = 1100ms，实际 %v。回调里报的时间和真正等的时间要一致", got)
		}
	})
}

func TestRetry_DefaultBackoff(t *testing.T) {
	bubble(t, func(t *testing.T) {
		var waits []time.Duration
		fn, _ := failN(100)
		_ = Retry(context.Background(), fn,
			WithMaxAttempts(7),
			WithJitter(false),
			WithOnRetry(func(_ int, _ error, next time.Duration) { waits = append(waits, next) }),
		)
		ms := time.Millisecond
		want := []time.Duration{100 * ms, 200 * ms, 400 * ms, 800 * ms, 1600 * ms, 2000 * ms}
		if !slices.Equal(waits, want) {
			t.Fatalf("默认 100ms 起、上限 2s：%v，实际 %v", want, waits)
		}
	})
}

func TestRetry_Jitter(t *testing.T) {
	bubble(t, func(t *testing.T) {
		var waits []time.Duration
		fn, _ := failN(100)
		start := time.Now()
		_ = Retry(context.Background(), fn, // 默认就带抖动
			WithMaxAttempts(9),
			WithBackoff(100*time.Millisecond, 100*time.Millisecond), // 名义间隔固定 100ms，方便检查范围
			WithOnRetry(func(_ int, _ error, next time.Duration) { waits = append(waits, next) }),
		)
		if len(waits) != 8 {
			t.Fatalf("9 次尝试应有 8 次等待，实际 %d", len(waits))
		}
		var total time.Duration
		allNominal := true
		for _, w := range waits {
			if w < 50*time.Millisecond || w > 150*time.Millisecond {
				t.Fatalf("抖动后的等待应在名义间隔的 0.5 到 1.5 倍之间（50ms 到 150ms），实际 %v", w)
			}
			if w != 100*time.Millisecond {
				allNominal = false
			}
			total += w
		}
		if allNominal {
			t.Fatal("8 次等待全都恰好是 100ms，抖动没有生效（默认应该是开的）")
		}
		if got := time.Since(start); got != total {
			t.Fatalf("回调里报的 next 之和是 %v，真正等了 %v，两者要一致", total, got)
		}
	})
}

func TestRetry_ContextAlreadyDone(t *testing.T) {
	bubble(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		fn, calls := failN(0)
		err := Retry(ctx, fn)
		if *calls != 0 {
			t.Fatalf("ctx 已经取消，fn 一次都不该调用，实际 %d 次", *calls)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("应返回 ctx 的错误，实际 %v", err)
		}
	})
}

func TestRetry_ContextInterruptsBackoff(t *testing.T) {
	bubble(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		fn, calls := failN(100)
		start := time.Now()
		err := Retry(ctx, fn, WithJitter(false), WithBackoff(time.Second, time.Second))
		if got := time.Since(start); got != 150*time.Millisecond {
			t.Fatalf("ctx 在 150ms 超时，Retry 应在 150ms 立刻返回，实际 %v", got)
		}
		if *calls != 1 {
			t.Fatalf("第 1 次失败后在等待中被打断，fn 应只调用 1 次，实际 %d", *calls)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("外面要能判断出是超时，实际 %v", err)
		}
		if !errors.Is(err, errBoom) {
			t.Fatalf("最后一次的错误也要带上（errors.Join），实际 %v", err)
		}
	})
}

func TestRetry_ContextPassedToFn(t *testing.T) {
	bubble(t, func(t *testing.T) {
		type keyT struct{}
		ctx := context.WithValue(context.Background(), keyT{}, "trace-1")
		err := Retry(ctx, func(c context.Context) error {
			if c.Value(keyT{}) != "trace-1" {
				t.Error("fn 收到的应是调用方传进来的那个 ctx")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("实际 %v", err)
		}
	})
}
