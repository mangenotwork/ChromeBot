package browser

// cdp_dispatch.go: 按请求 ID 路由 CDP 响应，替代原先"单一全局 channel 广播"。
//
// 数据流：
//
//	WS 读协程 --> messageQueue --> 分发协程 --> mailbox[ID]（已注册的等待者）
//	                                        \-> pending[ID]（暂无人等待，等待者随后补投）
//
// 这样每个请求只会收到自己的响应，并发/嵌套调用不会再互相吞消息；无人认领的
// 响应由 janitor 定期清理，避免 map 无界增长。

import (
	"ChromeBot/utils"
	"sync"
	"time"
)

const (
	// cdpMailboxCapacity 单个等待者的缓冲深度（正常情况一次请求只有一个响应）
	cdpMailboxCapacity = 4
	// cdpPendingTTL 无等待者响应的保留时长
	cdpPendingTTL = 2 * time.Minute
	// cdpPendingMax pending 的硬上限，超限时淘汰最旧的一条
	cdpPendingMax = 4096
	// cdpJanitorInterval janitor 扫描周期
	cdpJanitorInterval = time.Minute
	// cdpMailboxIdleTTL 空 mailbox 的回收时长（短请求早已返回，之后不会再收到数据）
	cdpMailboxIdleTTL = 2 * time.Minute
)

type cdpPendingMsg struct {
	msg mess
	at  time.Time
}

type cdpMailbox struct {
	ch   chan mess
	last time.Time
}

type cdpDispatchState struct {
	mu      sync.Mutex
	boxes   map[int]*cdpMailbox
	pending map[int]cdpPendingMsg
}

var cdpDispatch = &cdpDispatchState{
	boxes:   make(map[int]*cdpMailbox),
	pending: make(map[int]cdpPendingMsg),
}

var cdpDispatcherOnce sync.Once

func init() {
	cdpStartDispatcher()
}

// cdpStartDispatcher 启动唯一的 messageQueue 消费协程与 janitor（幂等）。
func cdpStartDispatcher() {
	cdpDispatcherOnce.Do(func() {
		go cdpDispatchLoop()
		go cdpJanitorLoop()
	})
}

func cdpDispatchLoop() {
	for msg := range messageQueue {
		cdpDispatch.deliver(msg)
	}
}

func (d *cdpDispatchState) deliver(msg mess) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if box, ok := d.boxes[msg.ID]; ok {
		box.last = time.Now()
		select {
		case box.ch <- msg:
		default:
			// mailbox 已满：该 ID 的等待者没有及时消费，丢弃本条避免阻塞分发协程
			utils.Debugf("[Chrome] 消息 ID=%d 的 mailbox 已满, 丢弃响应", msg.ID)
		}
		return
	}

	// 没有等待者：先缓存，等待 cdpMsgQueue 注册时补投
	if len(d.pending) >= cdpPendingMax {
		d.evictOldestPending()
	}
	d.pending[msg.ID] = cdpPendingMsg{msg: msg, at: time.Now()}
}

func (d *cdpDispatchState) evictOldestPending() {
	oldestID := 0
	var oldest time.Time
	for id, p := range d.pending {
		if oldest.IsZero() || p.at.Before(oldest) {
			oldest = p.at
			oldestID = id
		}
	}
	if !oldest.IsZero() {
		delete(d.pending, oldestID)
	}
}

// cdpMsgQueue 返回请求 reqID 专属的响应通道。
//
// 若 pending 中已经缓存了该 ID 的响应（服务端回包比等待者注册更快），会先把缓存
// 投递到该 ID 的 mailbox 再返回，保证不丢消息。
func cdpMsgQueue(reqID int) <-chan mess {
	cdpStartDispatcher()

	d := cdpDispatch
	d.mu.Lock()
	defer d.mu.Unlock()

	box, ok := d.boxes[reqID]
	if !ok {
		box = &cdpMailbox{ch: make(chan mess, cdpMailboxCapacity)}
		d.boxes[reqID] = box
	}
	box.last = time.Now()

	if p, has := d.pending[reqID]; has {
		delete(d.pending, reqID)
		select {
		case box.ch <- p.msg:
		default:
			utils.Debugf("[Chrome] 消息 ID=%d 的 mailbox 已满, 无法补投缓存响应", reqID)
		}
	}
	return box.ch
}

func cdpJanitorLoop() {
	ticker := time.NewTicker(cdpJanitorInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		cdpSweep(now)
	}
}

// cdpSweep 清理超时的 pending 与空闲 mailbox。
func cdpSweep(now time.Time) {
	d := cdpDispatch
	d.mu.Lock()
	defer d.mu.Unlock()

	for id, p := range d.pending {
		if now.Sub(p.at) > cdpPendingTTL {
			delete(d.pending, id)
		}
	}
	for id, box := range d.boxes {
		if len(box.ch) > 0 {
			continue
		}
		if now.Sub(box.last) > cdpMailboxIdleTTL {
			delete(d.boxes, id)
		}
	}
}

// cdpResetDispatch 重置分发状态，仅用于测试隔离（生产环境 ID 单调递增，无需重置）。
func cdpResetDispatch() {
	d := cdpDispatch
	d.mu.Lock()
	defer d.mu.Unlock()
	d.boxes = make(map[int]*cdpMailbox)
	d.pending = make(map[int]cdpPendingMsg)
}
