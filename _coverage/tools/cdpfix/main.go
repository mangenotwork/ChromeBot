// 临时一次性工具：把 browser/cdp_*.go 中
//   chromeInstance.NextID++ / reqID := chromeInstance.NextID  ->  reqID := nextMsgID()
//   case respMsg|msg, ok := <-messageQueue:                    ->  <-cdpMsgQueue(reqID)
// 保留 UTF-8 与原有行尾（CRLF/LF）。用法：go run _coverage/tools/cdpfix/main.go
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	incRe   = regexp.MustCompile(`^(\s*)chromeInstance\.NextID\+\+\s*\r?$`)
	reqIDRe = regexp.MustCompile(`^\s*reqID := chromeInstance\.NextID\s*\r?$`)
	caseRe  = regexp.MustCompile(`^(\s*)case (respMsg|msg), ok := <-messageQueue:(\s*\r?)$`)
	fnRe    = regexp.MustCompile(`^func `)
)

func main() {
	files, err := filepath.Glob("browser/cdp_*.go")
	if err != nil || len(files) == 0 {
		fmt.Println("no cdp files:", err)
		os.Exit(1)
	}
	sort.Strings(files)

	totalPairs, totalCases := 0, 0
	var problems []string

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Println("read err:", path, err)
			os.Exit(1)
		}
		lines := strings.Split(string(raw), "\n")

		out := make([]string, 0, len(lines))
		changed := false
		for i := 0; i < len(lines); i++ {
			line := lines[i]

			// 1) NextID 分配 -> nextMsgID()（吞掉紧随其后的 reqID 声明行）
			if m := incRe.FindStringSubmatch(line); m != nil && i+1 < len(lines) && reqIDRe.MatchString(lines[i+1]) {
				next := lines[i+1]
				cr := ""
				if strings.HasSuffix(next, "\r") {
					cr = "\r"
				}
				out = append(out, m[1]+"reqID := nextMsgID()"+cr)
				i++
				totalPairs++
				changed = true
				continue
			}

			// 2) messageQueue 读取 -> cdpMsgQueue(reqID)
			if m := caseRe.FindStringSubmatch(line); m != nil {
				out = append(out, m[1]+"case "+m[2]+", ok := <-cdpMsgQueue(reqID):"+m[3])
				totalCases++
				changed = true
				continue
			}

			out = append(out, line)
		}

		content := strings.Join(out, "\n")

		// 校验：每个被替换的 case 都必须在其所在函数内、使用前声明了 reqID
		if strings.Contains(content, "<-messageQueue:") {
			problems = append(problems, path+": 仍有未替换的 messageQueue 读取")
		}
		checkScope(path, out, &problems)

		if changed {
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				fmt.Println("write err:", path, err)
				os.Exit(1)
			}
		}

		// 剩余的 chromeInstance.NextID 引用（本工具未处理，需要人工确认）
		for idx, l := range out {
			if strings.Contains(l, "chromeInstance.NextID") && !strings.Contains(l, "//") {
				problems = append(problems, fmt.Sprintf("%s:%d 剩余 NextID 引用: %s", path, idx+1, strings.TrimSpace(l)))
			}
		}
	}

	fmt.Printf("files=%d pairs=%d cases=%d\n", len(files), totalPairs, totalCases)
	if len(problems) > 0 {
		fmt.Println("PROBLEMS:")
		for _, p := range problems {
			fmt.Println(" -", p)
		}
		os.Exit(2)
	}
	fmt.Println("OK")
}

// checkScope 粗略校验：case 行之前、最近的 func 行之后必须出现 reqID 声明。
func checkScope(path string, lines []string, problems *[]string) {
	for i, line := range lines {
		if !caseRe.MatchString(line) {
			continue
		}
		if !strings.Contains(line, "cdpMsgQueue(reqID)") {
			continue
		}
		saw := false
		for j := i - 1; j >= 0; j-- {
			if strings.Contains(lines[j], "reqID :=") || strings.Contains(lines[j], "reqID =") {
				saw = true
				break
			}
			if fnRe.MatchString(lines[j]) {
				break
			}
		}
		if !saw {
			*problems = append(*problems, fmt.Sprintf("%s:%d case 使用 reqID 但作用域内未见声明", path, i+1))
		}
	}
}
