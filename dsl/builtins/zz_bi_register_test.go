package builtins

import (
	"ChromeBot/dsl/interpreter"
	"encoding/json"
	"path/filepath"
	"testing"
)

func biXRequireFunc(t *testing.T, interp *interpreter.Interpreter, name string) interpreter.Function {
	t.Helper()
	fn, ok := interp.Global().GetFunc(name)
	if !ok {
		t.Fatalf("内置函数 %q 未注册", name)
	}
	return fn
}

func TestBiXRegisterAllMaps(t *testing.T) {
	interp := biXNewInterp(t)
	// 重复注册不应 panic
	RegisterBuiltins(interp)

	maps := []struct {
		name string
		m    map[string]interpreter.Function
	}{
		{"mathFn", mathFn},
		{"strFn", strFn},
		{"timeFn", timeFn},
		{"chromeFn", chromeFn},
		{"systemFn", systemFn},
		{"hostFn", hostFn},
		{"excelFn", excelFn},
		{"jsonFn", jsonFn},
	}
	for _, mm := range maps {
		for name := range mm.m {
			biXRequireFunc(t, interp, name)
		}
	}
	// registerChrome / registerHttp / registerHost 的入口
	for _, name := range []string{"chrome", "http", "host"} {
		biXRequireFunc(t, interp, name)
	}
}

func TestBiXRegisterDocumentedNames(t *testing.T) {
	interp := biXNewInterp(t)

	// 文档 _doc/DSL_v0.1.md 中列出的函数名
	groups := map[string][]string{
		"math": {"abs", "max", "min"},
		"str": {
			"upper", "repeat", "lower", "trim", "split", "replace", "replaceN",
			"CleanWhitespace", "StrDeleteSpace", "UnescapeUnicode",
			"Base64Encode", "Base64Decode", "UrlBase64Encode", "UrlBase64Decode",
			"MD5", "MD516", "GBKToUTF8", "UTF8ToGBK", "UTF8ToGB2312", "GB2312ToUTF8",
			"UTF8ToGB18030", "GB18030ToUTF8", "UTF8ToBIG5", "BIG5ToUTF8",
			"UTF8ToLatin1", "Latin1ToUTF8", "Reg", "RegHtml", "RegHtmlText",
			"RegFn", "RegDel", "RegHas", "SaveToFile",
		},
		"time": {
			"now", "sleep", "Timestamp", "TimestampMilli", "date",
			"TimestampToDate", "TimestampToDateAT", "BeginDayUnix", "EndDayUnix",
			"MinuteAgo", "HourAgo", "DayAgo", "DayDiffAtUnix", "DayDiff",
			"NowToEnd", "IsToday", "Timestamp2Week", "Timestamp2WeekXinQi",
		},
		"chromeFn": {
			"ShowDemoTree", "MatchDemoContent", "MatchDemoContentOP",
			"NowTabMatchDemoContentOP", "NowTabGetInputFirstXpath",
			"NowTabGetPointHTML", "NowTabGetPointIDHTML", "NowTabGetPointClassHTML",
			"HTMLGetPoint", "HTMLGetPointID", "HTMLGetPointClass", "HtmlToTableSaveExcel",
		},
		"hostFn": {
			"NsLookUp", "Whois", "SearchPort", "WebSiteScanBadLink",
			"WebCertificateInfo", "WebScanUrl", "WebScanExtLinks", "WebPageSpeedCheck",
		},
		"json": {"jsonDict", "json", "jsonFind", "jsonIS", "jsonSave"},
		"excel": {
			"ExcelSave", "ExcelReadList", "ExcelReadDict", "ExcelShow", "ExcelInfo",
			"ExcelSheetInfo", "ExcelSheet", "ExcelGetByCell", "ExcelGetByPos",
			"ExcelSetByCell", "ExcelSetByPos", "ExcelClearByCell", "ExcelClearByPos",
			"ExcelReadRow", "ExcelWriteRow", "ExcelDeleteRow", "ExcelReadCol",
			"ExcelWriteCol", "ExcelDeleteCol", "ExcelReadCell", "ExcelWriteCell",
			"ExcelDeleteCell", "ExcelImg", "ExcelCellStyle", "ExcelMergeCells",
			"ExcelSetFormula", "ExcelToJson", "ExcelFromJson",
		},
		"system": {
			"sysConfirmBox", "sysDialogBox", "sysExitBox", "sysInfoTip",
			"sysWarningTip", "sysErrorTip", "sysSuccessTip", "sysBoxTest",
		},
	}
	for group, names := range groups {
		for _, name := range names {
			if _, ok := interp.Global().GetFunc(name); !ok {
				t.Fatalf("%s 文档函数 %q 未注册", group, name)
			}
		}
	}

	// 文档/实现不一致：文档写 UnicodeDec，实现注册的是 UnicodeDecode
	if _, ok := interp.Global().GetFunc("UnicodeDec"); ok {
		t.Fatal("UnicodeDec 不应被注册（文档名与实现名不一致）")
	}
	if _, ok := interp.Global().GetFunc("UnicodeDecode"); !ok {
		t.Fatal("UnicodeDecode 应已注册")
	}
	// 文档 file s=<...> root=<path> 里的 root 未登记在 hostSupport
	if hasHostSupport("root") {
		t.Fatal("root 当前不应在 hostSupport（文档与实现不一致）")
	}
	// 文档 WebScanExtLinks(domain, depth) 但实现只接受 1 个参数
	if _, err := hostWebScanExtLinks([]interpreter.Value{"a", int64(1)}); err == nil {
		t.Fatal("WebScanExtLinks 传 2 参数应报错（实现只接受1个参数）")
	}
}

func TestBiXCrossValidateInterpCalls(t *testing.T) {
	interp := biXNewInterp(t)
	dir := t.TempDir()

	// 通过 GetFunc 实际调用注册后的内置函数，验证注册与返回值
	calls := []struct {
		name string
		args []interpreter.Value
		want interpreter.Value
	}{
		{"abs", []interpreter.Value{int64(-7)}, int64(7)},
		{"upper", []interpreter.Value{"abc"}, "ABC"},
		{"lower", []interpreter.Value{"ABC"}, "abc"},
		{"trim", []interpreter.Value{"  x  "}, "x"},
		{"MD5", []interpreter.Value{"hello"}, "5d41402abc4b2a76b9719d911017c592"},
		{"MD516", []interpreter.Value{"hello"}, "bc4b2a76b9719d91"},
		{"Base64Encode", []interpreter.Value{"hello"}, "aGVsbG8="},
		{"Base64Decode", []interpreter.Value{"aGVsbG8="}, "hello"},
		{"jsonIS", []interpreter.Value{`{"a":1}`}, true},
		{"json", []interpreter.Value{[]interpreter.Value{int64(1), "x"}}, `[1,"x"]`},
	}
	for _, tc := range calls {
		fn := biXRequireFunc(t, interp, tc.name)
		got, err := fn(tc.args)
		if err != nil {
			t.Fatalf("%s 调用失败: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s=%v want %v", tc.name, got, tc.want)
		}
	}

	// 返回切片的函数
	splitFn := biXRequireFunc(t, interp, "split")
	got, err := splitFn([]interpreter.Value{"a,b", ","})
	if err != nil {
		t.Fatalf("split err=%v", err)
	}
	if list := got.([]interpreter.Value); len(list) != 2 || list[0] != "a" {
		t.Fatalf("split=%v", got)
	}

	regFn := biXRequireFunc(t, interp, "Reg")
	got, err = regFn([]interpreter.Value{"ip=127.0.0.1", `\d+\.\d+\.\d+\.\d+`})
	if err != nil {
		t.Fatalf("Reg err=%v", err)
	}
	if list := got.([]interpreter.Value); len(list) != 1 || list[0] != "127.0.0.1" {
		t.Fatalf("Reg=%v", got)
	}

	jsonDictFn := biXRequireFunc(t, interp, "jsonDict")
	got, err = jsonDictFn([]interpreter.Value{`{"a":1}`})
	if err != nil {
		t.Fatalf("jsonDict err=%v", err)
	}
	if dict, ok := got.(interpreter.DictType); !ok || dict["a"] != float64(1) {
		t.Fatalf("jsonDict=%T %v", got, got)
	}

	// 时间函数
	nowFn := biXRequireFunc(t, interp, "now")
	if v, err := nowFn(nil); err != nil {
		t.Fatalf("now err=%v", err)
	} else if _, ok := v.(int64); !ok {
		t.Fatalf("now 返回 %T", v)
	}
	dateFn := biXRequireFunc(t, interp, "TimestampToDate")
	if v, err := dateFn([]interpreter.Value{int64(1700000000)}); err != nil {
		t.Fatalf("TimestampToDate err=%v", err)
	} else if _, ok := v.(string); !ok {
		t.Fatalf("TimestampToDate 返回 %T", v)
	}

	// Excel 保存 + 读取 的完整链路
	saveFn := biXRequireFunc(t, interp, "ExcelSave")
	path := filepath.Join(dir, "cross.xlsx")
	data := []interpreter.Value{
		[]interpreter.Value{"h1", "h2"},
		[]interpreter.Value{"v1", "v2"},
	}
	if _, err := saveFn([]interpreter.Value{path, data}); err != nil {
		t.Fatalf("ExcelSave err=%v", err)
	}
	readFn := biXRequireFunc(t, interp, "ExcelReadList")
	v, err := readFn([]interpreter.Value{path})
	if err != nil {
		t.Fatalf("ExcelReadList err=%v", err)
	}
	rows, ok := v.([][]string)
	if !ok || len(rows) != 2 || rows[1][0] != "v1" {
		t.Fatalf("ExcelReadList=%T %v", v, v)
	}
	toJSONFn := biXRequireFunc(t, interp, "ExcelToJson")
	jv, err := toJSONFn([]interpreter.Value{path, int64(1)})
	if err != nil {
		t.Fatalf("ExcelToJson err=%v", err)
	}
	var maps []map[string]string
	if err := json.Unmarshal([]byte(jv.(string)), &maps); err != nil {
		t.Fatalf("ExcelToJson 输出非法: %v (%q)", err, jv)
	}
	if len(maps) != 1 || maps[0]["h1"] != "v1" {
		t.Fatalf("ExcelToJson=%v", maps)
	}

	// host 命令通过解释器调用并写入变量
	hostFn := biXRequireFunc(t, interp, "host")
	if _, err := hostFn([]interpreter.Value{"info", "to=biXCrossHostInfo"}); err != nil {
		t.Fatalf("host info err=%v", err)
	}
	if hv, ok := interp.Global().GetVar("biXCrossHostInfo"); !ok {
		t.Fatal("host info 未写入变量")
	} else if _, ok := hv.(interpreter.DictType); !ok {
		t.Fatalf("host info 变量类型=%T", hv)
	}

	// chrome 只验证注册与未知命令报错，不触发浏览器
	chromeFn := biXRequireFunc(t, interp, "chrome")
	if _, err := chromeFn([]interpreter.Value{"biXUnknownCmd=1"}); err == nil {
		t.Fatal("chrome 未知命令应返回错误")
	}

	// http 只验证注册
	biXRequireFunc(t, interp, "http")
}
