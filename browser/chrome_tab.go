package browser

import (
	"ChromeBot/internal/host"
	"ChromeBot/utils"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/gorilla/websocket"
	gt "github.com/mangenotwork/gathertool"
)

func getAllTabData() (map[string]string, error) {
	res := make(map[string]string)
	inst, _ := getChromeState()
	if inst == nil {
		return res, fmt.Errorf("浏览器未初始化")
	}
	tabUrl := fmt.Sprintf("http://127.0.0.1:%d/json/list", inst.Port)
	utils.Debug("tabUrl = ", tabUrl)

	var e2r gt.Err2Retry = true
	ctx, err := gt.Get(tabUrl, gt.RetryTimes(5), e2r, gt.ReqTimeOutMs(5000))
	if err != nil {
		log.Println(err)
		return res, err
	}
	utils.Debug("json/list = ", ctx.RespBodyString())

	dataArr := make([]map[string]interface{}, 0)
	err = json.Unmarshal([]byte(ctx.RespBodyString()), &dataArr)
	if err != nil {
		return res, err
	}

	log.Println("[Chrome]table List: ")
	for _, v := range dataArr {

		url, urlOK := v["url"].(string)
		if !urlOK {
			// 字段缺失/类型异常时跳过该条目，而不是 panic
			log.Printf("[Chrome] tab 条目缺少 url 字段, 已跳过: %v", v)
			continue
		}
		if url == "chrome://omnibox-popup.top-chrome/" {
			// 跳过 Omnibox Popup
			continue
		}

		tabType, typeOK := v["type"].(string)
		if !typeOK {
			log.Printf("[Chrome] tab 条目缺少 type 字段, 已跳过: %v", v)
			continue
		}

		if tabType == "page" {
			id, idOK := v["id"].(string)
			title, titleOK := v["title"].(string)
			if !idOK || !titleOK {
				log.Printf("[Chrome] tab 条目缺少 id/title 字段, 已跳过: %v", v)
				continue
			}
			res[id] = title
			log.Printf("id : %s  title: %s", id, title)
		}
	}

	return res, nil
}

// GetAllTab 查看所有的页签
func GetAllTab() (map[string]string, error) {
	if !DefaultNowTab(false) {
		return map[string]string{}, nil
	}
	return getAllTabData()
}

func CheckTab() {
	tabData, err := getAllTabData()
	if err != nil {
		fmt.Println("[Chrome] 获取所有tab出现错误, err : ", err)
		return
	}
	fmt.Println("tabData = ", tabData)
	if _, ok := tabData[chromeInstance.NowTabTargetId]; !ok {
		host.ErrorTipBox("当前浏览器操作Tab已丢失，请检查！")
	} else {
		fmt.Println("存在tabid = ", chromeInstance.NowTabTargetId)
	}
}

// NewTab 新建标签页
func NewTab() (string, error) {
R:

	if !DefaultNowTab(false) {
		return "", nil
	}

	reqID := nextMsgID()
	message := fmt.Sprintf(`{
	   "id": %d,
	   "method": "Target.createTarget",
	   "params": {
	       "url": "chrome://newtab/"
	   }
	}`, reqID)
	err := chromeInstance.NowTabWSConn.WriteMessage(websocket.TextMessage, []byte(message))
	if err != nil {
		log.Println("发送消息失败:", err)
		chromeInstance.NowTabWSConn = nil
		goto R
		//return "", fmt.Errorf("发送消息失败")
	}
	utils.Debugf("发送消息: %s", message)

	timeout := 6 * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop() // 重要：确保计时器被清理

	for {
		select {
		case respMsg, ok := <-cdpMsgQueue(reqID):
			if !ok {
				log.Println("消息队列已关闭")
				return "", fmt.Errorf("消息队列已关闭")
			}
			utils.Debug("收到的消息 -> ", respMsg.Content)
			if reqID == respMsg.ID {
				result, err := gt.Json2Map(respMsg.Content)
				if err != nil {
					log.Println("回复内容解析错误")
				} else {
					utils.Debug("Target.createTarget 回复消息 : ", result)

					resultData, resultDataOK := result["result"]
					if resultDataOK {
						resultDataMap, hasMap := resultData.(map[string]any)
						if hasMap {
							if targetIdData, targetIdHas := resultDataMap["targetId"]; targetIdHas {
								targetId, targetIdOK := targetIdData.(string)
								if !targetIdOK {
									return "", fmt.Errorf("Target.createTarget 返回的 targetId 类型错误(%T)", targetIdData)
								}
								SelectTab(targetId)
								return targetId, nil
							}
						}
					}
					return "", fmt.Errorf("开启新标签页失败,未找到targetId")
				}

				return respMsg.Content, nil
			}

		case <-timer.C:
			log.Println("6秒未收到消息")
			return "", fmt.Errorf("接收消息超时; 6秒未收到消息")
		}
	}
}

// SelectTab 切换Tab
func SelectTab(targetId string) {

	if !DefaultNowTab(false) {
		return
	}

	inst, _ := getChromeState()
	if inst == nil {
		return
	}

	log.Println("[Chrome]切换Tab targetId = ", targetId)

	tabUrl := fmt.Sprintf("http://127.0.0.1:%d/json/list", inst.Port)
	utils.Debug("tabUrl = ", tabUrl)

	var e2r gt.Err2Retry = true
	ctx, err := gt.Get(tabUrl, gt.RetryTimes(5), e2r, gt.ReqTimeOutMs(5000))
	if err != nil {
		log.Println(err)
		return
	}
	utils.Debug("json/list = ", ctx.RespBodyString())
	log.Println("json/list = ", ctx.RespBodyString())

	dataArr := make([]map[string]interface{}, 0)
	err = json.Unmarshal([]byte(ctx.RespBodyString()), &dataArr)
	if err != nil {
		return
	}

	has := false

	for _, v := range dataArr {
		id, idOK := v["id"].(string)
		if !idOK || targetId != id {
			continue
		}
		wsUrl, wsOK := v["webSocketDebuggerUrl"].(string)
		tabTitle, titleOK := v["title"].(string)
		if !wsOK || !titleOK {
			fmt.Printf("[Chrome] 目标tab字段异常(webSocketDebuggerUrl/title), 无法切换: %v\n", v)
			continue
		}

		has = true
		inst.NowTabTargetId = targetId
		inst.NowTabWSUrl = wsUrl
		inst.NowTab = tabTitle

		// go func() { ConnTabDone <- struct{}{} }()

		// 默认第一个Tab,并连接Chrome DevTools WebSocket
		wsConn, err := ConnTab()
		if err != nil {
			fmt.Println("[Chrome] 默认连接第一个Tab出现错误, err : ", err)
			continue
		}
		inst.NowTabWSConn = wsConn

		session, err := GetSession()
		if err != nil {
			fmt.Println("[Chrome] 连接Tab的session出现错误, err : ", err)
			continue
		}
		log.Println("获取到 session = ", session)
		inst.NowTabSession = session

		// 启动页面监听
		err = PageEnable()
		if err != nil {
			log.Println("页面加载失败: ", err)
		}

	}

	if !has {
		fmt.Println("[Chrome]未匹配到targetId = ", targetId)
	}
}

// NowTabInfo 当前标签页的信息
func NowTabInfo() {
	if !DefaultNowTab(false) {
		return
	}
	fmt.Println("[Chrome] tab id : ", chromeInstance.NowTabTargetId)
	fmt.Println("[Chrome] tab title : ", chromeInstance.NowTab)
	fmt.Println("[Chrome] tab session : ", chromeInstance.NowTabSession)
}

// NowTabClose 关闭当前标签页
func NowTabClose() {
	if !DefaultNowTab(false) {
		return
	}

	tabList, _ := GetAllTab()
	utils.Debug("tabList len = ", len(tabList))
	if len(tabList) <= 1 {
		log.Println("[Chrome]当前页签小于等于1个，不允许被关闭")
		return
	}

	inst, _ := getChromeState()
	if inst == nil {
		return
	}

	reqID := nextMsgID()
	message := fmt.Sprintf(`{
	   "id": %d,
	   "method": "Target.closeTarget",
	   "params": {
	      "targetId": "%s"
	   }
	}`, reqID, inst.NowTabTargetId)
	err := inst.NowTabWSConn.WriteMessage(websocket.TextMessage, []byte(message))
	if err != nil {
		log.Println("发送消息失败:", err)
		return
	}
	utils.Debugf("发送消息: %s", message)

	timeout := 6 * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop() // 重要：确保计时器被清理

	for {
		select {
		case msg, ok := <-cdpMsgQueue(reqID):
			if !ok {
				log.Println("消息队列已关闭")
				return
			}
			utils.Debug("收到的消息 -> ", msg.Content)
			if reqID == msg.ID {
				result, err := gt.Json2Map(msg.Content)
				if err != nil {
					log.Println("回复内容解析错误")
				} else {
					utils.Debug("Target.closeTarget 回复消息 : ", result)

					resultData, resultDataOK := result["result"]
					if resultDataOK {
						resultDataMap, hasMap := resultData.(map[string]any)
						if hasMap {
							if closeOK, isBool := resultDataMap["success"].(bool); isBool && closeOK {

								log.Println("Target.closeTarget 关闭成功, 切换tab")
								// 注意：SelectTab 会改写 NowTabTargetId，不能在遍历中边比较边切换，
								// 否则会把刚切过去的 tab 又切回当前 tab。
								closedTargetId := inst.NowTabTargetId
								nextTargetId := ""
								for tableItemKey := range tabList {
									if tableItemKey != closedTargetId {
										nextTargetId = tableItemKey
										break
									}
								}
								if nextTargetId != "" {
									SelectTab(nextTargetId)
								}

							}
						}
					}

					return
				}

				return
			}

		case <-timer.C:
			log.Println("6秒未收到消息")
			return
		}
	}
}
