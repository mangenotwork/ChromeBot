package browser

import (
	"ChromeBot/utils"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	gt "github.com/mangenotwork/gathertool"
)

// getFirstTabWsFunc 是 GetFirstTabWs 的可注入 seam：默认行为不变，
// 测试可用 fake 模拟“首次失败、重试后成功”的初始化路径。
var getFirstTabWsFunc = GetFirstTabWs

// DefaultNowTab 默认当前交互Tab
// isOP 是否是操作， 点击，输入，截图
// 失败时返回 false（不再 os.Exit/弹阻塞框），由上层判断是否继续。
func DefaultNowTab(isOP bool) bool {
	inst, _ := getChromeState()
	if inst == nil {
		fmt.Println("[Chrome]未初始化浏览器进程,请执行chrome init命令进行初始化")
		return false
	}

	if isOP {
		fmt.Println("CheckTab ....")
		CheckTab() // 检查当前操作是tab是否被意外丢失
	}

	if inst.nowTabWS() != nil {
		fmt.Println("[Chrome]获取浏览器tab页聚焦")
		return true
	}

	windowSize := inst.WindowSize
	proxy := inst.Proxy
	userPath := inst.UserPath
	device := inst.Device
	isNew := inst.IsNew
	retryTimes := 4
	firstTabWsOK := false

	targetId, webSocketDebuggerUrl, err := getFirstTabWsFunc()
	if err != nil {
		log.Println("[Chrome] 初始化失败 err = ", err)
		for i := 0; i < retryTimes; i++ {
			_ = Close()
			ChromeInit(windowSize, proxy, userPath, device, isNew)
			var newErr error
			targetId, webSocketDebuggerUrl, newErr = getFirstTabWsFunc()
			if newErr == nil {
				firstTabWsOK = true
				break
			}
		}
		if !firstTabWsOK {
			fmt.Println("[Chrome] 浏览器初始化失败, 当前操作终止")
			return false
		}
	}

	// 重试可能替换了单例，重新取一次
	inst, _ = getChromeState()
	if inst == nil {
		fmt.Println("[Chrome] 初始化后实例为空, 当前操作终止")
		return false
	}
	inst.setNowTabTargetID(targetId)
	inst.NowTabWSUrl = webSocketDebuggerUrl

	// 默认第一个Tab,并连接Chrome DevTools WebSocket
	wsConn, err := ConnTab()
	if err != nil {
		fmt.Println("[Chrome] 默认连接第一个Tab出现错误, err : ", err)
		return false
	}
	inst.setNowTabWS(wsConn)

	session, err := GetSession()
	if err != nil {
		fmt.Println("[Chrome] 默认连接第一个Tab创建session出现错误, err : ", err)
		return false
	}
	utils.Debug("获取到 session = ", session)
	inst.setNowTabSession(session)

	// 启动页面监听
	err = PageEnable()
	if err != nil {
		log.Println("页面加载失败: ", err)
		return false
	}
	return true
}

func ConnTab() (*websocket.Conn, error) {
	inst, _ := getChromeState()
	if inst == nil {
		return nil, fmt.Errorf("浏览器未初始化")
	}
	if inst.NowTabWSUrl == "" {
		return nil, fmt.Errorf("url is null")
	}
	// 使用Dialer建立连接
	utils.Debug("建立连接: ", inst.NowTabWSUrl)
	conn, _, err := websocket.DefaultDialer.Dial(inst.NowTabWSUrl, nil)
	if err != nil {
		// 不终止进程：错误返回给上层，由重试/提示逻辑处理
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	// 启动一个goroutine来接收服务器消息

	go func() {

		nowDone := make(chan struct{}, 1)
		defer close(nowDone)

		defer func() {
			if r := recover(); r != nil {
				// 记录日志但不 panic（goroutine 内的 panic 无法被调用方 recover）
				log.Printf("[SafeWebSocket] Recovered panic in SafeRead: %v", r)
			}
		}()

		for {
			select {
			case <-ConnTabDone:
				fmt.Println("[Chrome] ws 连接收到结束....")

				if inst.closeState() {
					_ = conn.Close()
					return
				}

			case <-nowDone:
				fmt.Println("[Chrome] ws 连接断开执行结束....")
				return
			default:
				if conn == nil {
					fmt.Println("[Chrome] ws 连接失败")
					break
				}
				_, message, err := conn.ReadMessage()

				if err != nil {
					if err != io.EOF && !strings.Contains(err.Error(), "unexpected EOF") {
						//log.Println("接收消息失败:", err)
						time.Sleep(1 * time.Second) // 避免太快阻塞了
						continue

					} else {
						log.Println("控制谷歌似乎断开了 p = ", inst.Port, " ,err = ", err)
						inst.setNowTabWS(nil)

						// 检查4次
						for i := 0; i < 4; i++ {
							time.Sleep(2 * time.Second)
							// 检查是否进程被关闭
							isRun, err := isProcessRunning(inst.PID)
							if err != nil {
								fmt.Println("控制谷歌似乎断开了,检查进程错误, err = ", err.Error())
							}
							fmt.Println("控制谷歌似乎断开了 pid = ", inst.PID, " | isRun = ", isRun)
							if !isRun {
								fmt.Println("[Chrome]浏览器进程被关闭了,请重新初始化！")
								resetChromeState()
								resetOnce()
								break
							}
						}

						time.Sleep(1 * time.Second)
						select {
						case nowDone <- struct{}{}:
						default:
						}
						continue
					}

				}

				msgDebug := string(message)
				if len(msgDebug) > 4000 {
					msgDebug = msgDebug[0:4000] + " --> 太多了省略 ..."
				}

				utils.Debugf("=====> 收到服务器回复: %s", msgDebug)

				// getRequestImg(string(message))  // 监听到图片资源

				result, err := gt.Json2Map(string(message))
				if err != nil {
					gt.Error("回复内容解析错误")
				} else {

					// 提取sessionId
					sessionId, sessionIdOK := result["sessionId"].(string)
					if !sessionIdOK {
						sessionId = ""
					}

					// 监听页面加载事件
					method, methodOK := result["method"].(string)
					if methodOK {
						// 关键修改5：优化通道发送逻辑，避免阻塞
						var sendFlag bool
						if method == "Page.loadEventFired" {
							sendFlag = true
						}

						if sendFlag && sessionId != "" {
							// 使用select+default，避免NowPageLoadEventFired无缓冲时阻塞
							select {
							case NowPageLoadEventFired <- sessionId:
								utils.Debugf("发送页面加载事件，sessionId: %s", sessionId)
							default:
								utils.Debugf("NowPageLoadEventFired通道阻塞，跳过发送: %s", sessionId)
							}
						}
					}

					id, ok := result["id"].(float64)
					//gt.Info(id, ok)
					if !ok {
						//gt.Error("回复消息没有id")
					} else {
						messageQueue <- mess{
							ID:      int(id),
							Content: string(message),
						}
					}

				}

			}
		}
	}()
	return conn, nil
}

func CloseNowTabConn() {
	// 非阻塞通知：读协程若正好停在 ReadMessage，信号可能被丢弃；用超时兜底，
	// 避免 Close() 等关闭流程被永久阻塞。
	select {
	case ConnTabDone <- struct{}{}:
	case <-time.After(100 * time.Millisecond):
		utils.Debug("[Chrome] CloseNowTabConn 通知超时, 读协程可能空闲")
	}
}

// getJSONStringField 从 map 中取字符串字段，缺失或类型不符时返回 error（不再 panic）。
func getJSONStringField(m map[string]interface{}, key string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", fmt.Errorf("json/list 缺少字段 %s", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("json/list 字段 %s 不是字符串(%T)", key, v)
	}
	return s, nil
}

func GetFirstTabWs() (string, string, error) {
	inst, _ := getChromeState()
	if inst == nil {
		return "", "", fmt.Errorf("浏览器未初始化")
	}
	utils.Debug("c.UserPath = ", inst.UserPath)
	isNew := !utils.PathExists(inst.UserPath)
	utils.Debug("isNew = ", isNew)
	fmt.Println("当前进程port = ", inst.Port)
	tabUrl := fmt.Sprintf("http://127.0.0.1:%d/json/list", inst.Port)
	utils.Debug("tabUrl = ", tabUrl)
	fmt.Println("tabUrl = ", tabUrl)

	var targetId = ""
	var webSocketDebuggerUrl = ""
	var e2r gt.Err2Retry = true
	ctx, err := gt.Get(tabUrl, gt.RetryTimes(2), e2r, gt.ReqTimeOutMs(2000))
	if err != nil {
		fmt.Println("请求失败: ", err)
		return "", "", err
	}
	utils.Debug("json/list = ", ctx.RespBodyString())

	dataArr := make([]map[string]interface{}, 0)
	err = json.Unmarshal([]byte(ctx.RespBodyString()), &dataArr)
	if err != nil {
		return "", "", err
	}

	utils.Debug("rList = ", dataArr)

	var dataMap map[string]interface{}
	if isNew && len(dataArr) > 1 {
		dataMap = gt.Any2Map(dataArr[1])
	} else if len(dataArr) > 0 {
		dataMap = gt.Any2Map(dataArr[0])
	} else {
		// 空列表必须显式报错，否则上层会把空 targetId 当成初始化成功
		return "", "", fmt.Errorf("[Chrome] 未找到可用的tab(/json/list 为空)")
	}

	targetId, err = getJSONStringField(dataMap, "id")
	if err != nil {
		return "", "", err
	}
	webSocketDebuggerUrl, err = getJSONStringField(dataMap, "webSocketDebuggerUrl")
	if err != nil {
		return "", "", err
	}
	// title 缺失只影响展示，不阻断初始化
	if title, titleErr := getJSONStringField(dataMap, "title"); titleErr == nil {
		inst.setNowTab(title)
	} else {
		utils.Debug("[Chrome] tab title 不可用: ", titleErr)
		inst.setNowTab("")
	}

	utils.Debugf("ws url %s", webSocketDebuggerUrl)
	return targetId, webSocketDebuggerUrl, nil
}

func GetSession() (string, error) {
	_, err := activateTarget()
	if err != nil {
		log.Println("[Chrome]执行activateTarget遇到错误， err = ", err.Error())
	}
	return attachToTarget()
}

func attachToTarget() (string, error) {
	inst, _ := getChromeState()
	if inst == nil {
		return "", fmt.Errorf("浏览器未初始化")
	}
	// 先取连接快照，锁外做 WS 写，避免持有 stateMu 阻塞。
	conn := inst.nowTabWS()
	if conn == nil {
		return "", fmt.Errorf("当前tab连接未建立")
	}

	reqID := nextMsgID()
	message := fmt.Sprintf(`{
	   "id": %d,
	   "method": "Target.attachToTarget",
	   "params": {
	       "targetId": "%s",
        	"flatten": true
	   }
	}`, reqID, inst.nowTabTargetID())
	err := conn.WriteMessage(websocket.TextMessage, []byte(message))
	if err != nil {
		log.Println("[Chrome]发送消息失败:", err)
		return "", fmt.Errorf("发送消息失败")
	}
	utils.Debugf("发送消息: %s", message)

	timeout := 6 * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop() // 重要：确保计时器被清理

	for {
		select {
		case msg, ok := <-cdpMsgQueue(reqID):
			if !ok {
				gt.Info("消息队列已关闭")
				return "", fmt.Errorf("消息队列已关闭")
			}
			utils.Debug("收到的消息 -> ", msg.Content)
			if reqID == msg.ID {
				result, err := gt.Json2Map(msg.Content)
				if err != nil {
					gt.Error("回复内容解析错误")
				} else {
					resultData, resultDataOK := result["result"]
					if resultDataOK {
						resultDataMap, hasMap := resultData.(map[string]any)
						if hasMap {
							if sessionIdData, sessionIdHas := resultDataMap["sessionId"]; sessionIdHas {
								session, sessionOK := sessionIdData.(string)
								if !sessionOK {
									return "", fmt.Errorf("sessionId 字段类型错误(%T)", sessionIdData)
								}
								return session, nil
							}
						}
					}
				}

				return "", fmt.Errorf("未获取到 sessionId: %s", msg.Content)
			}

		case <-timer.C:
			gt.Info("6秒未收到消息")
			return "", fmt.Errorf("接收消息超时; 6秒未收到消息")
		}
	}

}

func activateTarget() (string, error) {
	inst, _ := getChromeState()
	if inst == nil {
		return "", fmt.Errorf("浏览器未初始化")
	}
	// 先取连接快照，锁外做 WS 写，避免持有 stateMu 阻塞。
	conn := inst.nowTabWS()
	if conn == nil {
		return "", fmt.Errorf("当前tab连接未建立")
	}

	reqID := nextMsgID()
	message := fmt.Sprintf(`{
	   "id": %d,
	   "method": "Target.activateTarget",
	   "params": {
	       "targetId": "%s",
        	"flatten": true
	   }
	}`, reqID, inst.nowTabTargetID())
	err := conn.WriteMessage(websocket.TextMessage, []byte(message))
	if err != nil {
		log.Println("[Chrome]发送消息失败:", err)
		return "", fmt.Errorf("发送消息失败")
	}
	utils.Debugf("发送消息: %s", message)

	timeout := 6 * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop() // 重要：确保计时器被清理

	for {
		select {
		case msg, ok := <-cdpMsgQueue(reqID):
			if !ok {
				utils.Debug("消息队列已关闭")
				return "", fmt.Errorf("消息队列已关闭")
			}
			utils.Debug("收到的消息 -> ", msg.Content)
			if reqID == msg.ID {
				result, err := gt.Json2Map(msg.Content)
				if err != nil {
					utils.Debug("回复内容解析错误")
				} else {
					resultData, resultDataOK := result["result"]
					if resultDataOK {
						resultDataMap, hasMap := resultData.(map[string]any)
						if hasMap {
							if sessionIdData, sessionIdHas := resultDataMap["sessionId"]; sessionIdHas {
								session, sessionOK := sessionIdData.(string)
								if !sessionOK {
									return "", fmt.Errorf("sessionId 字段类型错误(%T)", sessionIdData)
								}
								return session, nil
							}
						}
					}
				}

				// activateTarget 的正常响应本来就没有 sessionId，返回原始内容由上层判断
				return msg.Content, nil
			}

		case <-timer.C:
			utils.Debug("6秒未收到消息")
			return "", fmt.Errorf("接收消息超时; 6秒未收到消息")
		}
	}
}
