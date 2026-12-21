package runner

import (
	"ChromeBot/dsl/builtins"
	"ChromeBot/dsl/interpreter"
	"ChromeBot/dsl/lexer"
	"ChromeBot/dsl/parser"
	"ChromeBot/global"
	"ChromeBot/utils"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"
)

func runScript(source string) {

	source = utils.RemoveNewlinesInBackticks(source)
	source = utils.ProcessCommandLine(source)
	source = utils.EscapeQuotesInBackticks(source)
	source = globalAnalysisScript(source)

	builtins.ChromeWait = 2

	// 词法分析
	l := lexer.New(source)

	// 语法分析
	p := parser.New(l)
	program := p.ParseProgram()

	errs := p.CleanErrors()
	if len(errs) > 0 {
		fmt.Println("解析错误:")
		for _, err := range errs {
			fmt.Println("  " + err)
		}
		return
	}

	// 创建解释器
	interp := interpreter.NewInterpreter()

	// 注册内置函数
	builtins.RegisterBuiltins(interp)

	// 执行程序

	if global.IsRegisterCron {
		fmt.Println("开启了定时任务 ", global.CronPerformance.Arg, " -> ", global.CronToChinese(global.CronPerformance.Arg))

		c := cron.New(
			cron.WithSeconds(),
			cron.WithParser(cron.NewParser(
				cron.Second|cron.Minute|cron.Hour|cron.Dom|cron.Month|cron.Dow,
			)),
		)

		taskID, err := c.AddFunc(global.CronPerformance.Arg, func() {

			nextTime := "未知"
			if entries := c.Entries(); len(entries) > 0 {
				nextTime = entries[0].Next.In(time.Local).Format(time.DateTime)
			}
			currentTime := time.Now().Format(time.DateTime)
			fmt.Printf("[Cron] 定时任务执行脚本; 当前时间：%s | 任务下次执行时间：%s \n", currentTime, nextTime)

			// 每次触发都使用独立的解释器，避免多个触发并发共享同一 interp 造成数据竞争。
			interp := interpreter.NewInterpreter()
			builtins.RegisterBuiltins(interp)

			result, err := interp.Interpret(program)
			if err != nil {
				fmt.Printf("执行错误: %v\n", err)
				return
			}

			if result != nil {
				fmt.Printf("程序返回值: %v\n", result)
			}
		})
		if err != nil {
			fmt.Printf("添加任务失败：%v\n", err)
			return
		}
		fmt.Printf("添加任务成功，ID：%d\n", taskID)

		// 注册退出信号：Ctrl+C / SIGTERM 后可优雅停止 cron 并正常返回。
		signal.Notify(utils.SigChan, syscall.SIGINT, syscall.SIGTERM)
		defer signal.Stop(utils.SigChan)

		// 启动cron
		c.Start()
		fmt.Println("[Cron] 定时任务已启动，按 Ctrl+C 或 Ctrl+Z 退出程序。")

		// 等待退出信号，而不是永久阻塞（原 select{} 会吞掉整个进程/测试）。
		sig := <-utils.SigChan
		if sig != nil {
			fmt.Printf("\n接收到信号: %v，正在停止定时任务...\n", sig)
		}

		stopCtx := c.Stop()
		select {
		case <-stopCtx.Done():
			fmt.Println("[Cron] 定时任务已停止")
		case <-time.After(5 * time.Second):
			fmt.Println("[Cron] 等待任务结束超时，已停止调度")
		}

	} else {
		result, err := interp.Interpret(program)
		if err != nil {
			fmt.Printf("执行错误: %v\n", err)
			return
		}

		if result != nil {
			fmt.Printf("程序返回值: %v\n", result)
		}

	}

}
