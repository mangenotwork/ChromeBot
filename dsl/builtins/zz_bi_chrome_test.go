package builtins

import (
	"ChromeBot/dsl/interpreter"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func biXChromeFunc(t *testing.T, interp *interpreter.Interpreter) interpreter.Function {
	t.Helper()
	fn, ok := interp.Global().GetFunc("chrome")
	if !ok {
		t.Fatal("chrome 未注册")
	}
	return fn
}

func biXCallChrome(t *testing.T, fn interpreter.Function, args ...string) (interpreter.Value, error) {
	t.Helper()
	vals := make([]interpreter.Value, 0, len(args))
	for _, a := range args {
		vals = append(vals, a)
	}
	return fn(vals)
}

func TestBiXHasChromeSupport(t *testing.T) {
	for cmd := range chromeSupport {
		if !hasChromeSupport(cmd) {
			t.Fatalf("hasChromeSupport(%q)=false", cmd)
		}
	}
	for _, cmd := range []string{"", "unknown", "Init", "DOM"} {
		if hasChromeSupport(cmd) {
			t.Fatalf("hasChromeSupport(%q)=true want false", cmd)
		}
	}
}

func TestBiXProcessArgs(t *testing.T) {
	interp := biXNewInterp(t)
	interp.Global().SetFunc("biXFnUpper", func(args []interpreter.Value) (interpreter.Value, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("biXFnUpper 需要1个参数")
		}
		return strings.ToUpper(fmt.Sprintf("%v", args[0])), nil
	})
	interp.Global().SetFunc("biXFnErr", func(args []interpreter.Value) (interpreter.Value, error) {
		return nil, fmt.Errorf("biXFnErr 故意失败")
	})
	interp.Global().SetFunc("biXFnInt", func(args []interpreter.Value) (interpreter.Value, error) {
		return "5", nil
	})

	if got := processArgs(interp, nil); len(got) != 0 {
		t.Fatalf("processArgs(nil)=%v", got)
	}
	// 普通参数原样保留
	if got := processArgs(interp, []string{"a=1", "b=2"}); len(got) != 2 || got[0] != "a=1" {
		t.Fatalf("processArgs 普通参数=%v", got)
	}

	// click=函数(args) -> 结果拼接
	got := processArgs(interp, []string{"click=biXFnUpper", "(", "abc", ")"})
	if len(got) != 1 || got[0] != "click=ABC" {
		t.Fatalf("processArgs 函数调用=%v", got)
	}
	// 括号内引用变量
	interp.Global().SetVar("biXFunArg", "hello")
	got = processArgs(interp, []string{"click=biXFnUpper", "(", "biXFunArg", ")"})
	if len(got) != 1 || got[0] != "click=HELLO" {
		t.Fatalf("processArgs 变量参数=%v", got)
	}
	// 返回非字符串
	got = processArgs(interp, []string{"click=biXFnInt", "(", ")"})
	if len(got) != 1 || got[0] != "click=5" {
		t.Fatalf("processArgs 非字符串返回=%v", got)
	}
	// 函数返回 error：打印后返回部分结果（nil）
	got = processArgs(interp, []string{"click=biXFnErr", "(", "a", ")"})
	if len(got) != 0 {
		t.Fatalf("processArgs 函数报错=%v", got)
	}
	// 未知 chrome 命令（带 '='，避免实现中的死循环分支） -> 返回 nil
	got = processArgs(interp, []string{"biXUnknownCmd=biXFnUpper", "(", "a", ")"})
	if got != nil {
		t.Fatalf("processArgs 未知命令=%v", got)
	}

	// 左括号开头：保留原样
	got = processArgs(interp, []string{"(", "x", ")"})
	if len(got) != 3 || got[0] != "(" || got[2] != ")" {
		t.Fatalf("processArgs 行首左括号=%v", got)
	}
	// 缺少右括号：保留前一个元素与 "("
	got = processArgs(interp, []string{"click=biXFnUpper", "(", "abc"})
	if len(got) != 3 || got[0] != "click=biXFnUpper" || got[1] != "(" || got[2] != "abc" {
		t.Fatalf("processArgs 缺右括号=%v", got)
	}

	// 未注册函数：打印错误并跳过该参数，不能对 nil fn 调用导致 panic。
	if got := processArgs(interp, []string{"click=biXNoSuchFunc", "(", "a", ")"}); len(got) != 0 {
		t.Fatalf("processArgs 未知函数应跳过参数，实际=%v", got)
	}
	// 左括号前 token 不含 '='：必须推进下标、按原样保留，不能死循环。
	got = processArgs(interp, []string{"click", "(", "a", ")"})
	if len(got) != 4 || got[0] != "click" || got[1] != "(" || got[2] != "a" || got[3] != ")" {
		t.Fatalf("processArgs 左括号前无 '='=%v", got)
	}
}

func TestBiXRunCDPGuards(t *testing.T) {
	interp := biXNewInterp(t)
	// 解析失败直接返回
	runCDP(interp, "SystemInfo.getInfo", "{bad", "")
	runCDP(interp, "No.Such.CDP", "{}", "")
	runCDP(interp, "No.Such.CDP", "null", "")
	runCDPFN(interp, "NoSuchFn", "{bad", "")
	runCDPFN(interp, "NoSuchFn", "{}", "")

	// 所有带“参数缺失则 break”保护的 CDP 分支：传空 params 不会真正调用浏览器
	cdpGuarded := []string{
		"SystemInfo.getFeatureState",
		"Browser.resetPermissions",
		"Browser.getWindowForTarget",
		"Browser.setWindowBounds",
		"Browser.setContentsSize",
		"Target.createTarget",
		"Target.activateTarget",
		"Target.attachToTarget",
		"Target.closeTarget",
		"Target.detachFromTarget",
		"Target.disposeBrowserContext",
		"Target.getTargetInfo",
		"DOMStorage.clear",
		"DOMStorage.getDOMStorageItems",
		"DOMStorage.removeDOMStorageItem",
		"DOMStorage.setDOMStorageItem",
	}
	for _, cdp := range cdpGuarded {
		runCDP(interp, cdp, "{}", "")
	}
	cdpfnGuarded := []string{
		"CDPBrowserSetContentsSize",
		"NewTab",
		"PageComparisonAtTime",
		"ClearLocalStorage",
		"ClearSessionStorage",
	}
	for _, cdpfn := range cdpfnGuarded {
		runCDPFN(interp, cdpfn, "{}", "")
	}
}

func TestBiXChromeCommand(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXChromeFunc(t, interp)

	if _, err := fn(nil); err == nil {
		t.Fatal("chrome 无参数应返回错误")
	}
	if _, err := biXCallChrome(t, fn, "biXUnknownCmd=1"); err == nil {
		t.Fatal("chrome 未知命令应返回错误")
	}
	if _, err := biXCallChrome(t, fn, "biXUnknownCmd"); err == nil {
		t.Fatal("chrome 无等号未知命令应返回错误")
	}

	// 仅修饰参数（不会触发任何浏览器操作）
	if _, err := biXCallChrome(t, fn, "size=900*600", "proxy=http://127.0.0.1:1", "userpath=C:/tmp/cbx",
		"device=iphone", "new", "xpath=foo", "params={}", "wait=abc", "to=biXChromeTo", "as=biXChromeAs"); err != nil {
		t.Fatalf("chrome 修饰参数 err=%v", err)
	}
	// 单独的 cdp/cdpfn 未知目标（runCDP/runCDPFN 安全分支）
	if _, err := biXCallChrome(t, fn, "cdp=No.Such.CDP"); err != nil {
		t.Fatalf("chrome cdp 未知 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdp=SystemInfo.getFeatureState", "params={}"); err != nil {
		t.Fatalf("chrome cdp 参数缺失 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdp=Browser.resetPermissions", "params={}"); err != nil {
		t.Fatalf("chrome cdp 参数缺失2 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdp=Browser.setWindowBounds", "params={}"); err != nil {
		t.Fatalf("chrome cdp 参数缺失3 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdpfn=NoSuchFn"); err != nil {
		t.Fatalf("chrome cdpfn 未知 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdpfn=CDPBrowserSetContentsSize", "params={}"); err != nil {
		t.Fatalf("chrome cdpfn 参数缺失 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdpfn=NewTab", "params={}"); err != nil {
		t.Fatalf("chrome cdpfn NewTab 参数缺失 err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "cdpfn=ClearSessionStorage", "params={}"); err != nil {
		t.Fatalf("chrome cdpfn ClearSessionStorage 参数缺失 err=%v", err)
	}

	// 未初始化 Chrome 时 close 只打印（不阻塞）
	if _, err := biXCallChrome(t, fn, "close"); err != nil {
		t.Fatalf("chrome close err=%v", err)
	}

	// input / click / scrollxpath 的校验分支不会触发浏览器操作
	if _, err := biXCallChrome(t, fn, "input=abc"); err != nil {
		t.Fatalf("chrome input 缺 xpath err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "input=abc", "xpath=((("); err != nil {
		t.Fatalf("chrome input 非法 xpath err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "click=((("); err != nil {
		t.Fatalf("chrome click 非法 xpath err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "scrollxpath=((("); err != nil {
		t.Fatalf("chrome scrollxpath 非法 xpath err=%v", err)
	}
	if _, err := biXCallChrome(t, fn, "pause=0"); err != nil {
		t.Fatalf("chrome pause=0 err=%v", err)
	}

	// 未初始化时 html / save 走 GetHtml 的“未初始化返回空”分支（不会连接 Chrome）
	if _, err := biXCallChrome(t, fn, "html=biXChromeHtml"); err != nil {
		t.Fatalf("chrome html err=%v", err)
	}
	if v, ok := interp.Global().GetVar("biXChromeHtml"); !ok || v != "" {
		t.Fatalf("chrome html 变量=%v ok=%v", v, ok)
	}
	savePath := filepath.Join(t.TempDir(), "page.html")
	if _, err := biXCallChrome(t, fn, "save="+savePath); err != nil {
		t.Fatalf("chrome save err=%v", err)
	}
	if _, err := os.Stat(savePath); err != nil {
		t.Fatalf("chrome save 未生成文件: %v", err)
	}

	// 参数非字符串 -> panic（实现未校验）
	biXExpectPanic(t, "chrome 非字符串参数", func() {
		_, _ = fn([]interpreter.Value{int64(1)})
	})
}

func TestBiXChromeFnPureHTML(t *testing.T) {
	html := `<html><body><button id="b">首页</button></body></html>`

	if v, err := chromeShowDemoTree([]interpreter.Value{html}); err != nil {
		t.Fatalf("ShowDemoTree err=%v", err)
	} else if ts, ok := v.(int64); !ok || ts <= 0 {
		t.Fatalf("ShowDemoTree 返回=%T %v", v, v)
	}
	if _, err := chromeShowDemoTree(nil); err == nil {
		t.Fatal("ShowDemoTree 缺参数应返回错误")
	}
	if _, err := chromeShowDemoTree([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("ShowDemoTree 类型错误应返回错误")
	}

	// 已修复：browser.MatchContentPrintDOM 递归时会返回子节点匹配结果，
	// 因此 MatchDemoContent 能找到嵌套文本并返回其（text 节点）xpath。
	if v, err := chromeMatchDemoContent([]interpreter.Value{html, "首页"}); err != nil {
		t.Fatalf("MatchDemoContent err=%v", err)
	} else if s := v.(string); s == "" || !strings.Contains(s, "button") {
		t.Fatalf("MatchDemoContent 预期非空且包含 button 的 xpath，实际=%q", s)
	}
	if _, err := chromeMatchDemoContent(nil); err == nil {
		t.Fatal("MatchDemoContent 缺参数应返回错误")
	}
	if _, err := chromeMatchDemoContent([]interpreter.Value{int64(1), "首页"}); err == nil {
		t.Fatal("MatchDemoContent html 类型错误应返回错误")
	}
	if _, err := chromeMatchDemoContent([]interpreter.Value{html, int64(1)}); err == nil {
		t.Fatal("MatchDemoContent text 类型错误应返回错误")
	}

	if v, err := chromeMatchDemoContentOP([]interpreter.Value{html, "首页"}); err != nil {
		t.Fatalf("MatchDemoContentOP err=%v", err)
	} else if s := v.(string); s == "" || !strings.Contains(s, "button") || strings.Contains(s, "text()") {
		t.Fatalf("MatchDemoContentOP=%q", s)
	}
	if _, err := chromeMatchDemoContentOP(nil); err == nil {
		t.Fatal("MatchDemoContentOP 缺参数应返回错误")
	}
	if _, err := chromeMatchDemoContentOP([]interpreter.Value{html, int64(1)}); err == nil {
		t.Fatal("MatchDemoContentOP 类型错误应返回错误")
	}

	// 非法 HTML 不 panic，返回空
	if v, err := chromeMatchDemoContent([]interpreter.Value{"<html>", "x"}); err != nil {
		t.Fatalf("MatchDemoContent 非法 html err=%v", err)
	} else if v.(string) != "" {
		t.Fatalf("MatchDemoContent 非法 html=%q", v)
	}
}

func TestBiXChromeFnPointHTML(t *testing.T) {
	html := `<div id="a">hi</div><span class="c">x</span>`

	if v, err := chromeHTMLGetPoint([]interpreter.Value{html, "div", "id", "a"}); err != nil {
		t.Fatalf("HTMLGetPoint err=%v", err)
	} else if list := v.([]interpreter.Value); len(list) != 1 || list[0] != `<div id="a">hi</div>` {
		t.Fatalf("HTMLGetPoint=%v", list)
	}
	if v, err := chromeHTMLGetPointID([]interpreter.Value{html, "div", "a"}); err != nil {
		t.Fatalf("HTMLGetPointID err=%v", err)
	} else if list := v.([]interpreter.Value); len(list) != 1 || list[0] != `<div id="a">hi</div>` {
		t.Fatalf("HTMLGetPointID=%v", list)
	}
	if v, err := chromeHTMLGetPointClass([]interpreter.Value{html, "span", "c"}); err != nil {
		t.Fatalf("HTMLGetPointClass err=%v", err)
	} else if list := v.([]interpreter.Value); len(list) != 1 || list[0] != `<span class="c">x</span>` {
		t.Fatalf("HTMLGetPointClass=%v", list)
	}
	if v, err := chromeHTMLGetPoint([]interpreter.Value{html, "div", "id", "no-such"}); err != nil {
		t.Fatalf("HTMLGetPoint 无匹配 err=%v", err)
	} else if list := v.([]interpreter.Value); len(list) != 0 {
		t.Fatalf("HTMLGetPoint 无匹配=%v", list)
	}

	// 参数校验
	if _, err := chromeHTMLGetPoint(nil); err == nil {
		t.Fatal("HTMLGetPoint 缺参数应返回错误")
	}
	if _, err := chromeHTMLGetPoint([]interpreter.Value{int64(1), "div", "id", "a"}); err == nil {
		t.Fatal("HTMLGetPoint html 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPoint([]interpreter.Value{html, int64(1), "id", "a"}); err == nil {
		t.Fatal("HTMLGetPoint label 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPoint([]interpreter.Value{html, "div", int64(1), "a"}); err == nil {
		t.Fatal("HTMLGetPoint attr 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPoint([]interpreter.Value{html, "div", "id", int64(1)}); err == nil {
		t.Fatal("HTMLGetPoint val 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointID(nil); err == nil {
		t.Fatal("HTMLGetPointID 缺参数应返回错误")
	}
	if _, err := chromeHTMLGetPointID([]interpreter.Value{int64(1), "div", "a"}); err == nil {
		t.Fatal("HTMLGetPointID html 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointID([]interpreter.Value{html, int64(1), "a"}); err == nil {
		t.Fatal("HTMLGetPointID label 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointID([]interpreter.Value{html, "div", int64(1)}); err == nil {
		t.Fatal("HTMLGetPointID val 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointClass(nil); err == nil {
		t.Fatal("HTMLGetPointClass 缺参数应返回错误")
	}
	if _, err := chromeHTMLGetPointClass([]interpreter.Value{int64(1), "div", "a"}); err == nil {
		t.Fatal("HTMLGetPointClass html 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointClass([]interpreter.Value{html, int64(1), "a"}); err == nil {
		t.Fatal("HTMLGetPointClass label 类型错误应返回错误")
	}
	if _, err := chromeHTMLGetPointClass([]interpreter.Value{html, "div", int64(1)}); err == nil {
		t.Fatal("HTMLGetPointClass val 类型错误应返回错误")
	}
}

func TestBiXChromeFnNowTabParamGuards(t *testing.T) {
	// NowTab* 成功路径依赖真实 Chrome；这里只测参数校验（不会调用 browser.GetHtml）
	if _, err := chromeNowTabMatchDemoContentOP(nil); err == nil {
		t.Fatal("NowTabMatchDemoContentOP 缺参数应返回错误")
	}
	if _, err := chromeNowTabMatchDemoContentOP([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("NowTabMatchDemoContentOP 类型错误应返回错误")
	}
	if _, err := chromeNowTabMatchDemoContentOP([]interpreter.Value{"x", "y"}); err == nil {
		t.Fatal("NowTabMatchDemoContentOP 参数过多应返回错误")
	}

	if _, err := chromeNowTabGetPointHTML(nil); err == nil {
		t.Fatal("NowTabGetPointHTML 缺参数应返回错误")
	}
	if _, err := chromeNowTabGetPointHTML([]interpreter.Value{"div", "id"}); err == nil {
		t.Fatal("NowTabGetPointHTML 参数不足应返回错误")
	}
	if _, err := chromeNowTabGetPointHTML([]interpreter.Value{int64(1), "id", "a"}); err == nil {
		t.Fatal("NowTabGetPointHTML label 类型错误应返回错误")
	}
	if _, err := chromeNowTabGetPointHTML([]interpreter.Value{"div", int64(1), "a"}); err == nil {
		t.Fatal("NowTabGetPointHTML attr 类型错误应返回错误")
	}
	if _, err := chromeNowTabGetPointHTML([]interpreter.Value{"div", "id", int64(1)}); err == nil {
		t.Fatal("NowTabGetPointHTML val 类型错误应返回错误")
	}

	if _, err := chromeNowTabGetPointIDHTML(nil); err == nil {
		t.Fatal("NowTabGetPointIDHTML 缺参数应返回错误")
	}
	if _, err := chromeNowTabGetPointIDHTML([]interpreter.Value{"div"}); err == nil {
		t.Fatal("NowTabGetPointIDHTML 参数不足应返回错误")
	}
	if _, err := chromeNowTabGetPointIDHTML([]interpreter.Value{int64(1), "a"}); err == nil {
		t.Fatal("NowTabGetPointIDHTML label 类型错误应返回错误")
	}
	if _, err := chromeNowTabGetPointIDHTML([]interpreter.Value{"div", int64(1)}); err == nil {
		t.Fatal("NowTabGetPointIDHTML val 类型错误应返回错误")
	}

	if _, err := chromeNowTabGetPointClassHTML(nil); err == nil {
		t.Fatal("NowTabGetPointClassHTML 缺参数应返回错误")
	}
	if _, err := chromeNowTabGetPointClassHTML([]interpreter.Value{"div"}); err == nil {
		t.Fatal("NowTabGetPointClassHTML 参数不足应返回错误")
	}
	if _, err := chromeNowTabGetPointClassHTML([]interpreter.Value{int64(1), "a"}); err == nil {
		t.Fatal("NowTabGetPointClassHTML label 类型错误应返回错误")
	}
	if _, err := chromeNowTabGetPointClassHTML([]interpreter.Value{"div", int64(1)}); err == nil {
		t.Fatal("NowTabGetPointClassHTML val 类型错误应返回错误")
	}
}

func TestBiXChromeHtmlToTableExcel(t *testing.T) {
	html := `<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>`
	path := filepath.Join(t.TempDir(), "table.xlsx")
	if v, err := chromeHtmlToTableSaveExcel([]interpreter.Value{html, path, "T"}); err != nil || v != nil {
		t.Fatalf("HtmlToTableSaveExcel: got=%v err=%v", v, err)
	}
	rows := biXExcelReadList(t, path, "T")
	if len(rows) != 2 || len(rows[0]) != 2 || rows[0][0] != "a" || rows[1][1] != "d" {
		t.Fatalf("HtmlToTableSaveExcel 内容=%v", rows)
	}

	if _, err := chromeHtmlToTableSaveExcel([]interpreter.Value{"<html>no table</html>", path}); err == nil {
		t.Fatal("HtmlToTableSaveExcel 无 table 应返回错误")
	}
	if _, err := chromeHtmlToTableSaveExcel(nil); err == nil {
		t.Fatal("HtmlToTableSaveExcel 缺参数应返回错误")
	}
	if _, err := chromeHtmlToTableSaveExcel([]interpreter.Value{int64(1), path}); err == nil {
		t.Fatal("HtmlToTableSaveExcel html 类型错误应返回错误")
	}
	if _, err := chromeHtmlToTableSaveExcel([]interpreter.Value{html, int64(1)}); err == nil {
		t.Fatal("HtmlToTableSaveExcel path 类型错误应返回错误")
	}
	if _, err := chromeHtmlToTableSaveExcel([]interpreter.Value{html, path, int64(1)}); err == nil {
		t.Fatal("HtmlToTableSaveExcel sheetName 类型错误应返回错误")
	}
}

func TestBiXChromeOpGuards(t *testing.T) {
	// 未初始化 Chrome 时，各浏览器操作入口都会先在 browser.DefaultNowTab 处返回（不会连接
	// 或启动 Chrome），借此覆盖 chrome.go 的操作分发分支。
	interp := biXNewInterp(t)
	fn := biXChromeFunc(t, interp)
	varName := "biXChromeOpRes"

	cases := []struct {
		name string
		args []string
	}{
		{"tab list", []string{"tab=list"}},
		{"tab new", []string{"tab=new"}},
		{"tab now", []string{"tab=now"}},
		{"tab close", []string{"tab=close"}},
		{"tab 指定id", []string{"tab=biXTabId"}},
		{"req + as", []string{"req=biXReqUrl", "as=" + varName}},
		{"click 合法xpath", []string{"click=//*[@id=\"b\"]"}},
		{"check + as", []string{"check=//*[@id=\"b\"]", "as=" + varName}},
		{"check 非法xpath", []string{"check=((("}},
		{"input 合法xpath", []string{"input=hello", "xpath=//input"}},
		{"scroll", []string{"scroll=100"}},
		{"scrollpixel", []string{"scrollpixel=2000,500"}},
		{"scrollxpath", []string{"scrollxpath=//div"}},
		{"screenshot", []string{"screenshot=" + filepath.Join(t.TempDir(), "shot.png")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := biXCallChrome(t, fn, tc.args...); err != nil {
				t.Fatalf("chrome %s err=%v", tc.args, err)
			}
		})
	}

	// scrollpixel 参数不是两段时会索引越界 panic（实现未校验），recover 记录。
	biXExpectPanic(t, "chrome scrollpixel 参数错误", func() {
		_, _ = biXCallChrome(t, fn, "scrollpixel=1")
	})
}

func TestBiXSystemParamGuards(t *testing.T) {
	// 仅覆盖到 host 弹窗调用之前的参数校验；有效参数会弹出模态框，禁止调用。
	if _, err := sysConfirmBox(nil); err == nil {
		t.Fatal("sysConfirmBox 缺参数应返回错误")
	}
	if _, err := sysConfirmBox([]interpreter.Value{"title"}); err == nil {
		t.Fatal("sysConfirmBox 参数不足应返回错误")
	}
	if _, err := sysConfirmBox([]interpreter.Value{int64(1), "msg"}); err == nil {
		t.Fatal("sysConfirmBox title 类型错误应返回错误")
	}
	if _, err := sysConfirmBox([]interpreter.Value{"title", int64(1)}); err == nil {
		t.Fatal("sysConfirmBox msg 类型错误应返回错误")
	}

	if _, err := sysDialogBox(nil); err == nil {
		t.Fatal("sysDialogBox 缺参数应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", interpreter.DictType{}, int64(0)}); err == nil {
		t.Fatal("sysDialogBox 参数不足应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{int64(1), "m", interpreter.DictType{}, int64(0), int64(0)}); err == nil {
		t.Fatal("sysDialogBox title 类型错误应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{"t", int64(1), interpreter.DictType{}, int64(0), int64(0)}); err == nil {
		t.Fatal("sysDialogBox msg 类型错误应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", "not-dict", int64(0), int64(0)}); err == nil {
		t.Fatal("sysDialogBox buttons 类型错误应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", interpreter.DictType{}, "0", int64(0)}); err == nil {
		t.Fatal("sysDialogBox window 类型错误应返回错误")
	}
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", interpreter.DictType{}, int64(0), "0"}); err == nil {
		t.Fatal("sysDialogBox height 类型错误应返回错误")
	}
	// buttons key 非 int64
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", interpreter.DictType{"bad": "x"}, int64(0), int64(0)}); err == nil {
		t.Fatal("sysDialogBox buttons key 类型错误应返回错误")
	}
	// buttons val 非 string
	if _, err := sysDialogBox([]interpreter.Value{"t", "m", interpreter.DictType{int64(1): int64(2)}, int64(0), int64(0)}); err == nil {
		t.Fatal("sysDialogBox buttons val 类型错误应返回错误")
	}

	tips := []struct {
		name string
		fn   interpreter.Function
	}{
		{"sysInfoTip", sysInfoTip},
		{"sysWarningTip", sysWarningTip},
		{"sysErrorTip", sysErrorTip},
		{"sysSuccessTip", sysSuccessTip},
	}
	for _, tc := range tips {
		if _, err := tc.fn(nil); err == nil {
			t.Fatalf("%s 缺参数应返回错误", tc.name)
		}
		if _, err := tc.fn([]interpreter.Value{int64(1)}); err == nil {
			t.Fatalf("%s 类型错误应返回错误", tc.name)
		}
		if _, err := tc.fn([]interpreter.Value{"a", "b"}); err == nil {
			t.Fatalf("%s 参数过多应返回错误", tc.name)
		}
	}

	// sysExitBox / sysBoxTest 无参数校验，直接弹出模态框/退出框，无法自动化，记录在 findings。
}
