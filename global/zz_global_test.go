package global

// 本文件为 ChromeBot 测试改造新增的白盒测试，前缀 glX。
// 测试期间不修改生产代码；全局状态一律在 t.Cleanup 中恢复。
// 说明：conf.go 的读取/解析函数已改为返回 error（不再 os.Exit(0)），
// 因此这里既覆盖成功路径，也覆盖文件不存在/语法错误的失败路径。

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"ChromeBot/dsl/interpreter"
)

// ---------------------------------------------------------------------------
// 测试辅助（全部带 glX 前缀，避免与同包其他测试文件符号冲突）
// ---------------------------------------------------------------------------

// glXSnapshotConst 记录并恢复全局常量表 interpreter.Const。
func glXSnapshotConst(t *testing.T) {
	t.Helper()
	snapshot := make(map[interface{}]interface{})
	interpreter.Const.Range(func(k, v interface{}) bool {
		snapshot[k] = v
		return true
	})
	t.Cleanup(func() {
		interpreter.Const = sync.Map{}
		for k, v := range snapshot {
			interpreter.Const.Store(k, v)
		}
	})
}

// glXCaptureStdout 捕获 fn 执行期间写到 os.Stdout 的内容。
func glXCaptureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败: %v", err)
	}
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })

	outCh := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		outCh <- string(b)
	}()

	fn()

	_ = w.Close()
	os.Stdout = old
	return <-outCh
}

// glXWriteTemp 在 t.TempDir 下写一个 UTF-8 文本文件，返回绝对路径。
func glXWriteTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入临时文件 %s 失败: %v", path, err)
	}
	return path
}

// glXConfOf 读取 as 对应的全局常量，要求存在。
func glXConfOf(t *testing.T, as string) interpreter.Value {
	t.Helper()
	v, ok := interpreter.Const.Load(as)
	if !ok {
		t.Fatalf("全局常量 %q 未被写入 interpreter.Const", as)
	}
	return v
}

// ---------------------------------------------------------------------------
// conf.go
// ---------------------------------------------------------------------------

func TestGlXConvertToDictType(t *testing.T) {
	tests := []struct {
		name string
		in   interface{}
		want interpreter.Value
	}{
		{
			name: "嵌套 Map 与数组",
			in: map[string]interface{}{
				"num": float64(1),
				"s":   "x",
				"l":   []interface{}{float64(1), "y", true},
				"m":   map[string]interface{}{"k": "v"},
			},
			want: interpreter.DictType{
				interpreter.Value("num"): float64(1),
				interpreter.Value("s"):   "x",
				interpreter.Value("l"): []interpreter.Value{
					float64(1), "y", true,
				},
				interpreter.Value("m"): interpreter.DictType{
					interpreter.Value("k"): "v",
				},
			},
		},
		{
			name: "基础类型透传",
			in:   []interface{}{"a", 1, int64(2), float64(3.5), false, nil},
			want: []interpreter.Value{"a", 1, int64(2), float64(3.5), false, nil},
		},
		{
			name: "空 Map",
			in:   map[string]interface{}{},
			want: interpreter.DictType{},
		},
		{
			name: "空数组",
			in:   []interface{}{},
			want: []interpreter.Value{},
		},
		{
			name: "标量字符串",
			in:   "\u4e2d\u6587",
			want: "\u4e2d\u6587",
		},
		{
			name: "nil",
			in:   nil,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertToDictType(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("convertToDictType(%#v) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}

	// default 兜底分支：未知类型原样返回。
	type glXUnknown struct{ A int }
	got := convertToDictType(glXUnknown{A: 7})
	if _, ok := got.(glXUnknown); !ok {
		t.Fatalf("未知类型应原样返回，got %#v (%T)", got, got)
	}
}

func TestGlXParseValue(t *testing.T) {
	tests := []struct {
		in   string
		want interface{}
	}{
		{"", ""},
		{"   ", ""},
		{"true", true},
		{" TRUE ", true},
		{"False", false},
		{"123", 123},
		{"-45", -45},
		{"0012", 12},
		{"3.14", 3.14},
		{"1e3", float64(1000)},
		{"0x10", "0x10"}, // Atoi/ParseFloat 都不接受十六进制
		{"abc", "abc"},
		{"  \u4e2d\u6587  ", "\u4e2d\u6587"},
	}
	for _, tt := range tests {
		got := parseValue(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("parseValue(%q) = %#v (%T), want %#v (%T)",
				tt.in, got, got, tt.want, tt.want)
		}
	}
}

func TestGlXReadJsonToConf(t *testing.T) {
	glXSnapshotConst(t)

	t.Run("嵌套数组中文", func(t *testing.T) {
		path := glXWriteTemp(t, "conf.json", `{
			"name": "\u4e2d\u6587",
			"nums": [1, 2, 3],
			"nested": {"ok": true, "rate": 1.5}
		}`)
		if err := ReadJsonToConf(path, "glXjson"); err != nil {
			t.Fatalf("ReadJsonToConf 失败: %v", err)
		}
		got := glXConfOf(t, "glXjson")
		want := interpreter.DictType{
			interpreter.Value("name"): "\u4e2d\u6587",
			interpreter.Value("nums"): []interpreter.Value{
				float64(1), float64(2), float64(3),
			},
			interpreter.Value("nested"): interpreter.DictType{
				interpreter.Value("ok"):   true,
				interpreter.Value("rate"): 1.5,
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("glXjson = %#v, want %#v", got, want)
		}
	})

	t.Run("空对象", func(t *testing.T) {
		path := glXWriteTemp(t, "empty.json", `{}`)
		if err := ReadJsonToConf(path, "glXjsonEmpty"); err != nil {
			t.Fatalf("ReadJsonToConf 失败: %v", err)
		}
		got := glXConfOf(t, "glXjsonEmpty")
		if !reflect.DeepEqual(got, interpreter.DictType{}) {
			t.Fatalf("空 JSON 应得到空字典，got %#v", got)
		}
	})

	t.Run("重复as只告警不覆盖", func(t *testing.T) {
		path1 := glXWriteTemp(t, "a.json", `{"v": 1}`)
		path2 := glXWriteTemp(t, "b.json", `{"v": 2}`)
		if err := ReadJsonToConf(path1, "glXjsonDup"); err != nil {
			t.Fatalf("ReadJsonToConf 失败: %v", err)
		}
		first := glXConfOf(t, "glXjsonDup")
		out := glXCaptureStdout(t, func() {
			if err := ReadJsonToConf(path2, "glXjsonDup"); err != nil {
				t.Fatalf("重复 as 不应返回错误: %v", err)
			}
		})
		if !strings.Contains(out, "\u5df2\u88ab\u5b9a\u4e49") && !strings.Contains(out, "Wring") {
			t.Fatalf("重复 as 应打印告警，实际输出: %q", out)
		}
		second := glXConfOf(t, "glXjsonDup")
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("重复 as 不应覆盖已有常量: first=%#v second=%#v", first, second)
		}
	})
}

func TestGlXReadYamlToConf(t *testing.T) {
	glXSnapshotConst(t)

	t.Run("嵌套数组中文", func(t *testing.T) {
		path := glXWriteTemp(t, "conf.yaml", `
name: "\u4e2d\u6587"
nums:
  - 1
  - 2
nested:
  ok: true
  rate: 1.5
`)
		if err := ReadYamlToConf(path, "glXyaml"); err != nil {
			t.Fatalf("ReadYamlToConf 失败: %v", err)
		}
		got := glXConfOf(t, "glXyaml")
		want := interpreter.DictType{
			interpreter.Value("name"): "\u4e2d\u6587",
			interpreter.Value("nums"): []interpreter.Value{1, 2},
			interpreter.Value("nested"): interpreter.DictType{
				interpreter.Value("ok"):   true,
				interpreter.Value("rate"): 1.5,
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("glXyaml = %#v, want %#v", got, want)
		}
	})

	t.Run("空文件", func(t *testing.T) {
		path := glXWriteTemp(t, "empty.yaml", "")
		if err := ReadYamlToConf(path, "glXyamlEmpty"); err != nil {
			t.Fatalf("ReadYamlToConf 失败: %v", err)
		}
		got := glXConfOf(t, "glXyamlEmpty")
		// yaml 解码得到带类型的 nil map，convertToDictType 走 map 分支返回空字典。
		if !reflect.DeepEqual(got, interpreter.DictType{}) {
			t.Fatalf("空 YAML 应得到空字典，got %#v", got)
		}
	})

	t.Run("重复as只告警不覆盖", func(t *testing.T) {
		path1 := glXWriteTemp(t, "a.yaml", "v: 1\n")
		path2 := glXWriteTemp(t, "b.yaml", "v: 2\n")
		if err := ReadYamlToConf(path1, "glXyamlDup"); err != nil {
			t.Fatalf("ReadYamlToConf 失败: %v", err)
		}
		first := glXConfOf(t, "glXyamlDup")
		out := glXCaptureStdout(t, func() {
			if err := ReadYamlToConf(path2, "glXyamlDup"); err != nil {
				t.Fatalf("重复 as 不应返回错误: %v", err)
			}
		})
		if !strings.Contains(out, "glXyamlDup") {
			t.Fatalf("重复 as 应打印告警（含 as），实际输出: %q", out)
		}
		second := glXConfOf(t, "glXyamlDup")
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("重复 as 不应覆盖已有常量: first=%#v second=%#v", first, second)
		}
	})
}

func TestGlXReadINIToConf(t *testing.T) {
	glXSnapshotConst(t)

	t.Run("全局段与分节", func(t *testing.T) {
		path := glXWriteTemp(t, "conf.ini", "\nname = ChromeBot\ndebug = true\ncount = 5\nratio = 1.5\ncn = \u4e2d\u6587\n\n[db]\nhost = 127.0.0.1\nport = 3306\n")
		if err := ReadINIToConf(path, "glXini"); err != nil {
			t.Fatalf("ReadINIToConf 失败: %v", err)
		}
		got := glXConfOf(t, "glXini")
		// 缺陷：ini 的 DEFAULT 段被当作普通 section，全局键会以 "DEFAULT.xxx"
		// 形式重复写入（见 findings）。这里按当前实现断言。
		want := interpreter.DictType{
			interpreter.Value("name"):          "ChromeBot",
			interpreter.Value("debug"):         true,
			interpreter.Value("count"):         5,
			interpreter.Value("ratio"):         1.5,
			interpreter.Value("cn"):            "\u4e2d\u6587",
			interpreter.Value("DEFAULT.name"):  "ChromeBot",
			interpreter.Value("DEFAULT.debug"): true,
			interpreter.Value("DEFAULT.count"): 5,
			interpreter.Value("DEFAULT.ratio"): 1.5,
			interpreter.Value("DEFAULT.cn"):    "\u4e2d\u6587",
			interpreter.Value("db.host"):       "127.0.0.1",
			interpreter.Value("db.port"):       3306,
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("glXini = %#v, want %#v", got, want)
		}
	})

	t.Run("重复as只告警不覆盖", func(t *testing.T) {
		path1 := glXWriteTemp(t, "a.ini", "v = 1\n")
		path2 := glXWriteTemp(t, "b.ini", "v = 2\n")
		if err := ReadINIToConf(path1, "glXiniDup"); err != nil {
			t.Fatalf("ReadINIToConf 失败: %v", err)
		}
		first := glXConfOf(t, "glXiniDup")
		_ = glXCaptureStdout(t, func() {
			if err := ReadINIToConf(path2, "glXiniDup"); err != nil {
				t.Fatalf("重复 as 不应返回错误: %v", err)
			}
		})
		second := glXConfOf(t, "glXiniDup")
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("重复 as 不应覆盖已有常量: first=%#v second=%#v", first, second)
		}
	})
}

func TestGlXReadConfErrors(t *testing.T) {
	glXSnapshotConst(t)

	t.Run("JSON文件不存在返回错误", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.json")
		err := ReadJsonToConf(missing, "glXErrJsonMissing")
		if err == nil {
			t.Fatalf("不存在的 JSON 文件应返回 error")
		}
		if !strings.Contains(err.Error(), "读取") {
			t.Fatalf("错误信息应包含读取失败说明，实际: %v", err)
		}
		if _, ok := interpreter.Const.Load("glXErrJsonMissing"); ok {
			t.Fatalf("读取失败不应写入全局常量")
		}
	})

	t.Run("JSON语法错误返回错误", func(t *testing.T) {
		path := glXWriteTemp(t, "bad.json", `{"name": }`)
		err := ReadJsonToConf(path, "glXErrJsonParse")
		if err == nil {
			t.Fatalf("非法 JSON 应返回 error")
		}
		if !strings.Contains(err.Error(), "解析JSON") {
			t.Fatalf("错误信息应包含解析JSON失败，实际: %v", err)
		}
	})

	t.Run("YAML文件不存在返回错误", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		if err := ReadYamlToConf(missing, "glXErrYamlMissing"); err == nil {
			t.Fatalf("不存在的 YAML 文件应返回 error")
		}
	})

	t.Run("YAML语法错误返回错误", func(t *testing.T) {
		path := glXWriteTemp(t, "bad.yaml", "a: [1, 2\n")
		err := ReadYamlToConf(path, "glXErrYamlParse")
		if err == nil {
			t.Fatalf("非法 YAML 应返回 error")
		}
		if !strings.Contains(err.Error(), "解析YAML") {
			t.Fatalf("错误信息应包含解析YAML失败，实际: %v", err)
		}
	})

	t.Run("INI文件不存在返回错误", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.ini")
		if err := ReadINIToConf(missing, "glXErrIniMissing"); err == nil {
			t.Fatalf("不存在的 INI 文件应返回 error")
		}
	})
}

// ---------------------------------------------------------------------------
// base.go
// ---------------------------------------------------------------------------

func TestGlXHasGlobalSupport(t *testing.T) {
	tests := []struct {
		cmd  Command
		want bool
	}{
		{Cron, true},
		{ConfJson, true},
		{ConfYaml, true},
		{ConfINI, true},
		{ChromeCheck, true},
		{NetworkCheck, true},
		{Command("unknown"), false},
		{Command(""), false},
		{Command("Cron"), false}, // 大小写敏感
	}
	for _, tt := range tests {
		if got := HasGlobalSupport(tt.cmd); got != tt.want {
			t.Fatalf("HasGlobalSupport(%q) = %v, want %v", tt.cmd, got, tt.want)
		}
	}
}

func TestGlXNetworkCheckImplement(t *testing.T) {
	// 真实的最小化 TCP 探测：127.0.0.1:80 通常未监听，应打印“异常”；
	// 若本机恰好监听 80，也可能打印“正常”。两种结果都代表探测真的执行了。
	out := glXCaptureStdout(t, func() {
		NetworkCheckImplement("127.0.0.1")
	})
	for _, want := range []string{"[@network_check]", "正在检查网络连接", "127.0.0.1:80"} {
		if !strings.Contains(out, want) {
			t.Fatalf("NetworkCheckImplement 输出缺少 %q，实际输出: %q", want, out)
		}
	}
	if !strings.Contains(out, "网络连接正常") && !strings.Contains(out, "网络连接异常") {
		t.Fatalf("NetworkCheckImplement 应给出明确探测结论，实际输出: %q", out)
	}

	// 空参数应探测默认地址 127.0.0.1:80，且不退出进程。
	outEmpty := glXCaptureStdout(t, func() {
		NetworkCheckImplement("")
	})
	if !strings.Contains(outEmpty, "127.0.0.1:80") {
		t.Fatalf("空参数应使用默认地址 127.0.0.1:80，实际输出: %q", outEmpty)
	}
}

func TestGlXNetworkCheckAddr(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "127.0.0.1:80"},
		{"127.0.0.1", "127.0.0.1:80"},
		{"127.0.0.1:8080", "127.0.0.1:8080"},
		{"example.com", "example.com:80"},
		{"example.com:443", "example.com:443"},
		{"https://example.com/path?x=1", "example.com:80"},
		{`"127.0.0.1"`, "127.0.0.1:80"},
		{"::1", "[::1]:80"},
		{"[::1]:8080", "[::1]:8080"},
	}
	for _, tt := range tests {
		if got := networkCheckAddr(tt.in); got != tt.want {
			t.Fatalf("networkCheckAddr(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// ChromeCheckImplement 会调用 browser.FindChrome()，后者在 Windows 上可能执行
// PowerShell/WMI 查询并长时间阻塞（无法自动化），因此这里不调用。
// 该函数失败时已改为只打印错误并返回，不再 os.Exit(0)。

// ---------------------------------------------------------------------------
// cron.go
// ---------------------------------------------------------------------------

func TestGlXParseStep(t *testing.T) {
	tests := []struct {
		in     string
		step   int
		wantOK bool
	}{
		{"*/5", 5, true},
		{"*/10", 10, true},
		{"*/1", 1, true},
		{"*/0", 0, true}, // 正则允许 0，无范围校验（缺陷）
		{"5/2", 2, true},
		{"0/1", 1, true},
		{"1-5/2", 2, true},
		{"*", 0, false},
		{"", 0, false},
		{"*/", 0, false},
		{"*/abc", 0, false},
		{"*/5 ", 0, false},
		{"-5", 0, false},
		{"1-5", 0, false},
		{"1-5/abc", 0, false},
		{"*/5/2", 0, false},
		{"*/" + strings.Repeat("9", 30), 0, false}, // 正则匹配但 Atoi 溢出
	}
	for _, tt := range tests {
		step, ok := parseStep(tt.in)
		if ok != tt.wantOK || (ok && step != tt.step) {
			t.Fatalf("parseStep(%q) = (%d, %v), want (%d, %v)",
				tt.in, step, ok, tt.step, tt.wantOK)
		}
	}
}

func TestGlXParseSingleValue(t *testing.T) {
	second := cronFields[0]
	day := cronFields[3]
	week := cronFields[5]

	tests := []struct {
		name    string
		in      string
		field   CronField
		want    string
		wantErr bool
	}{
		{"问号", "?", second, "", false},
		{"秒范围", "0-59", second, "0至59秒", false},
		{"日范围", "1-15", day, "1至15日", false},
		{"周范围", "1-5", week, "周一至周五", false},
		{"秒枚举", "0,15,30", second, "0秒、15秒、30秒", false},
		{"周枚举", "6,0", week, "周六、周日", false},
		{"秒单值", "5", second, "5秒", false},
		{"日单值", "15", day, "15日", false},
		{"周单值", "3", week, "周三", false},
		{"非法单词", "abc", second, "", true},
		{"步长不是单值", "*/5", second, "", true},
		{"空串", "", second, "", true},
		{"月越界不校验", "99", cronFields[4], "99月", false},
		{"周越界映射缺失", "7", week, "", false},    // 缺陷：输出空周名
		{"周范围越界", "0-7", week, "周日至", false}, // 缺陷：末日为空
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSingleValue(tt.in, tt.field)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseSingleValue(%q) err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("parseSingleValue(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestGlXCronToChinese(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"5位全星", "* * * * *", "每秒执行一次"},
		{"6位全星", "* * * * * *", "每秒执行一次"},
		{"5位每5分", "*/5 * * * *", "每5分执行一次"},
		{"5位0点", "0 0 * * *", "在0分、0时执行一次"},
		{"5位工作日9点", "0 9 * * 1-5", "在0分、9时、周一至周五执行一次"},
		{"5位每月1和15", "0 0 1,15 * *", "在0分、0时、1日、15日执行一次"},
		{"6位3个0", "0 0 0 * * *", "在0秒、0分、0时执行一次"},
		{"6位每10秒", "*/10 * * * * *", "每10秒执行一次"},
		{"6位22点", "0 0 22 * * *", "在0秒、0分、22时执行一次"},
		{"6位8点半", "0 30 8 * * *", "在0秒、30分、8时执行一次"},
		{"6位9和18点", "0 0 9,18 * * *", "在0秒、0分、9时、18时执行一次"},
		{"6位周一9点", "0 0 9 * * 1", "在0秒、0分、9时、周一执行一次"},
		{"6位工作日18点", "0 0 18 * * 1-5", "在0秒、0分、18时、周一至周五执行一次"},
		{"6位周末10点", "0 0 10 * * 6,0", "在0秒、0分、10时、周六、周日执行一次"},
		{"6位每月1号", "0 0 0 1 * *", "在0秒、0分、0时、1日执行一次"},
		{"6位15号14点半", "0 30 14 15 * *", "在0秒、30分、14时、15日执行一次"},
		{"6位每分钟整点", "0 * * * * *", "在0秒执行一次"},
		{"6位秒步长1歧义", "1/1 * * * * *", "每秒执行一次"},
		{"6位每5分带秒0", "0 */5 * * * *", "在0秒、每5分执行一次"},
		{"多步长走通用逻辑", "*/2 */3 * * * *", "在每2秒、每3分执行一次"},
		{"通用逻辑步长为1", "0 1/1 * * * *", "在0秒、每分执行一次"},
		{"问号跳过", "? * * * * *", "每秒执行一次"},
		{"前后空格", "  */5   *  *  *  *  *  ", "每5秒执行一次"},
		{"字段数错误空串", "", ""},
		{"字段数错误4位", "* * * *", ""},
		{"字段数错误7位", "* * * * * * *", ""},
		{"非法字段值", "a b c d e f", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CronToChinese(tt.in)
			if got != tt.want {
				t.Fatalf("CronToChinese(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}

	// 步长为 0 的表达式（*/0）走单字段步长分支，当前实现不会报错（缺陷）。
	if got := CronToChinese("*/0 * * * * *"); got != "每0秒执行一次" {
		t.Fatalf("CronToChinese(\"*/0 * * * * *\") = %q, want %q", got, "每0秒执行一次")
	}
}

func TestGlXRegisterCron(t *testing.T) {
	oldIs := IsRegisterCron
	oldPerf := CronPerformance
	t.Cleanup(func() {
		IsRegisterCron = oldIs
		CronPerformance = oldPerf
	})

	IsRegisterCron = false
	CronPerformance = cronExecute{}

	out := glXCaptureStdout(t, func() {
		RegisterCron("*/5 * * * * *")
	})
	if !strings.Contains(out, "\u6ce8\u518c\u5b9a\u65f6\u4efb\u52a1") {
		t.Fatalf("RegisterCron 应打印注册信息，实际输出: %q", out)
	}
	if !IsRegisterCron {
		t.Fatalf("RegisterCron 后 IsRegisterCron 应为 true")
	}
	if CronPerformance.Arg != "*/5 * * * * *" {
		t.Fatalf("CronPerformance.Arg = %q, want %q", CronPerformance.Arg, "*/5 * * * * *")
	}

	// NewCronPerformance 由 sync.Once 保护，第二次调用不应再覆盖。
	NewCronPerformance("0 * * * * *")
	if CronPerformance.Arg != "*/5 * * * * *" {
		t.Fatalf("NewCronPerformance 第二次调用不应覆盖，got %q", CronPerformance.Arg)
	}
}
