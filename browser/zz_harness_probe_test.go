package browser

// 本文件是 browser 包 fake CDP 测试桩的原型验证（前缀 hpX）。
// 目的：证明无需真实 Chrome，也能通过 httptest + websocket 驱动 CDP 封装层。
// 后续 browser 测试可复用这里的模式；请勿删除。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

var hpXUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type hpXFakeCDP struct {
	srv    *httptest.Server
	wsBase string
}

func hpXStartFakeCDP(t *testing.T) *hpXFakeCDP {
	t.Helper()
	f := &hpXFakeCDP{}
	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"webSocketDebuggerUrl": f.wsBase + "/browser",
		})
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"id":                   "t1",
				"title":                "fake-tab",
				"webSocketDebuggerUrl": f.wsBase + "/devtools/page/t1",
			},
		})
	})
	echo := func(w http.ResponseWriter, r *http.Request) {
		c, err := hpXUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			for {
				_, msg, err := c.ReadMessage()
				if err != nil {
					return
				}
				var req struct {
					ID     int    `json:"id"`
					Method string `json:"method"`
				}
				_ = json.Unmarshal(msg, &req)
				resp := map[string]any{
					"id":        req.ID,
					"sessionId": "sess1",
					"result": map[string]any{
						"enabled":   true,
						"value":     "fake",
						"sessionId": "sess1",
					},
				}
				b, _ := json.Marshal(resp)
				if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
					return
				}
				if req.Method == "Page.navigate" {
					ev := map[string]any{
						"method":    "Page.loadEventFired",
						"sessionId": "sess1",
						"params":    map[string]any{},
					}
					eb, _ := json.Marshal(ev)
					_ = c.WriteMessage(websocket.TextMessage, eb)
				}
			}
		}()
	}
	mux.HandleFunc("/browser", echo)
	mux.HandleFunc("/devtools/page/", echo)
	srv := httptest.NewServer(mux)
	f.srv = srv
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse httptest url: %v", err)
	}
	f.wsBase = "ws://" + u.Host
	t.Cleanup(srv.Close)
	return f
}

func hpXPort(t *testing.T, f *hpXFakeCDP) int {
	t.Helper()
	u, err := url.Parse(f.srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("bad port %q: %v", u.Port(), err)
	}
	return port
}

// brXIDSeq 为本进程内测试提供单调递增的 NextID 起点。
var brXIDSeq int64

// brXUniqueIDBase 返回一个全新的 NextID 起点：不同用例不复用消息 ID，避免
// 上一用例超时后迟到的响应残留在分发层 pending 中、被下一用例同名 ID 取走。
func brXUniqueIDBase() int {
	return int(atomic.AddInt64(&brXIDSeq, 100000))
}

// hpXResetGlobals 保存并恢复 browser 包全局状态。
func hpXResetGlobals(t *testing.T) {
	t.Helper()
	oldInst := chromeInstance
	oldInit := isInitialized
	t.Cleanup(func() {
		if chromeInstance != nil && chromeInstance.BrowserWSConn != nil {
			_ = chromeInstance.BrowserWSConn.Close()
		}
		if chromeInstance != nil && chromeInstance.NowTabWSConn != nil {
			_ = chromeInstance.NowTabWSConn.Close()
		}
		chromeInstance = oldInst
		isInitialized = oldInit
		once = sync.Once{}
		for {
			select {
			case <-messageQueue:
			default:
				// 清空 messageQueue 的同时清空分发状态，避免上一用例的 pending
				// 响应被下一用例（NextID 重置后）误取。
				cdpResetDispatch()
				return
			}
		}
	})
}

func TestHpFakeBrowserWS(t *testing.T) {
	f := hpXStartFakeCDP(t)
	hpXResetGlobals(t)
	chromeInstance = &ChromeProcess{Port: hpXPort(t, f), NextID: brXUniqueIDBase()}
	isInitialized = true

	if ok := DefaultBrowserWS(); !ok {
		t.Fatalf("DefaultBrowserWS() = false, 期望 true")
	}
	if chromeInstance.BrowserWSConn == nil {
		t.Fatalf("BrowserWSConn 未建立")
	}

	content, err := CDPSystemInfoGetInfo()
	if err != nil {
		t.Fatalf("CDPSystemInfoGetInfo err = %v", err)
	}
	if strings.TrimSpace(content) == "" {
		t.Fatalf("CDPSystemInfoGetInfo 返回空内容")
	}
	if !strings.Contains(content, "result") {
		t.Fatalf("返回内容未包含 result: %q", content)
	}
}

func TestHpGetFirstTabWsAndAttach(t *testing.T) {
	f := hpXStartFakeCDP(t)
	hpXResetGlobals(t)
	chromeInstance = &ChromeProcess{
		Port:           hpXPort(t, f),
		NextID:         brXUniqueIDBase(),
		NowTabTargetId: "t1",
		NowTabWSUrl:    f.wsBase + "/devtools/page/t1",
	}
	isInitialized = true

	targetID, wsURL, err := GetFirstTabWs()
	if err != nil {
		t.Fatalf("GetFirstTabWs err = %v", err)
	}
	if targetID != "t1" {
		t.Fatalf("targetID = %q, 期望 t1", targetID)
	}
	if !strings.Contains(wsURL, "/devtools/page/t1") {
		t.Fatalf("wsURL = %q", wsURL)
	}

	conn, err := ConnTab()
	if err != nil {
		t.Fatalf("ConnTab err = %v", err)
	}
	chromeInstance.NowTabWSConn = conn

	sess, err := attachToTarget()
	if err != nil {
		t.Fatalf("attachToTarget err = %v", err)
	}
	if sess != "sess1" {
		t.Fatalf("session = %q, 期望 sess1", sess)
	}
}

func TestHpAttachTimeoutWhenServerSilent(t *testing.T) {
	// 不可达端口：验证错误路径不挂死、不 panic（注意不要触发 log.Fatal）。
	hpXResetGlobals(t)
	chromeInstance = &ChromeProcess{Port: 1, NextID: brXUniqueIDBase(), NowTabTargetId: "t1"}

	start := time.Now()
	if _, _, err := GetFirstTabWs(); err == nil {
		t.Fatalf("不可达端口期望报错")
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Fatalf("错误路径耗时过长: %v", d)
	}
}
