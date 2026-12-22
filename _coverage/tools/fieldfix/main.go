// Command fieldfix 把 browser 包内 ChromeProcess 可变字段的直接读写替换为
// chrome_process_state.go 中的访问器（一次性迁移工具，保留 UTF-8 与行尾）。
//
// 用法（在仓库根目录运行）：
//
//	go run ./_coverage/tools/fieldfix            # dry-run，打印统计
//	go run ./_coverage/tools/fieldfix -apply     # 实际写回
//
// 只处理 browser 目录下的 *.go；跳过 chrome_device.go（未改动）与
// chrome_process_state.go（访问器定义本身）。注释块/行注释内的内容不处理。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type fieldInfo struct{ getter, setter string }

var fields = map[string]fieldInfo{
	"BrowserWSConn":  {"browserWS", "setBrowserWS"},
	"NowTabWSConn":   {"nowTabWS", "setNowTabWS"},
	"NowTabSession":  {"nowTabSession", "setNowTabSession"},
	"NowTabTargetId": {"nowTabTargetID", "setNowTabTargetID"},
	"NowTab":         {"nowTab", "setNowTab"},
	"CloseState":     {"closeState", "setCloseState"},
}

var fieldAlt = "BrowserWSConn|NowTabWSConn|NowTabSession|NowTabTargetId|NowTab|CloseState"

var (
	reAssign = regexp.MustCompile(`^(\s*)([A-Za-z_][A-Za-z0-9_]*)\.(` + fieldAlt + `)\s*=\s*(.+)$`)
	reRead   = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\.(` + fieldAlt + `)\b`)
)

var skipFiles = map[string]bool{
	"chrome_device.go":        true,
	"chrome_process_state.go": true,
}

func main() {
	apply := flag.Bool("apply", false, "write changes")
	dir := flag.String("dir", "browser", "browser package directory")
	flag.Parse()

	entries, err := os.ReadDir(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read dir %s: %v\n", *dir, err)
		os.Exit(1)
	}

	changedFiles := 0
	totalAssign, totalRead, skippedWrites := 0, 0, 0
	perFile := map[string][2]int{}

	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || skipFiles[name] {
			continue
		}
		path := filepath.Join(*dir, name)
		src, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read %s: %v\n", path, err)
			os.Exit(1)
		}
		out, a, r, sk := rewrite(string(src))
		if out != string(src) {
			changedFiles++
			perFile[name] = [2]int{a, r}
			totalAssign += a
			totalRead += r
			if *apply {
				if err := os.WriteFile(path, []byte(out), 0644); err != nil {
					fmt.Fprintf(os.Stderr, "write %s: %v\n", path, err)
					os.Exit(1)
				}
			}
		}
		skippedWrites += sk
	}

	names := make([]string, 0, len(perFile))
	for n := range perFile {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Printf("%-40s assign=%-4d read=%-4d\n", n, perFile[n][0], perFile[n][1])
	}
	fmt.Printf("files=%d assign=%d read=%d skippedWrites=%d apply=%v\n",
		changedFiles, totalAssign, totalRead, skippedWrites, *apply)
}

// rewrite 逐行替换字段选择器。注释块 / 行注释内的内容不处理。
func rewrite(src string) (string, int, int, int) {
	lines := strings.Split(src, "\n")
	inBlock := false
	assignN, readN, skippedWrites := 0, 0, 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if inBlock {
			if strings.Contains(line, "*/") {
				inBlock = false
			}
			continue
		}
		if idx := strings.Index(line, "/*"); idx >= 0 {
			// 单行块注释或块注释起始：整行跳过，避免误改注释内容
			if !strings.Contains(line[idx:], "*/") {
				inBlock = true
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.Contains(line, "//") {
			// 含行注释（含 URL 中的 //）的行整体跳过：已知字段读写行都不含 //
			continue
		}

		// 1) 赋值：receiver.Field = rhs -> receiver.setField(rhs)
		if m := reAssign.FindStringSubmatch(line); m != nil {
			info, ok := fields[m[3]]
			if !ok {
				skippedWrites++
				continue
			}
			line = m[1] + m[2] + "." + info.setter + "(" + m[4] + ")"
			assignN++
		}

		// 2) 读取：receiver.Field -> receiver.getter()
		line = reRead.ReplaceAllStringFunc(line, func(sel string) string {
			m := reRead.FindStringSubmatch(sel)
			info, ok := fields[m[2]]
			if !ok {
				return sel
			}
			readN++
			return m[1] + "." + info.getter + "()"
		})

		lines[i] = line
	}

	return strings.Join(lines, "\n"), assignN, readN, skippedWrites
}
