package builtins

import (
	"ChromeBot/dsl/interpreter"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBiXJSONToDict(t *testing.T) {
	input := `{"a":1,"b":"x","c":{"d":true},"e":[1,{"f":2}]}`
	got, err := jsonToDict([]interpreter.Value{input})
	if err != nil {
		t.Fatalf("jsonDict err=%v", err)
	}
	dict, ok := got.(interpreter.DictType)
	if !ok {
		t.Fatalf("jsonDict 返回类型=%T want DictType", got)
	}
	if v, ok := dict["a"].(float64); !ok || v != 1 {
		t.Fatalf("dict[a]=%T %v want float64(1)", dict["a"], dict["a"])
	}
	if dict["b"] != "x" {
		t.Fatalf("dict[b]=%v want x", dict["b"])
	}
	inner, ok := dict["c"].(interpreter.DictType)
	if !ok || inner["d"] != true {
		t.Fatalf("dict[c]=%T %v", dict["c"], dict["c"])
	}
	arr, ok := dict["e"].([]interpreter.Value)
	if !ok || len(arr) != 2 {
		t.Fatalf("dict[e]=%T %v", dict["e"], dict["e"])
	}
	if v, ok := arr[0].(float64); !ok || v != 1 {
		t.Fatalf("dict[e][0]=%T %v", arr[0], arr[0])
	}
	if m, ok := arr[1].(interpreter.DictType); !ok || m["f"].(float64) != 2 {
		t.Fatalf("dict[e][1]=%T %v", arr[1], arr[1])
	}

	for _, bad := range []interpreter.Value{nil, int64(1), true} {
		if _, err := jsonToDict([]interpreter.Value{bad}); err == nil {
			t.Fatalf("jsonDict(%T) 应返回错误", bad)
		}
	}
	if _, err := jsonToDict([]interpreter.Value{"not json"}); err == nil {
		t.Fatal("jsonDict 非法 json 应返回错误")
	}
	if _, err := jsonToDict([]interpreter.Value{"[1,2]"}); err == nil {
		t.Fatal("jsonDict json 数组应返回错误")
	}
	if _, err := jsonToDict([]interpreter.Value{""}); err == nil {
		t.Fatal("jsonDict 空串应返回错误")
	}
	if _, err := jsonToDict(nil); err == nil {
		t.Fatal("jsonDict 无参数应返回错误")
	}
}

func TestBiXJSONStr(t *testing.T) {
	got, err := jsonStr([]interpreter.Value{interpreter.DictType{"a": int64(1), "b": "x"}})
	if err != nil {
		t.Fatalf("json(DictType) err=%v", err)
	}
	want := `{"a":1,"b":"x"}`
	if got != want {
		t.Fatalf("json(DictType)=%q want %q", got, want)
	}

	got, err = jsonStr([]interpreter.Value{[]interpreter.Value{int64(1), "x"}})
	if err != nil || got != `[1,"x"]` {
		t.Fatalf("json(list)=%v err=%v", got, err)
	}
	if got, err = jsonStr([]interpreter.Value{"hello"}); err != nil || got != `"hello"` {
		t.Fatalf("json(string)=%v err=%v", got, err)
	}
	if got, err = jsonStr([]interpreter.Value{nil}); err != nil || got != "null" {
		t.Fatalf("json(nil)=%v err=%v", got, err)
	}

	if _, err := jsonStr([]interpreter.Value{math.NaN()}); err == nil {
		t.Fatal("json(NaN) 应返回错误")
	}
	if _, err := jsonStr([]interpreter.Value{make(chan int)}); err == nil {
		t.Fatal("json(chan) 应返回错误")
	}
	if _, err := jsonStr(nil); err == nil {
		t.Fatal("json 无参数应返回错误")
	}
	if _, err := jsonStr([]interpreter.Value{1, 2}); err == nil {
		t.Fatal("json 两个参数应返回错误")
	}
}

func TestBiXJSONFind(t *testing.T) {
	js := `{"a":[{"b":1},{"b":2}],"s":"x"}`
	if v, err := jsonFind([]interpreter.Value{js, "a/[0]/b"}); err != nil || v != float64(1) {
		t.Fatalf("jsonFind a/[0]/b: got=%T %v err=%v", v, v, err)
	}
	v, err := jsonFind([]interpreter.Value{js, "a/[0]"})
	if err != nil {
		t.Fatalf("jsonFind a/[0] err=%v", err)
	}
	dict, ok := v.(interpreter.DictType)
	if !ok || dict["b"] != float64(1) {
		t.Fatalf("jsonFind a/[0]=%T %v", v, v)
	}
	if v, err := jsonFind([]interpreter.Value{js, "s"}); err != nil || v != "x" {
		t.Fatalf("jsonFind s: got=%v err=%v", v, err)
	}
	// 不存在的节点返回空字符串
	if v, err := jsonFind([]interpreter.Value{js, "nope"}); err != nil || v != "" {
		t.Fatalf("jsonFind 不存在节点: got=%q err=%v", v, err)
	}

	if _, err := jsonFind([]interpreter.Value{"not json", "a"}); err == nil {
		t.Fatal("jsonFind 非法 json 应返回错误")
	}
	if _, err := jsonFind([]interpreter.Value{"x"}); err == nil {
		t.Fatal("jsonFind 参数不足应返回错误")
	}
	if _, err := jsonFind([]interpreter.Value{int64(1), "a"}); err == nil {
		t.Fatal("jsonFind 第一个参数非字符串应返回错误")
	}
	if _, err := jsonFind([]interpreter.Value{js, int64(1)}); err == nil {
		t.Fatal("jsonFind 第二个参数非字符串应返回错误")
	}
}

func TestBiXJSONIs(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{`{"a":1}`, true},
		{`{"a":{"b":2}}`, true},
		{"", false},
		{"not-json", false},
		{`{"a":`, false},
		// gt.IsJson 只按 map[string]any 反序列化，JSON 数组/标量返回 false
		{`[1,2]`, false},
		{`123`, false},
	}
	for _, tc := range cases {
		got, err := jsonIS([]interpreter.Value{tc.in})
		if err != nil {
			t.Fatalf("jsonIS(%q) err=%v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("jsonIS(%q)=%v want %v", tc.in, got, tc.want)
		}
	}
	if _, err := jsonIS([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("jsonIS(int) 应返回类型错误")
	}
	if _, err := jsonIS(nil); err == nil {
		t.Fatal("jsonIS 无参数应返回错误")
	}
}

func TestBiXJSONSave(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.json")
	if v, err := jsonSave([]interpreter.Value{interpreter.DictType{"a": int64(1)}, p1}); err != nil || v != true {
		t.Fatalf("jsonSave(dict): got=%v err=%v", v, err)
	}
	buf, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("读取 jsonSave 文件失败: %v", err)
	}
	want := "{\n    \"a\": 1\n}"
	if string(buf) != want {
		t.Fatalf("jsonSave 内容=%q want %q", string(buf), want)
	}

	p2 := filepath.Join(dir, "b.json")
	if v, err := jsonSave([]interpreter.Value{`{"a":1}`, p2}); err != nil || v != true {
		t.Fatalf("jsonSave(json str): got=%v err=%v", v, err)
	}
	if buf, err := os.ReadFile(p2); err != nil || string(buf) != want {
		t.Fatalf("jsonSave(json str) 内容=%q err=%v", string(buf), err)
	}

	// 非法 json 字符串：打印错误并返回 false, nil，不写文件
	p3 := filepath.Join(dir, "c.json")
	if v, err := jsonSave([]interpreter.Value{"not json", p3}); err != nil || v != false {
		t.Fatalf("jsonSave(非法字符串): got=%v err=%v", v, err)
	}
	if _, err := os.Stat(p3); err == nil {
		t.Fatal("jsonSave 非法字符串不应写文件")
	}

	// channel 无法 json 序列化 -> error
	if _, err := jsonSave([]interpreter.Value{make(chan int), filepath.Join(dir, "d.json")}); err == nil {
		t.Fatal("jsonSave(chan) 应返回错误")
	}
	if _, err := jsonSave([]interpreter.Value{"{}", int64(1)}); err == nil {
		t.Fatal("jsonSave path 非字符串应返回错误")
	}
	if _, err := jsonSave([]interpreter.Value{"{}"}); err == nil {
		t.Fatal("jsonSave 参数不足应返回错误")
	}
}

func TestBiXPrettyJSON(t *testing.T) {
	got, err := prettyJSON(`{"a":1}`, "  ")
	if err != nil {
		t.Fatalf("prettyJSON err=%v", err)
	}
	if got != "{\n  \"a\": 1\n}" {
		t.Fatalf("prettyJSON=%q", got)
	}
	if _, err := prettyJSON("{bad", "  "); err == nil {
		t.Fatal("prettyJSON 非法输入应返回错误")
	}
	if _, err := prettyJSON(`{"a":1}`, "  "); err != nil {
		t.Fatalf("prettyJSON 合法输入不应报错: %v", err)
	}
	// 额外确认输出是合法 JSON
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("prettyJSON 输出不是合法 json: %v (%q)", err, strings.TrimSpace(got))
	}
}
