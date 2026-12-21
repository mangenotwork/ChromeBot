package builtins

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/interpreter"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type biXHTTPRecorder struct {
	mu     sync.Mutex
	method string
	path   string
	query  string
	body   string
	header http.Header
}

func (r *biXHTTPRecorder) snapshot() (string, string, string, string, http.Header) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := make(http.Header)
	for k, v := range r.header {
		h[k] = append([]string(nil), v...)
	}
	return r.method, r.path, r.query, r.body, h
}

func biXNewInterp(t *testing.T) *interpreter.Interpreter {
	t.Helper()
	old := interpreter.IsREPL
	interpreter.IsREPL = true
	t.Cleanup(func() { interpreter.IsREPL = old })
	interp := interpreter.NewInterpreter()
	RegisterBuiltins(interp)
	return interp
}

func biXHTTPFunc(t *testing.T, interp *interpreter.Interpreter) interpreter.Function {
	t.Helper()
	fn, ok := interp.Global().GetFunc("http")
	if !ok {
		t.Fatal("http 未注册")
	}
	return fn
}

func biXHTTPGetVar(t *testing.T, interp *interpreter.Interpreter, name string) interpreter.DictType {
	t.Helper()
	v, ok := interp.Global().GetVar(name)
	if !ok {
		t.Fatalf("变量 %s 未写入", name)
	}
	dict, ok := v.(interpreter.DictType)
	if !ok {
		t.Fatalf("变量 %s 类型=%T want DictType", name, v)
	}
	return dict
}

func TestBiXHTTPRequests(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHTTPFunc(t, interp)

	rec := &biXHTTPRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec.mu.Lock()
		rec.method = r.Method
		rec.path = r.URL.Path
		rec.query = r.URL.RawQuery
		rec.body = string(body)
		rec.header = r.Header.Clone()
		rec.mu.Unlock()
		if r.URL.Path == "/slow" {
			time.Sleep(2 * time.Second)
		}
		w.Header().Set("X-Resp", "yes")
		w.WriteHeader(201)
		_, _ = w.Write([]byte("resp-body"))
	}))
	defer srv.Close()

	t.Run("get 带 header/cookie/ctype/to", func(t *testing.T) {
		args := map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/get?x=1",
			"header": interpreter.DictType{"X-Test": "abc"},
			"cookie": "a=b",
			"ctype":  "text/plain",
			"to":     "biXGetRes",
		}
		if _, err := fn([]interpreter.Value{args}); err != nil {
			t.Fatalf("http get err=%v", err)
		}
		dict := biXHTTPGetVar(t, interp, "biXGetRes")
		if dict["code"] != 201 {
			t.Fatalf("get code=%v want 201", dict["code"])
		}
		if dict["body"] != "resp-body" {
			t.Fatalf("get body=%v", dict["body"])
		}
		if s, ok := dict["header"].(string); !ok || !strings.Contains(s, "X-Resp") {
			t.Fatalf("get header=%T %v", dict["header"], dict["header"])
		}
		if _, ok := dict["req_time"].(string); !ok {
			t.Fatalf("get req_time=%T", dict["req_time"])
		}
		method, path, query, _, header := rec.snapshot()
		if method != "GET" || path != "/get" || query != "x=1" {
			t.Fatalf("服务端收到 %s %s?%s", method, path, query)
		}
		if header.Get("X-Test") != "abc" {
			t.Fatalf("X-Test=%q", header.Get("X-Test"))
		}
		if !strings.Contains(header.Get("Cookie"), "a=b") {
			t.Fatalf("Cookie=%q", header.Get("Cookie"))
		}
	})

	t.Run("post json body 与 header json 字符串", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "post",
			"url":    srv.URL + "/post",
			"body":   "hello",
			"ctype":  "application/json",
			"header": `{"X-H":"v"}`,
			"to":     "biXPostRes",
		}}); err != nil {
			t.Fatalf("http post err=%v", err)
		}
		dict := biXHTTPGetVar(t, interp, "biXPostRes")
		if dict["code"] != 201 || dict["body"] != "resp-body" {
			t.Fatalf("post 返回=%v", dict)
		}
		method, path, _, body, header := rec.snapshot()
		if method != "POST" || path != "/post" || body != "hello" {
			t.Fatalf("post 服务端收到 %s %s body=%q", method, path, body)
		}
		if header.Get("Content-Type") != "application/json" || header.Get("X-H") != "v" {
			t.Fatalf("post header=%v", header)
		}
	})

	t.Run("put 使用 ast.String 参数", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "put",
			"url":    &ast.String{Value: srv.URL + "/put"},
			"body":   &ast.String{Value: `{"k":1}`},
			"ctype":  &ast.String{Value: "application/json"},
			"cookie": &ast.String{Value: "p=q"},
			"to":     "biXPutRes",
		}}); err != nil {
			t.Fatalf("http put err=%v", err)
		}
		dict := biXHTTPGetVar(t, interp, "biXPutRes")
		if dict["code"] != 201 {
			t.Fatalf("put code=%v", dict["code"])
		}
		method, path, _, body, header := rec.snapshot()
		if method != "PUT" || path != "/put" || body != `{"k":1}` {
			t.Fatalf("put 服务端收到 %s %s body=%q", method, path, body)
		}
		if !strings.Contains(header.Get("Cookie"), "p=q") {
			t.Fatalf("put Cookie=%q", header.Get("Cookie"))
		}
	})

	t.Run("delete", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "delete",
			"url":    srv.URL + "/del",
			"to":     "biXDelRes",
		}}); err != nil {
			t.Fatalf("http delete err=%v", err)
		}
		if dict := biXHTTPGetVar(t, interp, "biXDelRes"); dict["code"] != 201 {
			t.Fatalf("delete code=%v", dict["code"])
		}
		if method, path, _, _, _ := rec.snapshot(); method != "DELETE" || path != "/del" {
			t.Fatalf("delete 服务端收到 %s %s", method, path)
		}
	})

	t.Run("options", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "options",
			"url":    srv.URL + "/opt",
			"to":     "biXOptRes",
		}}); err != nil {
			t.Fatalf("http options err=%v", err)
		}
		if dict := biXHTTPGetVar(t, interp, "biXOptRes"); dict["code"] != 201 {
			t.Fatalf("options code=%v", dict["code"])
		}
		if method, path, _, _, _ := rec.snapshot(); method != "OPTIONS" || path != "/opt" {
			t.Fatalf("options 服务端收到 %s %s", method, path)
		}
	})

	for _, m := range []string{"head", "patch"} {
		t.Run(m+" 使用真实方法", func(t *testing.T) {
			varName := "biXRes_" + m
			args := map[string]interpreter.Value{
				"method": m,
				"url":    srv.URL + "/real-" + m,
				"to":     varName,
			}
			if m == "patch" {
				args["body"] = `{"p":1}`
				args["ctype"] = "application/json"
			}
			if _, err := fn([]interpreter.Value{args}); err != nil {
				t.Fatalf("http %s err=%v", m, err)
			}
			if dict := biXHTTPGetVar(t, interp, varName); dict["code"] != 201 {
				t.Fatalf("%s code=%v", m, dict["code"])
			}
			method, _, _, body, _ := rec.snapshot()
			if method != strings.ToUpper(m) {
				t.Fatalf("%s 实际方法=%s want %s", m, method, strings.ToUpper(m))
			}
			if m == "patch" && body != `{"p":1}` {
				t.Fatalf("patch 服务端收到 body=%q", body)
			}
		})
	}

	t.Run("body 字典/列表 自动 json", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "post",
			"url":    srv.URL + "/jsonbody",
			"body":   interpreter.DictType{"a": int64(1)},
			"ctype":  "application/json",
		}}); err != nil {
			t.Fatalf("http body dict err=%v", err)
		}
		_, _, _, body, _ := rec.snapshot()
		if !strings.Contains(body, `"a"`) {
			t.Fatalf("body dict 序列化=%q", body)
		}

		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "post",
			"url":    srv.URL + "/jsonlist",
			"body":   []interpreter.Value{"a", int64(2)},
			"ctype":  "application/json",
		}}); err != nil {
			t.Fatalf("http body list err=%v", err)
		}
		_, _, _, body, _ = rec.snapshot()
		if !strings.Contains(body, `"a"`) || !strings.Contains(body, "2") {
			t.Fatalf("body list 序列化=%q", body)
		}
	})

	t.Run("cookie 字典与列表", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/cookie-dict",
			"cookie": interpreter.DictType{"c1": "v1"},
		}}); err != nil {
			t.Fatalf("cookie dict err=%v", err)
		}
		_, _, _, _, header := rec.snapshot()
		if !strings.Contains(header.Get("Cookie"), "c1=v1") {
			t.Fatalf("cookie dict header=%q", header.Get("Cookie"))
		}

		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/cookie-list",
			"cookie": []interpreter.Value{"c2=v2", "c3=v3"},
		}}); err != nil {
			t.Fatalf("cookie list err=%v", err)
		}
		_, _, _, _, header = rec.snapshot()
		if !strings.Contains(header.Get("Cookie"), "c2=v2") || !strings.Contains(header.Get("Cookie"), "c3=v3") {
			t.Fatalf("cookie list header=%q", header.Get("Cookie"))
		}

		// 列表元素缺少 '=' -> ErrorMessage 后返回 nil, nil
		if v, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/cookie-bad",
			"cookie": []interpreter.Value{"bad"},
		}}); err != nil || v != nil {
			t.Fatalf("cookie 非法列表: got=%v err=%v", v, err)
		}
	})

	t.Run("timeout 各类型", func(t *testing.T) {
		cases := []struct {
			name string
			val  interpreter.Value
		}{
			{"string", "5"},
			{"astString", &ast.String{Value: "5"}},
			{"int64", int64(5)},
			{"astInteger", &ast.Integer{Value: 5}},
			{"float64", float64(5)},
		}
		for _, tc := range cases {
			varName := "biXTimeout_" + tc.name
			args := map[string]interpreter.Value{
				"method":  "get",
				"url":     srv.URL + "/timeout-" + tc.name,
				"timeout": tc.val,
				"to":      varName,
			}
			if _, err := fn([]interpreter.Value{args}); err != nil {
				t.Fatalf("timeout %s err=%v", tc.name, err)
			}
			if dict := biXHTTPGetVar(t, interp, varName); dict["code"] != 201 {
				t.Fatalf("timeout %s code=%v", tc.name, dict["code"])
			}
		}
	})

	t.Run("save 响应到文件", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "resp.bin")
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/save",
			"save":   path,
		}}); err != nil {
			t.Fatalf("http save err=%v", err)
		}
		buf, err := os.ReadFile(path)
		if err != nil || string(buf) != "resp-body" {
			t.Fatalf("save 内容=%q err=%v", string(buf), err)
		}
	})

	t.Run("错误 URL / 超时 / 代理", func(t *testing.T) {
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    "http://127.0.0.1:1/nope",
			"to":     "biXErrRes",
		}}); err != nil {
			t.Fatalf("错误 URL 不应返回 err: %v", err)
		}
		dict := biXHTTPGetVar(t, interp, "biXErrRes")
		if dict["code"] != 0 {
			t.Fatalf("错误 URL code=%v want 0", dict["code"])
		}
		if s, ok := dict["err"].(string); !ok || s == "" {
			t.Fatalf("错误 URL 未记录 err: %v", dict["err"])
		}

		start := time.Now()
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method":  "get",
			"url":     srv.URL + "/slow",
			"timeout": int64(1),
			"to":      "biXSlowRes",
		}}); err != nil {
			t.Fatalf("超时请求不应返回 err: %v", err)
		}
		if elapsed := time.Since(start); elapsed < 900*time.Millisecond || elapsed > 3*time.Second {
			t.Fatalf("超时请求耗时=%v", elapsed)
		}
		dict = biXHTTPGetVar(t, interp, "biXSlowRes")
		if dict["code"] != 0 {
			t.Fatalf("超时请求 code=%v want 0", dict["code"])
		}

		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"url":    srv.URL + "/proxy",
			"proxy":  "http://127.0.0.1:1",
			"to":     "biXProxyRes",
		}}); err != nil {
			t.Fatalf("代理请求不应返回 err: %v", err)
		}
		if dict := biXHTTPGetVar(t, interp, "biXProxyRes"); dict["code"] != 0 {
			t.Fatalf("代理请求 code=%v want 0", dict["code"])
		}
	})

	t.Run("缺 url 返回 error", func(t *testing.T) {
		// 缺少 url 时在 http 入口返回 error，不再让 gathertool.Get("") panic 杀进程。
		if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
			"method": "get",
			"to":     "biXNoURLRes",
		}}); err == nil {
			t.Fatal("http 缺 url 应返回 error")
		}
	})
}

func TestBiXHTTPParamValidation(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHTTPFunc(t, interp)
	url := "http://127.0.0.1:1/x"

	cases := []struct {
		name string
		args map[string]interpreter.Value
	}{
		{"body 非字符串/非字典列表", map[string]interpreter.Value{"method": "post", "url": url, "body": int64(1)}},
		{"header 非字符串/字典", map[string]interpreter.Value{"method": "get", "url": url, "header": true}},
		{"ctype 非字符串", map[string]interpreter.Value{"method": "post", "url": url, "ctype": int64(1)}},
		{"cookie 非字符串/字典/列表", map[string]interpreter.Value{"method": "get", "url": url, "cookie": int64(1)}},
		{"timeout 非数值/字符串", map[string]interpreter.Value{"method": "get", "url": url, "timeout": true}},
		{"proxy 非字符串", map[string]interpreter.Value{"method": "get", "url": url, "proxy": int64(1)}},
		{"stress 非字符串/整数", map[string]interpreter.Value{"method": "get", "url": url, "stress": int64(2)}},
		{"save 非字符串", map[string]interpreter.Value{"method": "get", "url": url, "save": int64(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := fn([]interpreter.Value{tc.args})
			if err != nil {
				t.Fatalf("%s 不应返回 error: %v", tc.name, err)
			}
			if v != nil {
				t.Fatalf("%s 返回值=%v want nil", tc.name, v)
			}
		})
	}

	// header json 字符串解析失败时只打印，请求仍继续（但 url 不可达 -> code 0）
	if _, err := fn([]interpreter.Value{map[string]interpreter.Value{
		"method": "get", "url": url, "header": "{bad json", "to": "biXBadHeaderRes",
	}}); err != nil {
		t.Fatalf("非法 header 字符串不应返回 err: %v", err)
	}
	if dict := biXHTTPGetVar(t, interp, "biXBadHeaderRes"); dict["code"] != 0 {
		t.Fatalf("非法 header 请求 code=%v", dict["code"])
	}

	// 入口必填参数校验：这些情况必须返回 error，不能 panic。
	requiredErrCases := []struct {
		name string
		args []interpreter.Value
	}{
		{"http args[0] 非 map", []interpreter.Value{int64(1)}},
		{"http 无参数", nil},
		{"http 缺 method", []interpreter.Value{map[string]interpreter.Value{"url": url}}},
		{"http method 非字符串", []interpreter.Value{map[string]interpreter.Value{"method": int64(1), "url": url}}},
		{"http method 为空", []interpreter.Value{map[string]interpreter.Value{"method": "", "url": url}}},
		{"http 缺 url", []interpreter.Value{map[string]interpreter.Value{"method": "get"}}},
		{"http url 非字符串", []interpreter.Value{map[string]interpreter.Value{"method": "get", "url": int64(1)}}},
		{"http url 为空字符串", []interpreter.Value{map[string]interpreter.Value{"method": "get", "url": "   "}}},
	}
	for _, tc := range requiredErrCases {
		t.Run(tc.name, func(t *testing.T) {
			v, err := fn(tc.args)
			if err == nil {
				t.Fatalf("%s 应返回 error, 实际 nil (v=%v)", tc.name, v)
			}
			if v != nil {
				t.Fatalf("%s 返回值=%v want nil", tc.name, v)
			}
		})
	}
}
