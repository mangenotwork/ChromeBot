package browser

import "fmt"

// 定义全局消息通道
type mess struct {
	ID      int
	Content string
}

var messageQueue = make(chan mess, 100) // 缓冲队列

// ConnTabDone 通知 tab 连接读协程结束；带缓冲 + 非阻塞发送，避免读协程停在
// ReadMessage 时调用方永久阻塞。
var ConnTabDone = make(chan struct{}, 1)

// nextMsgID 加锁分配一个全局唯一的消息 ID（自增）；未初始化时返回 0。
func nextMsgID() int {
	mu.Lock()
	defer mu.Unlock()
	if chromeInstance == nil {
		return 0
	}
	chromeInstance.NextID++
	return chromeInstance.NextID
}

// GetNextMsgID 获取当前消息ID并把 NextID 自增（线程安全）；未初始化时返回 0。
func GetNextMsgID() int {
	mu.Lock()
	defer mu.Unlock()
	if chromeInstance == nil {
		fmt.Println("[Chrome]未初始化")
		return 0
	}
	id := chromeInstance.NextID
	chromeInstance.NextID++
	return id
}
