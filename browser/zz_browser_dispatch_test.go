package browser

// zz_browser_dispatch_test.go: P1「全局 messageQueue 单通道广播」修复后的
// 按 ID 路由（cdp_dispatch.go）测试。
//
// 覆盖：已注册等待者定向投递、响应早于注册时 pending 补投、TTL/空闲回收、
// 从 messageQueue 入口经分发协程的真实链路。

import (
	"testing"
	"time"
)

func TestBrXCDPDispatch(t *testing.T) {
	cdpResetDispatch()
	t.Cleanup(cdpResetDispatch)

	t.Run("delivers-to-registered-mailbox-only", func(t *testing.T) {
		cdpResetDispatch()
		ch101 := cdpMsgQueue(101)
		ch102 := cdpMsgQueue(102)

		// 等待者已注册后投递
		cdpDispatch.deliver(mess{ID: 101, Content: "resp-101"})

		select {
		case m := <-ch101:
			if m.ID != 101 || m.Content != "resp-101" {
				t.Fatalf("mailbox 101 收到 %+v", m)
			}
		case <-time.After(time.Second):
			t.Fatalf("mailbox 101 未收到定向消息")
		}

		// 另一请求不应收到（原来共享 channel 时会互相吞消息）
		select {
		case m := <-ch102:
			t.Fatalf("mailbox 102 误收 %+v", m)
		default:
		}
	})

	t.Run("pending-caches-early-response", func(t *testing.T) {
		cdpResetDispatch()
		// 响应先到、等待者后注册（fake CDP 回包通常比 cdpMsgQueue 更早）
		cdpDispatch.deliver(mess{ID: 7, Content: "early"})
		if _, ok := cdpDispatch.pending[7]; !ok {
			t.Fatalf("pending 未缓存早到响应")
		}

		ch := cdpMsgQueue(7)
		select {
		case m := <-ch:
			if m.Content != "early" || m.ID != 7 {
				t.Fatalf("补投消息 = %+v", m)
			}
		case <-time.After(time.Second):
			t.Fatalf("pending 未补投给等待者")
		}
		if _, ok := cdpDispatch.pending[7]; ok {
			t.Fatalf("pending 补投后未删除")
		}
	})

	t.Run("via-messageQueue-entry", func(t *testing.T) {
		cdpResetDispatch()
		ch := cdpMsgQueue(500) // 先注册等待者
		messageQueue <- mess{ID: 500, Content: "via-queue"}
		select {
		case m := <-ch:
			if m.ID != 500 || m.Content != "via-queue" {
				t.Fatalf("分发协程投递 = %+v", m)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("分发协程未投递 messageQueue 入口消息")
		}
	})

	t.Run("janitor-expires-pending-and-idle-mailbox", func(t *testing.T) {
		cdpResetDispatch()
		cdpDispatch.deliver(mess{ID: 8, Content: "orphan"})
		ch9 := cdpMsgQueue(9)
		if len(cdpDispatch.pending) != 1 {
			t.Fatalf("pending len = %d", len(cdpDispatch.pending))
		}

		// 3 分钟后再扫：pending 超 TTL 2min、无数据的 mailbox 超空闲 TTL 被回收
		cdpSweep(time.Now().Add(3 * time.Minute))
		if len(cdpDispatch.pending) != 0 {
			t.Fatalf("pending 未按 TTL 清理: %v", cdpDispatch.pending)
		}
		if _, ok := cdpDispatch.boxes[9]; ok {
			t.Fatalf("空闲 mailbox 未回收")
		}

		// 回收后同 ID 的消息重新进入 pending，而不会写进已废弃 channel
		cdpDispatch.deliver(mess{ID: 9, Content: "late"})
		if _, ok := cdpDispatch.pending[9]; !ok {
			t.Fatalf("回收后的 ID 消息未进入 pending")
		}
		select {
		case m := <-ch9:
			t.Fatalf("已回收 mailbox 仍收到消息 %+v", m)
		default:
		}
	})

	t.Run("pending-hard-cap", func(t *testing.T) {
		cdpResetDispatch()
		for i := 0; i < cdpPendingMax+10; i++ {
			cdpDispatch.deliver(mess{ID: 100000 + i, Content: "x"})
		}
		if len(cdpDispatch.pending) > cdpPendingMax {
			t.Fatalf("pending len = %d, want <= %d", len(cdpDispatch.pending), cdpPendingMax)
		}
	})
}
