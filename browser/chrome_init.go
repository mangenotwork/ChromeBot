package browser

import (
	"ChromeBot/internal/host"
	"ChromeBot/utils"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	gt "github.com/mangenotwork/gathertool"
)

// onceMu 串行化 once 的 Do/重置（mu 保护单例状态，两者不可嵌套）。
var onceMu sync.Mutex

// 初始化流程的可注入 seam：默认行为不变，测试可替换以脱离真实 Chrome/WMI/进程。
var (
	// findChromeFunc 查找 Chrome 可执行文件（默认 FindChrome）。
	findChromeFunc = FindChrome
	// startChromeProcessFunc 启动 Chrome 进程（默认 startChromeProcess）。
	startChromeProcessFunc = startChromeProcess
)

// runInitOnce 串行执行初始化逻辑；f 返回 false 表示初始化失败，此时重置 once
// 以便上层（如 DefaultNowTab 的重试循环）可以真正重试。
func runInitOnce(f func() bool) {
	onceMu.Lock()
	ran := false
	success := true
	once.Do(func() {
		ran = true
		success = f()
	})
	onceMu.Unlock()

	if ran && !success {
		resetOnce()
	}
}

// resetOnce 重置 once，允许后续重新初始化。
func resetOnce() {
	onceMu.Lock()
	defer onceMu.Unlock()
	once = sync.Once{}
}

// ChromeInit 初始化Chrome单例
// 失败时不再退出进程：打印错误、保持 isInitialized=false 并返回，由上层得到
// DefaultNowTab/DefaultBrowserWS 的 false。
func ChromeInit(windowSize, proxy, userPath, device string, isNew bool) {

	inst, initialized := getChromeState()
	if initialized && inst != nil {
		isRun, _ := isProcessRunning(inst.PID)
		if isRun {
			utils.Debugf("Chrome已初始化 | 端口：%d | PID：%d ", inst.Port, inst.PID)
			fmt.Println("[Chrome]已初始化")
			return
		}
		// 进程已退出：清空单例并重置 once，允许重新初始化
		resetChromeState()
		resetOnce()
	}

	runInitOnce(func() bool {
		return chromeInitOnce(windowSize, proxy, userPath, device, isNew)
	})
}

// chromeInitOnce 实际的初始化流程；任一步失败都只标记未初始化并返回 false。
func chromeInitOnce(windowSize, proxy, userPath, device string, isNew bool) bool {

	port := getAvailablePort() // 自定义函数：获取可用端口
	if port == 0 {
		fmt.Println("本机未获取到可用端口, Chrome 初始化终止")
		resetChromeState()
		return false
	}

	chromePath, err := findChromeFunc()
	if err != nil {
		fmt.Printf("本机未找到Chrome浏览器，请安装后再执行: %v \n", err)
		resetChromeState()
		return false
	}

	utils.Debug("chromePath = ", chromePath)

	// 获取可执行文件的完整路径
	wd, _ := os.Getwd()

	// userPath 与 isNew 用时在时，优先使用 userPath
	if userPath == "" && isNew {
		fmt.Println("新建chrome隔离环境")
		n, _ := countDirectSubDirs(fmt.Sprintf("%s\\profiles\\", wd), false)
		userPath = fmt.Sprintf("%s\\profiles\\%d", wd, n)
	} else if userPath == "" && !isNew {
		userPath = fmt.Sprintf("%s\\profiles\\default", wd) // 默认
		if HasLocalRecord(userPath) {
			fmt.Printf("当前谷歌浏览器工作目录：%s 已经在运行，是否新创建一个工作目录 \n", userPath)
			isRun, _ := host.SystemConfirmBox("确认操作", fmt.Sprintf("当前谷歌浏览器工作目录：%s 已经在运行，是否新创建一个工作目录?", userPath))
			if isRun {
				n, _ := countDirectSubDirs(fmt.Sprintf("%s\\profiles\\", wd), false)
				userPath = fmt.Sprintf("%s\\profiles\\%d", wd, n)
			} else {
				fmt.Printf("当前谷歌浏览器工作目录:%s 正在被其他任务执行, 该脚本终止 \n", userPath)
				resetChromeState()
				return false
			}
		}
	}

	utils.Debug("userPath = ", userPath)
	fmt.Printf("当前谷歌浏览器工作目录：%s\n", userPath)

	// 启动Chrome进程
	pid, err := startChromeProcessFunc(chromePath, windowSize, proxy, userPath, device, port)
	if err != nil {
		fmt.Printf("启动Chrome进程失败, err = %s \n", err.Error())
		resetChromeState()
		return false
	}

	AddLocalRecord(userPath, pid)

	setChromeState(&ChromeProcess{
		WindowSize: windowSize,
		Proxy:      proxy,
		UserPath:   userPath,
		Port:       port,
		PID:        pid,
		NextID:     1, // 初始消息ID从1开始
		IsNew:      isNew,
		CloseState: false,
	}, true)

	utils.Debugf("Chrome始化成功 | 端口：%d | PID：%d ", port, pid)
	fmt.Printf("Chrome始化成功 | 端口：%d | PID：%d \n", port, pid)

	if utils.RunMode == "Script" { // 脚本模式下在启动进程后增加两秒，等待系统处理进程
		time.Sleep(2 * time.Second)
	}

	time.Sleep(1 * time.Second)
	return true
}

// DefaultBrowserWS 确保浏览器的 debugger WS 连接可用：已有连接直接复用，
// 没有时才新建（并发重建由 browserWSMu 串行化，旧连接会被关闭，避免泄漏）。
func DefaultBrowserWS() bool {
	inst, _ := getChromeState()
	if inst == nil {
		fmt.Println("[Chrome]未初始化浏览器进程,请执行chrome init命令进行初始化")
		return false
	}

	browserWSMu.Lock()
	defer browserWSMu.Unlock()

	// 复用已建立的连接：每个 CDP 封装函数都会调用本函数，重建会持续泄漏连接与读协程
	if existing := inst.browserWS(); existing != nil {
		return true
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/json/version", inst.Port)
	resp, err := http.Get(url)
	if err != nil {
		fmt.Println("获取浏览器debug url失败， err : ", err.Error())
		return false
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println("读取浏览器debug url失败， err : ", err.Error())
		return false
	}
	var result struct {
		BrowserWebSocketDebuggerUrl string `json:"webSocketDebuggerUrl"`
	}

	err = json.Unmarshal(body, &result)
	if err != nil {
		fmt.Println("解析浏览器debug url失败， err : ", err.Error())
		return false
	}
	if result.BrowserWebSocketDebuggerUrl == "" {
		fmt.Println("浏览器debug url为空，无法建立连接")
		return false
	}

	conn, err := ConnBrowserWS(result.BrowserWebSocketDebuggerUrl)
	if err != nil {
		fmt.Println("连接浏览器debug url失败， err : ", err.Error())
		return false
	}

	// 极端情况下（实例被并发替换）若已有别的连接，先关闭旧的再覆盖
	if old := inst.browserWS(); old != nil && old != conn {
		_ = old.Close()
	}
	inst.WebSocketDebuggerUrl = result.BrowserWebSocketDebuggerUrl
	inst.setBrowserWS(conn)

	return true
}

func ConnBrowserWS(wsUrl string) (*websocket.Conn, error) {
	if wsUrl == "" {
		return nil, fmt.Errorf("url is null")
	}
	// 使用Dialer建立连接
	utils.Debug("建立连接: ", wsUrl)
	conn, _, err := websocket.DefaultDialer.Dial(wsUrl, nil)
	if err != nil {
		// 不终止进程：把错误交给上层重试/提示
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	// 启动一个goroutine来接收服务器消息
	inst, _ := getChromeState()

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
			// case <-ConnTabDone:
			// 	fmt.Println("[Chrome] ws 连接收到结束....")

			// 	if chromeInstance.CloseState {
			// 		_ = conn.Close()
			// 		return
			// 	}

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
						if inst == nil {
							fmt.Println("[Chrome]浏览器已释放, 连接读协程退出")
							return
						}
						log.Println("控制谷歌似乎断开了 p = ", inst.Port, " ,err = ", err)
						// 清理失效连接，下一次 DefaultBrowserWS 才能重建而不是复用死连接
						browserWSMu.Lock()
						if inst.browserWS() == conn {
							inst.setBrowserWS(nil)
						}
						browserWSMu.Unlock()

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
