package browser

// chrome_process_state.go 提供 ChromeProcess 可变字段的并发安全访问器。
//
// 约定：
//  1. 生产代码禁止直接读写 NowTab/NowTabWSConn/NowTabSession/NowTabTargetId/
//     CloseState/BrowserWSConn，统一走本文件的访问器；
//  2. 访问器只做一次锁内拷贝，锁外做 WS IO / HTTP 等阻塞操作，避免持锁阻塞；
//  3. 不要在已持 stateMu 时再次调用访问器（RWMutex 不可重入），也不要让锁顺序
//     与 browserWSMu 反向（统一顺序：browserWSMu -> stateMu）。

import "github.com/gorilla/websocket"

// browserWS 返回浏览器 debugger WS 连接快照。
func (c *ChromeProcess) browserWS() *websocket.Conn {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.BrowserWSConn
}

// setBrowserWS 更新浏览器 debugger WS 连接。
func (c *ChromeProcess) setBrowserWS(conn *websocket.Conn) {
	c.stateMu.Lock()
	c.BrowserWSConn = conn
	c.stateMu.Unlock()
}

// nowTabWS 返回当前 tab WS 连接快照（调用方应在锁外使用该连接）。
func (c *ChromeProcess) nowTabWS() *websocket.Conn {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.NowTabWSConn
}

// setNowTabWS 更新当前 tab WS 连接。
func (c *ChromeProcess) setNowTabWS(conn *websocket.Conn) {
	c.stateMu.Lock()
	c.NowTabWSConn = conn
	c.stateMu.Unlock()
}

// nowTabSession 返回当前 tab 的 CDP session。
func (c *ChromeProcess) nowTabSession() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.NowTabSession
}

// setNowTabSession 更新当前 tab 的 CDP session。
func (c *ChromeProcess) setNowTabSession(session string) {
	c.stateMu.Lock()
	c.NowTabSession = session
	c.stateMu.Unlock()
}

// nowTabTargetID 返回当前 tab 的 targetId。
func (c *ChromeProcess) nowTabTargetID() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.NowTabTargetId
}

// setNowTabTargetID 更新当前 tab 的 targetId。
func (c *ChromeProcess) setNowTabTargetID(targetID string) {
	c.stateMu.Lock()
	c.NowTabTargetId = targetID
	c.stateMu.Unlock()
}

// nowTab 返回当前 tab 标题。
func (c *ChromeProcess) nowTab() string {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.NowTab
}

// setNowTab 更新当前 tab 标题。
func (c *ChromeProcess) setNowTab(title string) {
	c.stateMu.Lock()
	c.NowTab = title
	c.stateMu.Unlock()
}

// closeState 返回关闭状态。
func (c *ChromeProcess) closeState() bool {
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	return c.CloseState
}

// setCloseState 更新关闭状态。
func (c *ChromeProcess) setCloseState(v bool) {
	c.stateMu.Lock()
	c.CloseState = v
	c.stateMu.Unlock()
}
