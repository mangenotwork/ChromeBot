package host

// ui.go 提供可注入的对话框抽象。
//
// 目的：
//  1. 生产环境默认使用 Win32 模态弹窗（原有行为不变）；
//  2. 测试/嵌入方可通过 SetDialogUI 注入 fake，覆盖所有弹窗调用路径；
//  3. 设置环境变量 CHROMEBOT_HEADLESS=1 时自动使用 headless 实现（不弹窗、立即返回默认值），
//     便于 CI/无桌面环境自动化运行。
//
// 注意：Win32 实现仍然只能在有桌面的 Windows 会话中真正显示窗口；headless/ fake 实现
// 让上层逻辑（browser/builtins）可以脱离真实窗口被测试。

import (
	"fmt"
	"os"
	"sync"
)

// DialogUI 抽象所有阻塞式系统对话框。
type DialogUI interface {
	// Confirm 确认框：true=是，false=否。
	Confirm(title, message string) (bool, error)
	// Exit 终止确认框（默认实现里“是”会触发进程退出/终止信号）。
	Exit() error
	// MessageBox 通用消息框，返回按钮 ID。
	MessageBox(title, message string, flags uint) (int, error)
	// Tip 单按钮提示框。
	Tip(title, message string, icon uint) (bool, error)
	// ShowCustom 自定义多按钮窗口，返回按钮 key（0=关闭）。
	ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error)
}

// win32DialogUI 默认实现：转发到原有 Win32 代码。
type win32DialogUI struct{}

func (win32DialogUI) Confirm(title, message string) (bool, error) {
	return confirmBoxWin32(title, message)
}
func (win32DialogUI) Exit() error { return exitBoxWin32() }
func (win32DialogUI) MessageBox(title, message string, flags uint) (int, error) {
	return messageBoxWin32(title, message, flags)
}
func (win32DialogUI) Tip(title, message string, icon uint) (bool, error) {
	return tipBoxWin32(title, message, icon)
}
func (win32DialogUI) ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error) {
	return showCustomDialogWin32(title, message, buttons, window, height)
}

// headlessDialogUI 无界面实现：不阻塞，返回安全的默认值。
type headlessDialogUI struct{}

func (headlessDialogUI) Confirm(title, message string) (bool, error) {
	fmt.Printf("[Headless] 确认框默认否: %s | %s\n", title, message)
	return false, nil
}
func (headlessDialogUI) Exit() error {
	fmt.Println("[Headless] 忽略终止确认框")
	return nil
}
func (headlessDialogUI) MessageBox(title, message string, flags uint) (int, error) {
	fmt.Printf("[Headless] 消息框默认确定: %s | %s\n", title, message)
	return IDOK, nil
}
func (headlessDialogUI) Tip(title, message string, icon uint) (bool, error) {
	fmt.Printf("[Headless] 提示框: %s | %s\n", title, message)
	return true, nil
}
func (headlessDialogUI) ShowCustom(title, message string, buttons map[int]string, window, height int32) (int, error) {
	fmt.Printf("[Headless] 自定义对话框默认关闭: %s | %s\n", title, message)
	return 0, nil
}

var (
	dialogUIMu sync.RWMutex
	dialogUI   DialogUI = win32DialogUI{}
)

// CurrentDialogUI 返回当前使用的对话框实现；CHROMEBOT_HEADLESS=1 时强制 headless。
func CurrentDialogUI() DialogUI {
	if os.Getenv("CHROMEBOT_HEADLESS") == "1" {
		return headlessDialogUI{}
	}
	dialogUIMu.RLock()
	defer dialogUIMu.RUnlock()
	return dialogUI
}

// SetDialogUI 替换全局对话框实现，返回恢复原实现的函数（便于测试 defer 恢复）。
func SetDialogUI(next DialogUI) (restore func()) {
	dialogUIMu.Lock()
	prev := dialogUI
	if next == nil {
		dialogUI = win32DialogUI{}
	} else {
		dialogUI = next
	}
	dialogUIMu.Unlock()
	return func() {
		dialogUIMu.Lock()
		dialogUI = prev
		dialogUIMu.Unlock()
	}
}

// IsHeadless 报告当前是否处于 headless 模式（供调用方决定是否提示）。
func IsHeadless() bool {
	return os.Getenv("CHROMEBOT_HEADLESS") == "1"
}
