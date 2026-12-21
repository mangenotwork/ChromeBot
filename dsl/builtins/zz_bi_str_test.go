package builtins

import (
	"ChromeBot/dsl/interpreter"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// biXExpectPanic 断言 fn 一定会 panic，用于记录实现里未做错误处理的分支（只记录不修）。
func biXExpectPanic(t *testing.T, label string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("%s: 期望 panic，实际正常返回", label)
		}
	}()
	fn()
}

func TestBiXStrCaseAndWhitespace(t *testing.T) {
	if got, err := strUpper(nil); err != nil || got != "" {
		t.Fatalf("upper() 无参数: got=%v err=%v", got, err)
	}
	if got, err := strUpper([]interpreter.Value{"aBc"}); err != nil || got != "ABC" {
		t.Fatalf("upper(aBc): got=%v err=%v", got, err)
	}
	if got, err := strUpper([]interpreter.Value{int64(12)}); err != nil || got != "12" {
		t.Fatalf("upper(12): got=%v err=%v", got, err)
	}

	if got, err := strLower([]interpreter.Value{"AbC"}); err != nil || got != "abc" {
		t.Fatalf("lower(AbC): got=%v err=%v", got, err)
	}
	if _, err := strLower([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("lower(int) 应返回类型错误")
	}
	if _, err := strLower(nil); err == nil {
		t.Fatal("lower() 无参数应返回错误")
	}

	if got, err := strTrim([]interpreter.Value{"  a b  "}); err != nil || got != "a b" {
		t.Fatalf("trim: got=%v err=%v", got, err)
	}
	if _, err := strTrim([]interpreter.Value{true}); err == nil {
		t.Fatal("trim(bool) 应返回类型错误")
	}
	if _, err := strTrim([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("trim 两个参数应返回错误")
	}

	cleaned, err := strCleanWhitespace([]interpreter.Value{"\n hello \r\n"})
	if err != nil || cleaned != "hello" {
		t.Fatalf("CleanWhitespace: got=%q err=%v", cleaned, err)
	}
	if _, err := strCleanWhitespace([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("CleanWhitespace(int) 应返回类型错误")
	}
	if _, err := strCleanWhitespace(nil); err == nil {
		t.Fatal("CleanWhitespace() 无参数应返回错误")
	}

	if got, err := strDeleteSpace([]interpreter.Value{"  hello  "}); err != nil || got != "hello" {
		t.Fatalf("StrDeleteSpace: got=%q err=%v", got, err)
	}
	if _, err := strDeleteSpace([]interpreter.Value{int64(3)}); err == nil {
		t.Fatal("StrDeleteSpace(int) 应返回类型错误")
	}
}

func TestBiXStrSplitJoinReplace(t *testing.T) {
	got, err := strSplit([]interpreter.Value{"a,b,c", ","})
	if err != nil {
		t.Fatalf("split err=%v", err)
	}
	list, ok := got.([]interpreter.Value)
	if !ok || len(list) != 3 {
		t.Fatalf("split 结果类型/长度错误: %T %v", got, got)
	}
	for i, want := range []string{"a", "b", "c"} {
		if list[i] != want {
			t.Fatalf("split[%d]=%v, want %v", i, list[i], want)
		}
	}
	if _, err := strSplit([]interpreter.Value{"a"}); err == nil {
		t.Fatal("split 单参数应返回错误")
	}
	if _, err := strSplit([]interpreter.Value{int64(1), ","}); err == nil {
		t.Fatal("split 非字符串应返回错误")
	}

	if got, err := strReplace([]interpreter.Value{"hello@world", "@", " "}); err != nil || got != "hello world" {
		t.Fatalf("replace: got=%v err=%v", got, err)
	}
	if _, err := strReplace([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("replace 参数不足应返回错误")
	}
	if _, err := strReplace([]interpreter.Value{"a", int64(1), "b"}); err == nil {
		t.Fatal("replace 非字符串应返回错误")
	}

	if got, err := strReplaceN([]interpreter.Value{"aaa", "a", "b", int64(2)}); err != nil || got != "bba" {
		t.Fatalf("replaceN: got=%v err=%v", got, err)
	}
	if got, err := strReplaceN([]interpreter.Value{"aaa", "a", "b", "x"}); err == nil || got != nil {
		t.Fatalf("replaceN 非数字应报错: got=%v err=%v", got, err)
	}
	if _, err := strReplaceN([]interpreter.Value{"aaa", "a", "b"}); err == nil {
		t.Fatal("replaceN 参数不足应返回错误")
	}

	if got, err := strJoin([]interpreter.Value{[]interpreter.Value{"a", "b"}, "-"}); err != nil || got != "a-b" {
		t.Fatalf("join: got=%v err=%v", got, err)
	}
	if _, err := strJoin([]interpreter.Value{"not-list", "-"}); err == nil {
		t.Fatal("join 第一个参数非列表应返回错误")
	}
	if _, err := strJoin([]interpreter.Value{[]interpreter.Value{"a"}, int64(1)}); err == nil {
		t.Fatal("join 分隔符非字符串应返回错误")
	}

	if got, err := strRepeat([]interpreter.Value{"ab", int64(3)}); err != nil || got != "ababab" {
		t.Fatalf("repeat: got=%v err=%v", got, err)
	}
	if _, err := strRepeat([]interpreter.Value{"ab"}); err == nil {
		t.Fatal("repeat 单参数应返回错误")
	}
	if _, err := strRepeat([]interpreter.Value{"ab", "3"}); err == nil {
		t.Fatal("repeat 次数非整数应返回错误")
	}
	// 负数次数会触发 strings.Repeat panic（实现未做校验），仅以 recover 记录，不使测试进程崩溃。
	biXExpectPanic(t, "repeat 负数次数", func() {
		_, _ = strRepeat([]interpreter.Value{"ab", int64(-1)})
	})
	// 列表元素非字符串时 join 内的 v.(string) 会 panic（实现未做校验）。
	biXExpectPanic(t, "join 非字符串元素", func() {
		_, _ = strJoin([]interpreter.Value{[]interpreter.Value{int64(1)}, "-"})
	})
}

func TestBiXStrUnicodeAndBase64(t *testing.T) {
	// 用转义字面量避免编码问题：\u4e2d\u6587 = 中文
	if got, err := strUnicodeDecode([]interpreter.Value{`\u4e2d\u6587`}); err != nil || got != "\u4e2d\u6587" {
		t.Fatalf("UnicodeDecode: got=%v err=%v", got, err)
	}
	if got, err := strUnicodeDecode([]interpreter.Value{"hello"}); err != nil || got != "hello" {
		t.Fatalf("UnicodeDecode hello: got=%v err=%v", got, err)
	}
	// 非法 unicode 转义：gt.UnicodeDec 吞掉错误返回空字符串。
	if got, err := strUnicodeDecode([]interpreter.Value{`\u12`}); err != nil || got != "" {
		t.Fatalf("UnicodeDecode 非法转义: got=%q err=%v", got, err)
	}
	if _, err := strUnicodeDecode([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("UnicodeDecode(int) 应返回类型错误")
	}
	if _, err := strUnicodeDecode(nil); err == nil {
		t.Fatal("UnicodeDecode() 无参数应返回错误")
	}

	if got, err := strUnescapeUnicode([]interpreter.Value{`\u4e2d\u6587`}); err != nil || got != "\u4e2d\u6587" {
		t.Fatalf("UnescapeUnicode: got=%v err=%v", got, err)
	}
	if _, err := strUnescapeUnicode([]interpreter.Value{`\u12`}); err == nil {
		t.Fatal("UnescapeUnicode 非法转义应返回错误")
	}
	if _, err := strUnescapeUnicode([]interpreter.Value{true}); err == nil {
		t.Fatal("UnescapeUnicode(bool) 应返回类型错误")
	}

	if got, err := strBase64Encode([]interpreter.Value{"hello"}); err != nil || got != "aGVsbG8=" {
		t.Fatalf("Base64Encode: got=%v err=%v", got, err)
	}
	if got, err := strBase64Decode([]interpreter.Value{"aGVsbG8="}); err != nil || got != "hello" {
		t.Fatalf("Base64Decode: got=%v err=%v", got, err)
	}
	if _, err := strBase64Decode([]interpreter.Value{"!!!!"}); err == nil {
		t.Fatal("Base64Decode 非法输入应返回错误")
	}
	if _, err := strBase64Encode([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("Base64Encode(int) 应返回类型错误")
	}
	if _, err := strBase64Decode([]interpreter.Value{"aGVsbG8=", "x"}); err == nil {
		t.Fatal("Base64Decode 参数过多应返回错误")
	}

	// URL base64 的字母表差异：+/8= -> -_8=
	if got, err := strUrlBase64Encode([]interpreter.Value{"\xfb\xff"}); err != nil || got != "-_8=" {
		t.Fatalf("UrlBase64Encode: got=%v err=%v", got, err)
	}
	if got, err := strUrlBase64Decode([]interpreter.Value{"-_8="}); err != nil || got != "\xfb\xff" {
		t.Fatalf("UrlBase64Decode: got=%v err=%v", got, err)
	}
	if _, err := strUrlBase64Decode([]interpreter.Value{"%%%"}); err == nil {
		t.Fatal("UrlBase64Decode 非法输入应返回错误")
	}
	if _, err := strUrlBase64Encode(nil); err == nil {
		t.Fatal("UrlBase64Encode() 无参数应返回错误")
	}

	if got, err := strMD5([]interpreter.Value{"hello"}); err != nil || got != "5d41402abc4b2a76b9719d911017c592" {
		t.Fatalf("MD5: got=%v err=%v", got, err)
	}
	if got, err := strMD516([]interpreter.Value{"hello"}); err != nil || got != "bc4b2a76b9719d91" {
		t.Fatalf("MD516: got=%v err=%v", got, err)
	}
	if _, err := strMD5([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("MD5(int) 应返回类型错误")
	}
	if _, err := strMD516(nil); err == nil {
		t.Fatal("MD516() 无参数应返回错误")
	}
}

func TestBiXStrEncodingRoundTrip(t *testing.T) {
	cn := "\u4e2d\u6587"
	// 空字符串直接返回空
	for name, fn := range map[string]interpreter.Function{
		"GBKToUTF8":     strGBKToUTF8,
		"UTF8ToGBK":     strUTF8ToGBK,
		"UTF8ToGB2312":  strUTF8ToGB2312,
		"GB2312ToUTF8":  strGB2312ToUTF8,
		"UTF8ToGB18030": strUTF8ToGB18030,
		"GB18030ToUTF8": strGB18030ToUTF8,
		"UTF8ToBIG5":    strUTF8ToBIG5,
		"BIG5ToUTF8":    strBIG5ToUTF8,
		"UTF8ToLatin1":  strUTF8ToLatin1,
		"Latin1ToUTF8":  strLatin1ToUTF8,
	} {
		if got, err := fn([]interpreter.Value{""}); err != nil || got != "" {
			t.Fatalf("%s(\"\") got=%q err=%v", name, got, err)
		}
	}

	// 双向 roundtrip：encode -> decode 后应还原中文
	roundTrips := []struct {
		name  string
		enc   interpreter.Function
		dec   interpreter.Function
		input string
	}{
		{"GBK", strUTF8ToGBK, strGBKToUTF8, cn},
		{"GB2312(HZ)", strUTF8ToGB2312, strGB2312ToUTF8, cn},
		{"GB18030", strUTF8ToGB18030, strGB18030ToUTF8, cn},
		{"BIG5", strUTF8ToBIG5, strBIG5ToUTF8, cn},
		{"Latin1", strUTF8ToLatin1, strLatin1ToUTF8, "caf\u00e9"},
	}
	for _, tc := range roundTrips {
		encoded, err := tc.enc([]interpreter.Value{tc.input})
		if err != nil {
			t.Fatalf("%s encode err=%v", tc.name, err)
		}
		decoded, err := tc.dec([]interpreter.Value{encoded})
		if err != nil {
			t.Fatalf("%s decode err=%v", tc.name, err)
		}
		if decoded != tc.input {
			t.Fatalf("%s roundtrip: got=%q want=%q (encoded=%q)", tc.name, decoded, tc.input, encoded)
		}
	}

	// 纯 ASCII 编解码应保持原样
	for name, fn := range map[string]interpreter.Function{
		"GBKToUTF8":     strGBKToUTF8,
		"UTF8ToGBK":     strUTF8ToGBK,
		"GB18030ToUTF8": strGB18030ToUTF8,
		"UTF8ToBIG5":    strUTF8ToBIG5,
		"Latin1ToUTF8":  strLatin1ToUTF8,
	} {
		if got, err := fn([]interpreter.Value{"hello"}); err != nil || got != "hello" {
			t.Fatalf("%s(hello) got=%q err=%v", name, got, err)
		}
	}

	// 非字符串参数错误分支
	for name, fn := range map[string]interpreter.Function{
		"GBKToUTF8":     strGBKToUTF8,
		"UTF8ToGBK":     strUTF8ToGBK,
		"UTF8ToGB2312":  strUTF8ToGB2312,
		"GB2312ToUTF8":  strGB2312ToUTF8,
		"UTF8ToGB18030": strUTF8ToGB18030,
		"GB18030ToUTF8": strGB18030ToUTF8,
		"UTF8ToBIG5":    strUTF8ToBIG5,
		"BIG5ToUTF8":    strBIG5ToUTF8,
		"UTF8ToLatin1":  strUTF8ToLatin1,
		"Latin1ToUTF8":  strLatin1ToUTF8,
	} {
		if _, err := fn([]interpreter.Value{int64(1)}); err == nil {
			t.Fatalf("%s(int) 应返回类型错误", name)
		}
		if _, err := fn(nil); err == nil {
			t.Fatalf("%s() 无参数应返回错误", name)
		}
	}
}

func TestBiXStrRegex(t *testing.T) {
	got, err := strReg([]interpreter.Value{"<a>1</a>23<a>4</a>", `(?is:<a.*?</a>)`})
	if err != nil {
		t.Fatalf("Reg err=%v", err)
	}
	list, ok := got.([]interpreter.Value)
	if !ok || len(list) != 2 {
		t.Fatalf("Reg 结果: %T %v", got, got)
	}
	if list[0] != "<a>1</a>" || list[1] != "<a>4</a>" {
		t.Fatalf("Reg 结果内容错误: %v", list)
	}

	// 带捕获组：RegFindAll 的所有子匹配都会被摊平返回
	got, err = strReg([]interpreter.Value{"ab", `(a)(b)`})
	if err != nil {
		t.Fatalf("Reg 捕获组 err=%v", err)
	}
	list = got.([]interpreter.Value)
	if len(list) != 3 || list[0] != "ab" || list[1] != "a" || list[2] != "b" {
		t.Fatalf("Reg 捕获组结果错误: %v", list)
	}

	// 空正则：Go 允许，返回 4 个空串（"abc" 的 4 个位置）
	got, err = strReg([]interpreter.Value{"abc", ""})
	if err != nil {
		t.Fatalf("Reg 空正则 err=%v", err)
	}
	if list = got.([]interpreter.Value); len(list) != 4 {
		t.Fatalf("Reg 空正则匹配数=%d want 4", len(list))
	}

	if _, err := strReg([]interpreter.Value{"abc"}); err == nil {
		t.Fatal("Reg 参数不足应返回错误")
	}
	if _, err := strReg([]interpreter.Value{int64(1), "a"}); err == nil {
		t.Fatal("Reg 第一个参数非字符串应返回错误")
	}
	if _, err := strReg([]interpreter.Value{"abc", int64(1)}); err == nil {
		t.Fatal("Reg 第二个参数非字符串应返回错误")
	}
	// 非法正则直接 regexp.MustCompile panic（实现未校验），recover 记录。
	biXExpectPanic(t, "Reg 非法正则", func() {
		_, _ = strReg([]interpreter.Value{"abc", "["})
	})
}

func TestBiXStrRegHtml(t *testing.T) {
	html := `<a href="/x">link</a><a href="/y">two</a>`

	got, err := strRegHtml([]interpreter.Value{html, "a"})
	if err != nil {
		t.Fatalf("RegHtml err=%v", err)
	}
	list := got.([]interpreter.Value)
	if len(list) != 2 || list[0] != `<a href="/x">link</a>` {
		t.Fatalf("RegHtml 结果错误: %v", list)
	}

	got, err = strRegHtmlText([]interpreter.Value{html, "a"})
	if err != nil {
		t.Fatalf("RegHtmlText err=%v", err)
	}
	txt := got.([]interpreter.Value)
	if len(txt) != 2 || txt[0] != "link" || txt[1] != "two" {
		t.Fatalf("RegHtmlText 结果错误: %v", txt)
	}

	// value 属性提取分支
	got, err = strRegHtmlText([]interpreter.Value{`<input value="v1">`, "value"})
	if err != nil {
		t.Fatalf("RegHtmlText(value) err=%v", err)
	}
	if v := got.([]interpreter.Value); len(v) != 1 || v[0] != "v1" {
		t.Fatalf("RegHtmlText(value) 结果错误: %v", v)
	}

	// 第一个参数非字符串时用 Any2String 转换，不报错
	got, err = strRegHtmlText([]interpreter.Value{int64(123), "a"})
	if err != nil {
		t.Fatalf("RegHtmlText(int) 不应报错: %v", err)
	}
	if v := got.([]interpreter.Value); len(v) != 0 {
		t.Fatalf("RegHtmlText(int) 结果应为空: %v", v)
	}

	if _, err := strRegHtml([]interpreter.Value{html, "nosuchlabel"}); err == nil {
		t.Fatal("RegHtml 不支持标签应返回错误")
	}
	if _, err := strRegHtml([]interpreter.Value{html}); err == nil {
		t.Fatal("RegHtml 参数不足应返回错误")
	}
	if _, err := strRegHtml([]interpreter.Value{html, int64(1)}); err == nil {
		t.Fatal("RegHtml 第二个参数非字符串应返回错误")
	}
	if _, err := strRegHtmlText([]interpreter.Value{html, "nosuchlabel"}); err == nil {
		t.Fatal("RegHtmlText 不支持标签应返回错误")
	}
	if _, err := strRegHtmlText([]interpreter.Value{html}); err == nil {
		t.Fatal("RegHtmlText 参数不足应返回错误")
	}
}

func TestBiXStrRegDelHasFn(t *testing.T) {
	// 说明：strRegDel 把 fn 返回的 string 按下标迭代成字符列表，这里按当前行为断言。
	got, err := strRegDel([]interpreter.Value{"<a>1</a>23", "a"})
	if err != nil {
		t.Fatalf("RegDel(a) err=%v", err)
	}
	list := got.([]interpreter.Value)
	if joined := strings.Join(biXValuesToStrings(list), ""); joined != "23" {
		t.Fatalf("RegDel(a) 字符拼接=%q want 23", joined)
	}
	// html 分支实际可用（gt.RegDelHtml 查表成功），返回删除标签后的字符列表。
	got, err = strRegDel([]interpreter.Value{"<b>hi</b>", "html"})
	if err != nil {
		t.Fatalf("RegDel(html) err=%v", err)
	}
	if joined := strings.Join(biXValuesToStrings(got.([]interpreter.Value)), ""); joined != "hi" {
		t.Fatalf("RegDel(html) 拼接=%q want hi", joined)
	}
	if _, err := strRegDel([]interpreter.Value{"x", "nosuchlabel"}); err == nil {
		t.Fatal("RegDel 不支持标签应返回错误")
	}
	if _, err := strRegDel([]interpreter.Value{int64(1), "a"}); err == nil {
		t.Fatal("RegDel 第一个参数非字符串应返回错误")
	}
	if _, err := strRegDel([]interpreter.Value{"x"}); err == nil {
		t.Fatal("RegDel 参数不足应返回错误")
	}

	if v, err := strRegHas([]interpreter.Value{"123", "IsNumber"}); err != nil || v != true {
		t.Fatalf("RegHas IsNumber(123): got=%v err=%v", v, err)
	}
	if v, err := strRegHas([]interpreter.Value{"12a", "IsNumber"}); err != nil || v != false {
		t.Fatalf("RegHas IsNumber(12a): got=%v err=%v", v, err)
	}
	if v, err := strRegHas([]interpreter.Value{"a1", "HaveNumber"}); err != nil || v != true {
		t.Fatalf("RegHas HaveNumber: got=%v err=%v", v, err)
	}
	if _, err := strRegHas([]interpreter.Value{"x", "NoSuchMethod"}); err == nil {
		t.Fatal("RegHas 未知方法应返回错误")
	}
	if _, err := strRegHas([]interpreter.Value{"x"}); err == nil {
		t.Fatal("RegHas 参数不足应返回错误")
	}
	if _, err := strRegHas([]interpreter.Value{int64(1), "IsNumber"}); err == nil {
		t.Fatal("RegHas 第一个参数非字符串应返回错误")
	}

	// 已知缺陷：strRegHas 开头强制 len(args)!=2 报错，因此第三个“数值”参数分支永远不可达，
	// DSL 里传 3 个参数会直接报错。这里断言该现状。
	if _, err := strRegHas([]interpreter.Value{"abcdef", "IsEngLen", int(6)}); err == nil {
		t.Fatal("RegHas 传 3 个参数当前应返回错误（已知缺陷）")
	}
	// IsIPv4 被错误映射到 IsWindowsPath（实现缺陷），按现状断言。
	if v, err := strRegHas([]interpreter.Value{`C:\tmp`, "IsIPv4"}); err != nil || v != true {
		t.Fatalf("RegHas IsIPv4(WindowsPath) 现状: got=%v err=%v", v, err)
	}

	// 已知缺陷：gt.RegIPv4 的正则全部是非捕获组，而 regFindTxt 要求子匹配长度>=2，
	// 因此 RegFn("RegIPv4") 永远返回空。按现状断言。
	got, err = strRegFn([]interpreter.Value{"aaa127.0.0.1aa", "RegIPv4"})
	if err != nil {
		t.Fatalf("RegFn RegIPv4 err=%v", err)
	}
	if fnList := got.([]interpreter.Value); len(fnList) != 0 {
		t.Fatalf("RegFn RegIPv4 预期空（已知缺陷），实际: %v", fnList)
	}
	got, err = strRegFn([]interpreter.Value{"mail: a@b.com", "RegEmail"})
	if err != nil {
		t.Fatalf("RegFn RegEmail err=%v", err)
	}
	if v := got.([]interpreter.Value); len(v) != 1 || v[0] != "a@b.com" {
		t.Fatalf("RegFn RegEmail 结果错误: %v", v)
	}
	got, err = strRegFn([]interpreter.Value{"no ip here", "RegIPv4"})
	if err != nil {
		t.Fatalf("RegFn 无匹配 err=%v", err)
	}
	if v := got.([]interpreter.Value); len(v) != 0 {
		t.Fatalf("RegFn 无匹配应为空: %v", v)
	}
	if _, err := strRegFn([]interpreter.Value{"x", "NoSuchFn"}); err == nil {
		t.Fatal("RegFn 未知方法应返回错误")
	}
	if _, err := strRegFn([]interpreter.Value{"x"}); err == nil {
		t.Fatal("RegFn 参数不足应返回错误")
	}
	if _, err := strRegFn([]interpreter.Value{int64(1), "RegIPv4"}); err == nil {
		t.Fatal("RegFn 第一个参数非字符串应返回错误")
	}
}

func biXValuesToStrings(list []interpreter.Value) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, v.(string))
	}
	return out
}

func TestBiXStrSaveToFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "out.txt")
	if _, err := strSaveToFile([]interpreter.Value{"hello-file", path}); err != nil {
		t.Fatalf("SaveToFile err=%v", err)
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取保存文件失败: %v", err)
	}
	if string(buf) != "hello-file" {
		t.Fatalf("保存内容=%q want hello-file", string(buf))
	}

	if _, err := strSaveToFile([]interpreter.Value{"x"}); err == nil {
		t.Fatal("SaveToFile 参数不足应返回错误")
	}
	if _, err := strSaveToFile([]interpreter.Value{"x", int64(1)}); err == nil {
		t.Fatal("SaveToFile path 非字符串应返回错误")
	}
	// 非法路径（NUL）时内部只打印错误，函数本身仍返回 nil, nil。
	if _, err := strSaveToFile([]interpreter.Value{"x", "bad\x00path.txt"}); err != nil {
		t.Fatalf("SaveToFile 非法路径不应返回 error: %v", err)
	}
}
