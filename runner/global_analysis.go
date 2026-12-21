package runner

import (
	"ChromeBot/global"
	"ChromeBot/utils"
	"fmt"
	"net"
	"regexp"
	"strings"
)

func globalAnalysisScript(input string) string {
	lines := strings.Split(input, "\n")
	processedLines := make([]string, len(lines))
	for i, line := range lines {
		trimmedLine := strings.TrimLeft(line, " \t")
		if trimmedLine == "" || !strings.HasPrefix(trimmedLine, "@") {
			utils.Debug("没 @ 不需要处理 -> ", line)
			processedLines[i] = line
			continue
		}

		// 匹配
		fmt.Println("@的语法句 : ", line)
		if err := globalAnalysis(line); err != nil {
			// globalAnalysis 内部已打印可读错误；这里记录下来，便于后续扩展（不退出进程）。
			utils.Debug("global指令处理失败: ", err)
		}

		// 将第一个@替换为#
		line = strings.Replace(line, "@", "#", 1)

		processedLines[i] = line
	}

	// 步骤3：还原换行结构
	result := strings.Join(processedLines, "\n")
	return result
}

func globalAnalysisLine(line string) string {
	trimmedLine := strings.TrimLeft(line, " \t")
	if trimmedLine == "" || !strings.HasPrefix(trimmedLine, "@") {
		utils.Debug("没 @ 不需要处理 -> ", line)
		return line
	}
	fmt.Println("[Wrong]REPL模式下不支持@语法")
	line = strings.Replace(line, "@", "#", 1)
	return line
}

// globalAnalysis 解析并执行一行 @global 指令。
// 所有参数错误/未知指令都打印可读错误并返回 error，不再 os.Exit(0)，
// 从而保证脚本剩余部分（以及 REPL）可以继续执行。
func globalAnalysis(line string) error {

	if strings.Contains(line, "//") {
		line = strings.SplitN(line, "//", 2)[0]
	}

	if strings.Contains(line, "#") {
		line = strings.SplitN(line, "#", 2)[0]
	}

	re := regexp.MustCompile(`\s*=\s*`) // 去掉 = 两边的空格
	normalized := re.ReplaceAllString(line, "=")
	lineList := strings.Fields(normalized)
	fmt.Println("lineList len = ", len(lineList), " v = ", lineList)
	if len(lineList) == 0 {
		return nil
	}

	command := lineList[0]
	command = strings.ReplaceAll(command, "@", "")
	globalCommand := global.Command(command)
	if has := global.HasGlobalSupport(globalCommand); !has {
		err := fmt.Errorf("未知global指令%s, 请参考文档。", command)
		fmt.Printf("[Err]%v\n", err)
		return err
	}

	fmt.Println("arg = ", lineList[1:])

	switch globalCommand {

	case global.Cron:
		if len(lineList) < 2 {
			err := fmt.Errorf("@cron缺少参数，正确语法：@cron \"*/5 * * * * *\"")
			fmt.Printf("[Err]%v\n", err)
			return err
		}
		if global.IsRegisterCron {
			fmt.Println("[Wrong]已设置过@cron,只能设置一次。")
		}
		arg := strings.Join(lineList[1:], " ")
		global.RegisterCron(arg)

	case global.ConfJson, global.ConfYaml, global.ConfINI:
		argMap, err := parseConfDirectiveArgs(globalCommand, lineList[1:])
		if err != nil {
			fmt.Printf("[Err]%v\n", err)
			return err
		}

		path, pathOK := argMap["path"]
		if !pathOK || path == "" {
			err := fmt.Errorf("@%s缺少参数path，正确语法：@%s path=\"\" as=conf", globalCommand, globalCommand)
			fmt.Printf("[Err]%v\n", err)
			return err
		}

		as, asOK := argMap["as"]
		if !asOK || as == "" {
			err := fmt.Errorf("@%s缺少参数as，正确语法：@%s path=\"\" as=conf", globalCommand, globalCommand)
			fmt.Printf("[Err]%v\n", err)
			return err
		}

		var readErr error
		switch globalCommand {
		case global.ConfJson:
			readErr = global.ReadJsonToConf(path, as)
		case global.ConfYaml:
			readErr = global.ReadYamlToConf(path, as)
		case global.ConfINI:
			readErr = global.ReadINIToConf(path, as)
		}
		if readErr != nil {
			err := fmt.Errorf("@%s: %w", globalCommand, readErr)
			fmt.Printf("[Err]%v\n", err)
			return err
		}

	case global.ChromeCheck:
		global.ChromeCheckImplement()

	case global.NetworkCheck:
		if len(lineList) < 2 {
			err := fmt.Errorf(`@network_check缺少参数,参考语法 @network_check "254.254.254.254"`)
			fmt.Printf("[Wrong]%v\n", err)
			return err
		}
		arg := strings.Trim(lineList[1], `"'`)

		if !IsDomainOrIP(arg) {
			err := fmt.Errorf(`@network_check参数应该是ip或域名,参考语法 @network_check "254.254.254.254"`)
			fmt.Printf("[Wrong]%v\n", err)
			return err
		}

		global.NetworkCheckImplement(arg)

	}

	return nil
}

// parseConfDirectiveArgs 解析 @conf_json/@conf_yaml/@conf_ini 的 key=value 参数。
// 缺少 "=" 或键为空时返回可读错误，避免数组越界 panic。
func parseConfDirectiveArgs(command global.Command, args []string) (map[string]string, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("@%s缺少参数，正确语法：@%s path=\"\" as=conf", command, command)
	}
	argMap := make(map[string]string, len(args))
	for _, argItem := range args {
		argItemList := strings.SplitN(argItem, "=", 2)
		if len(argItemList) < 2 || strings.TrimSpace(argItemList[0]) == "" {
			return nil, fmt.Errorf("@%s参数格式错误：%q，应为 key=value（例如 path=\"conf.json\" as=conf）", command, argItem)
		}
		argMap[strings.TrimSpace(argItemList[0])] = strings.Trim(strings.TrimSpace(argItemList[1]), `"'`)
	}
	return argMap, nil
}

func IsDomainOrIP(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}

	// 移除协议前缀
	if strings.Contains(s, "://") {
		s = s[strings.Index(s, "://")+3:]
	}

	// 移除端口
	if idx := strings.Index(s, ":"); idx != -1 {
		s = s[:idx]
	}

	// 移除路径
	if idx := strings.Index(s, "/"); idx != -1 {
		s = s[:idx]
	}

	// 移除首尾空格和点
	s = strings.TrimSpace(s)
	s = strings.Trim(s, ".")

	if s == "" || len(s) > 253 {
		return false
	}

	// 必须包含点
	if !strings.Contains(s, ".") {
		return false
	}

	// 简单检查：不包含空格，有合理结构
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return false
	}

	// 最后一个部分至少2个字符
	if len(parts[len(parts)-1]) < 2 {
		return false
	}

	return true
}
