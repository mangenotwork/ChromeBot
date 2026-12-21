package global

import (
	"ChromeBot/browser"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type Command string

var (
	Cron         Command = "cron"
	ConfJson     Command = "conf_json"
	ConfYaml     Command = "conf_yaml"
	ConfINI      Command = "conf_ini"
	ChromeCheck  Command = "chrome_check"
	NetworkCheck Command = "network_check"
)

var globalSupport = map[Command]bool{
	Cron:         true,
	ConfJson:     true,
	ConfYaml:     true,
	ConfINI:      true,
	ChromeCheck:  true,
	NetworkCheck: true,
}

func HasGlobalSupport(cmd Command) bool {
	_, ok := globalSupport[cmd]
	return ok
}

// ChromeCheckImplement 检查本机是否安装 Chrome 并打印结果。
// 失败时只打印可读错误并返回，不再退出进程，调用方（脚本/REPL）可继续执行。
func ChromeCheckImplement() {
	chromePath, err := browser.FindChrome()
	if err != nil {
		fmt.Printf("[Err]本机未找到Chrome浏览器，请前往安装 https://www.google.cn/chrome/：%v \n", err)
		return
	}
	fmt.Printf("[@chrome_check]本机已找到Chrome浏览器, 路径为：%s \n", chromePath)
}

// NetworkCheckImplement 对指定主机（或 host:port）做一次最小化的 TCP 连接探测。
// 参数为空时探测 127.0.0.1:80；不做外网扫描、不退出进程。
func NetworkCheckImplement(arg string) {
	addr := networkCheckAddr(arg)
	fmt.Printf("[@network_check]正在检查网络连接... %s \n", addr)

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		fmt.Printf("[Err]网络连接异常 %s：%v \n", addr, err)
		return
	}
	_ = conn.Close()
	fmt.Printf("[@network_check]网络连接正常 %s \n", addr)
}

// networkCheckAddr 把用户输入规范化为 net.Dial 可用的 host:port。
// 支持 host、host:port、带协议/路径的 URL 以及 IPv6 字面量；缺省端口为 80。
func networkCheckAddr(arg string) string {
	s := strings.TrimSpace(strings.Trim(arg, `"'`))
	if s == "" {
		return "127.0.0.1:80"
	}
	// 去掉协议前缀
	if idx := strings.Index(s, "://"); idx != -1 {
		s = s[idx+3:]
	}
	// 去掉路径/查询
	if idx := strings.IndexAny(s, "/?#"); idx != -1 {
		s = s[:idx]
	}

	// 纯 IP（含 IPv6 字面量）
	if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil {
		return net.JoinHostPort(ip.String(), "80")
	}

	host, port := s, "80"
	if h, p, err := net.SplitHostPort(s); err == nil {
		if _, convErr := strconv.Atoi(p); convErr == nil && h != "" {
			host, port = h, p
		}
	} else if strings.Count(s, ":") == 1 {
		// 形如 host:port 但端口非数字时仍按原样探测，让错误信息更直观
		if idx := strings.LastIndex(s, ":"); idx > 0 {
			if _, convErr := strconv.Atoi(s[idx+1:]); convErr == nil {
				host, port = s[:idx], s[idx+1:]
			}
		}
	}

	return net.JoinHostPort(host, port)
}
