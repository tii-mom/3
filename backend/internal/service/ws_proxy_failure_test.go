package service

import (
	"testing"
	"time"
)

func TestAdvanceWSProxyFailure(t *testing.T) {
	now := time.Now()

	t.Run("首次失败只记录不冷却", func(t *testing.T) {
		rec, reached := advanceWSProxyFailure(wsProxyFailureRecord{}, now)
		if reached {
			t.Fatal("首次失败不应触发冷却")
		}
		if rec.count != 1 || !rec.first.Equal(now) {
			t.Fatalf("record = %+v, want count=1 first=now", rec)
		}
	})

	t.Run("窗口内第二次失败触发冷却", func(t *testing.T) {
		rec := wsProxyFailureRecord{first: now, count: 1}
		_, reached := advanceWSProxyFailure(rec, now.Add(30*time.Second))
		if !reached {
			t.Fatal("窗口内第二次失败应触发冷却")
		}
	})

	t.Run("窗口外重新计数", func(t *testing.T) {
		rec := wsProxyFailureRecord{first: now, count: 1}
		next, reached := advanceWSProxyFailure(rec, now.Add(3*time.Minute))
		if reached {
			t.Fatal("窗口外失败不应沿用旧计数")
		}
		if next.count != 1 {
			t.Fatalf("count = %d, want 1", next.count)
		}
	})
}
