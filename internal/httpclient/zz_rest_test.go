package httpclient

// 本文件由 httpclient 测试 Agent 新增（前缀 hcX）。只测 rest.go，使用 httptest 本地服务，
// 不访问真实外网、不启动浏览器。
// 已修复的 P1（见 _coverage/fixes/builtins_httpclient.md）：
//   - head / patch 已改为真实 HEAD / 带 body 的 PATCH（rest.go）
//   - 空 URL 在 Do() 入口直接返回 error，不再 panic
//   - 不支持的方法返回明确错误
// 仍记录的已知缺陷（未修复，P2）：
//   - Stress>0 分支不返回请求结果
//   - 非 2xx 响应体被 gathertool 丢弃
//   - HttpResult.Cookie 字段从不赋值

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gt "github.com/mangenotwork/gathertool"
)

// hcXRecord 记录测试服务端收到的请求信息（所有字段由单个 handler 顺序访问，无并发写）。
type hcXRecord struct {
	mu          sync.Mutex
	Methods     []string
	ContentType string
	Query       url.Values
	Body        string
	HeaderVal   string
	CookieVal   string
}

func (r *hcXRecord) set(req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	ct := req.Header.Get("Content-Type")
	val := req.Header.Get("X-Test")
	cookieVal := ""
	if c, err := req.Cookie("sid"); err == nil {
		cookieVal = c.Value
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Methods = append(r.Methods, req.Method)
	r.ContentType = ct
	r.Query = req.URL.Query()
	r.Body = string(body)
	r.HeaderVal = val
	r.CookieVal = cookieVal
}

func (r *hcXRecord) lastMethod() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.Methods) == 0 {
		return ""
	}
	return r.Methods[len(r.Methods)-1]
}

func (r *hcXRecord) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.Methods)
}

// hcXNewServer 启动一个本地 httptest 服务，把请求信息记录到 rec，
// 并回写 code 与 body；设置 X-Echo 响应头便于断言 HttpResult.Header。
func hcXNewServer(t *testing.T, rec *hcXRecord, code int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.set(r)
		w.Header().Set("X-Echo", "echo-123")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(code)
		if body != "" {
			_, _ = w.Write([]byte(body))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestHcXDoGet(t *testing.T) {
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusOK, "ok-get")
	req := &HttpReq{
		Method: "get",
		Url:    srvURL + "/api/list?x=1&lang=zh",
		Header: gt.Header{"X-Test": "hv-1"},
		Cookie: gt.Cookie{"sid": "s-1"},
	}
	res := req.Do()
	if res == nil {
		t.Fatalf("Do() 返回 nil")
	}
	if res.Error != nil {
		t.Fatalf("Do(GET) 意外错误: %v", res.Error)
	}
	if res.Code != http.StatusOK {
		t.Fatalf("Code = %d, 期望 %d", res.Code, http.StatusOK)
	}
	if string(res.Body) != "ok-get" {
		t.Fatalf("Body = %q, 期望 %q", string(res.Body), "ok-get")
	}
	if res.ReqTime == "" {
		t.Fatalf("ReqTime 为空")
	}
	if !strings.Contains(res.Header, "X-Echo") || !strings.Contains(res.Header, "echo-123") {
		t.Fatalf("Header = %q, 期望包含 X-Echo: echo-123", res.Header)
	}

	if got := rec.lastMethod(); got != http.MethodGet {
		t.Fatalf("服务端收到的方法 = %q, 期望 %q", got, http.MethodGet)
	}
	if got := rec.Query.Get("x"); got != "1" {
		t.Fatalf("query x = %q, 期望 1", got)
	}
	if got := rec.Query.Get("lang"); got != "zh" {
		t.Fatalf("query lang = %q, 期望 zh", got)
	}
	if rec.HeaderVal != "hv-1" {
		t.Fatalf("服务端收到 X-Test = %q, 期望 %q", rec.HeaderVal, "hv-1")
	}
	if rec.CookieVal != "s-1" {
		t.Fatalf("服务端收到 cookie sid = %q, 期望 %q", rec.CookieVal, "s-1")
	}
	// 当前实现不填充 Cookie（Set-Cookie 丢失），记录现状。
	if res.Cookie != "" {
		t.Fatalf("HttpResult.Cookie = %q, 当前实现应始终为空（已知缺陷）", res.Cookie)
	}
}

func TestHcXDoPostJSON(t *testing.T) {
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusCreated, `{"ok":true}`)
	body := []byte(`{"name":"\u4e2d\u6587"}`)
	req := &HttpReq{
		Method: "post",
		Url:    srvURL + "/create",
		Body:   body,
		Ctype:  "application/json",
		Header: gt.Header{"X-Test": "hv-post"},
	}
	res := req.Do()
	if res.Error != nil {
		t.Fatalf("Do(POST) 意外错误: %v", res.Error)
	}
	if res.Code != http.StatusCreated {
		t.Fatalf("Code = %d, 期望 %d", res.Code, http.StatusCreated)
	}
	if string(res.Body) != `{"ok":true}` {
		t.Fatalf("Body = %q, 期望 %q", string(res.Body), `{"ok":true}`)
	}
	if rec.lastMethod() != http.MethodPost {
		t.Fatalf("服务端收到的方法 = %q, 期望 POST", rec.lastMethod())
	}
	if rec.ContentType != "application/json" {
		t.Fatalf("Content-Type = %q, 期望 application/json", rec.ContentType)
	}
	if rec.Body != string(body) {
		t.Fatalf("服务端收到 body = %q, 期望 %q", rec.Body, string(body))
	}
	if rec.HeaderVal != "hv-post" {
		t.Fatalf("服务端收到 X-Test = %q, 期望 hv-post", rec.HeaderVal)
	}
}

func TestHcXDoPostForm(t *testing.T) {
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusOK, "form-ok")
	req := &HttpReq{
		Method: "post",
		Url:    srvURL + "/form",
		Body:   []byte("a=1&b=2"),
		Ctype:  "application/x-www-form-urlencoded",
	}
	res := req.Do()
	if res.Error != nil {
		t.Fatalf("Do(POST form) 意外错误: %v", res.Error)
	}
	if res.Code != http.StatusOK {
		t.Fatalf("Code = %d, 期望 200", res.Code)
	}
	if rec.ContentType != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q", rec.ContentType)
	}
	if rec.Body != "a=1&b=2" {
		t.Fatalf("服务端收到 body = %q, 期望 a=1&b=2", rec.Body)
	}
}

func TestHcXDoPostEmptyContentType(t *testing.T) {
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusOK, "ok")
	req := &HttpReq{
		Method: "post",
		Url:    srvURL + "/empty-ct",
		Body:   []byte("x"),
	}
	res := req.Do()
	if res.Error != nil {
		t.Fatalf("Do(POST 空 Content-Type) 意外错误: %v", res.Error)
	}
	if rec.ContentType == "" {
		t.Fatalf("Content-Type 为空，gathertool 默认应设置 application/json;")
	}
}

func TestHcXDoPutDeleteOptions(t *testing.T) {
	methods := []struct {
		reqMethod string
		wantHTTP  string
	}{
		{"put", http.MethodPut},
		{"delete", http.MethodDelete},
		{"options", http.MethodOptions},
	}
	for _, c := range methods {
		t.Run(c.reqMethod, func(t *testing.T) {
			rec := &hcXRecord{}
			srvURL := hcXNewServer(t, rec, http.StatusOK, "ok-"+c.reqMethod)
			req := &HttpReq{
				Method: c.reqMethod,
				Url:    srvURL + "/m",
				Header: gt.Header{"X-Test": "hv-" + c.reqMethod},
			}
			if c.reqMethod == "put" {
				req.Body = []byte(`{"k":"v"}`)
				req.Ctype = "application/json"
			}
			res := req.Do()
			if res.Error != nil {
				t.Fatalf("Do(%s) 意外错误: %v", c.reqMethod, res.Error)
			}
			if res.Code != http.StatusOK {
				t.Fatalf("Do(%s) Code = %d, 期望 200", c.reqMethod, res.Code)
			}
			if rec.lastMethod() != c.wantHTTP {
				t.Fatalf("服务端收到的方法 = %q, 期望 %q", rec.lastMethod(), c.wantHTTP)
			}
			if rec.HeaderVal != "hv-"+c.reqMethod {
				t.Fatalf("服务端收到 X-Test = %q", rec.HeaderVal)
			}
			if c.reqMethod == "put" && rec.Body != `{"k":"v"}` {
				t.Fatalf("PUT body = %q", rec.Body)
			}
		})
	}
}

func TestHcXDoNon2xxAndEmptyBody(t *testing.T) {
	// 记录当前行为：404/500 等被 gathertool 标记为 "fail" 的状态码不会读取响应体，
	// HttpResult.Body 恒为空（见 findings P2）。
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusNotFound, "not-found-body")
	res := (&HttpReq{Method: "get", Url: srvURL}).Do()
	if res.Error != nil {
		t.Fatalf("Do(404) 意外错误: %v", res.Error)
	}
	if res.Code != http.StatusNotFound {
		t.Fatalf("Code = %d, 期望 404", res.Code)
	}
	if len(res.Body) != 0 {
		t.Fatalf("404 Body = %q, 当前实现应为空（已知缺陷）", string(res.Body))
	}

	// 不在 gathertool.StatusCodeMap 中的状态码会走 default 分支并读取响应体。
	unknownRec := &hcXRecord{}
	unknownURL := hcXNewServer(t, unknownRec, http.StatusTeapot, "teapot-body")
	res418 := (&HttpReq{Method: "get", Url: unknownURL}).Do()
	if res418.Error != nil {
		t.Fatalf("Do(418) 意外错误: %v", res418.Error)
	}
	if res418.Code != http.StatusTeapot {
		t.Fatalf("Code = %d, 期望 418", res418.Code)
	}
	if string(res418.Body) != "teapot-body" {
		t.Fatalf("418 Body = %q, 期望 teapot-body", string(res418.Body))
	}

	emptyRec := &hcXRecord{}
	emptyURL := hcXNewServer(t, emptyRec, http.StatusNoContent, "")
	res204 := (&HttpReq{Method: "get", Url: emptyURL}).Do()
	if res204.Error != nil {
		t.Fatalf("Do(204) 意外错误: %v", res204.Error)
	}
	if res204.Code != http.StatusNoContent {
		t.Fatalf("Code = %d, 期望 204", res204.Code)
	}
	if len(res204.Body) != 0 {
		t.Fatalf("204 Body 长度 = %d, 期望 0", len(res204.Body))
	}
}

func TestHcXDoInvalidURL(t *testing.T) {
	res := (&HttpReq{Method: "get", Url: "://bad url"}).Do()
	if res == nil {
		t.Fatalf("Do(非法 URL) 返回 nil")
	}
	if res.Error == nil {
		t.Fatalf("Do(非法 URL) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(非法 URL) Code = %d, 期望 0", res.Code)
	}
	if res.Body != nil {
		t.Fatalf("Do(非法 URL) Body = %v, 期望 nil", res.Body)
	}
}

func TestHcXDoEmptyURL(t *testing.T) {
	// 空 URL 必须在 Do() 入口返回错误，不能进入 gathertool 触发 panic。
	res := (&HttpReq{Method: "get", Url: ""}).Do()
	if res == nil {
		t.Fatalf("Do(空 URL) 返回 nil")
	}
	if res.Error == nil {
		t.Fatalf("Do(空 URL) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(空 URL) Code = %d, 期望 0", res.Code)
	}
	if res.Body != nil {
		t.Fatalf("Do(空 URL) Body = %v, 期望 nil", res.Body)
	}
}

func TestHcXDoConnectionFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srvURL := srv.URL
	srv.Close()

	res := (&HttpReq{Method: "get", Url: srvURL}).Do()
	if res == nil {
		t.Fatalf("Do(连接失败) 返回 nil")
	}
	if res.Error == nil {
		t.Fatalf("Do(连接失败) 期望 error, 实际 nil")
	}
	if res.Code != 0 {
		t.Fatalf("Do(连接失败) Code = %d, 期望 0", res.Code)
	}
}

func TestHcXDoTimeout(t *testing.T) {
	// gathertool 的超时粒度只有秒（gt.ReqTimeOut 单位为秒），因此这里用阻塞式 handler
	// 让客户端在 1s 客户端超时处返回，避免使用长时间 time.Sleep。
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	req := &HttpReq{
		Method:  "get",
		Url:     srv.URL,
		Timeout: gt.ReqTimeOut(1),
	}
	start := time.Now()
	res := req.Do()
	elapsed := time.Since(start)
	close(release)
	srv.Close()

	if res.Error == nil {
		t.Fatalf("Do(超时) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(超时) Code = %d, 期望 0", res.Code)
	}
	if elapsed < 500*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("Do(超时) 耗时 = %v, 期望约 1s 且在 [500ms, 3s]", elapsed)
	}
}

func TestHcXDoHeadPatch(t *testing.T) {
	headRec := &hcXRecord{}
	headURL := hcXNewServer(t, headRec, http.StatusOK, "head-body")
	headRes := (&HttpReq{Method: "head", Url: headURL + "/head"}).Do()
	if headRes.Error != nil {
		t.Fatalf("Do(head) 意外错误: %v", headRes.Error)
	}
	if headRes.Code != http.StatusOK {
		t.Fatalf("Do(head) Code = %d, 期望 200", headRes.Code)
	}
	if headRec.lastMethod() != http.MethodHead {
		t.Fatalf("Do(head) 服务端收到方法 = %q, 期望 HEAD", headRec.lastMethod())
	}
	if len(headRes.Body) != 0 {
		t.Fatalf("Do(head) Body = %q, HEAD 语义应无 body", string(headRes.Body))
	}

	patchRec := &hcXRecord{}
	patchURL := hcXNewServer(t, patchRec, http.StatusOK, "patch-body")
	patchRes := (&HttpReq{
		Method: "patch",
		Url:    patchURL + "/patch",
		Body:   []byte(`{"p":1}`),
		Ctype:  "application/json",
	}).Do()
	if patchRes.Error != nil {
		t.Fatalf("Do(patch) 意外错误: %v", patchRes.Error)
	}
	if patchRes.Code != http.StatusOK {
		t.Fatalf("Do(patch) Code = %d, 期望 200", patchRes.Code)
	}
	if patchRec.lastMethod() != http.MethodPatch {
		t.Fatalf("Do(patch) 服务端收到方法 = %q, 期望 PATCH", patchRec.lastMethod())
	}
	if patchRec.Body != `{"p":1}` {
		t.Fatalf("Do(patch) 服务端收到 body = %q, 期望 PATCH body", patchRec.Body)
	}
	if patchRec.ContentType != "application/json" {
		t.Fatalf("Do(patch) Content-Type = %q, 期望 application/json", patchRec.ContentType)
	}
}

func TestHcXDoPatchConnectionFailure(t *testing.T) {
	// gt.Request 只在构造请求失败时返回 error，网络错误记录在 ctx.Err 上；
	// Do() 必须把 ctx.Err 转成 HttpResult.Error，而不是返回一个 code=0 的空结果。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srvURL := srv.URL
	srv.Close()

	res := (&HttpReq{
		Method: "patch",
		Url:    srvURL + "/patch-fail",
		Body:   []byte(`{"p":1}`),
		Ctype:  "application/json",
	}).Do()
	if res == nil {
		t.Fatalf("Do(patch 连接失败) 返回 nil")
	}
	if res.Error == nil {
		t.Fatalf("Do(patch 连接失败) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(patch 连接失败) Code = %d, 期望 0", res.Code)
	}
}

func TestHcXDoUnsupportedMethod(t *testing.T) {
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusOK, "whatever")
	res := (&HttpReq{Method: "GET", Url: srvURL}).Do()
	if res.Error == nil {
		t.Fatalf("Do(大写 GET) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(大写 GET) Code = %d, 期望 0", res.Code)
	}
	if rec.count() != 0 {
		t.Fatalf("Do(大写 GET) 不应发出请求, 服务端收到 %d 次", rec.count())
	}

	res2 := (&HttpReq{Method: "trace", Url: srvURL}).Do()
	if res2.Error == nil {
		t.Fatalf("Do(trace) 期望 error, 实际 nil")
	}
	if res2.Code != 0 {
		t.Fatalf("Do(trace) Code = %d, 期望 0", res2.Code)
	}
}

func TestHcXDoStress(t *testing.T) {
	var hits int64
	methodCh := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methodCh <- r.Method
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("stress-ok"))
	}))
	t.Cleanup(srv.Close)

	res := (&HttpReq{Method: "get", Url: srv.URL, Stress: 1}).Do()
	if res.Error == nil {
		t.Fatalf("Do(Stress=1) 当前实现应返回 error（没有请求成功）, 实际 nil")
	}
	if res.Code != 0 {
		t.Fatalf("Do(Stress=1) Code = %d, 期望 0", res.Code)
	}
	if atomic.LoadInt64(&hits) < 1 {
		t.Fatalf("Do(Stress=1) 实际未发出请求, hits=%d", hits)
	}
	if got := <-methodCh; got != http.MethodGet {
		t.Fatalf("Stress 服务端收到方法 = %q, 期望 GET", got)
	}
}

func TestHcXDoProxy(t *testing.T) {
	// 覆盖 Proxy 参数分支：指向本机一个已关闭的端口，代理连接会立即失败。
	res := (&HttpReq{
		Method: "get",
		Url:    "http://127.0.0.1:1/proxied",
		Proxy:  gt.ProxyUrl("http://127.0.0.1:1"),
	}).Do()
	if res == nil {
		t.Fatalf("Do(代理不可用) 返回 nil")
	}
	if res.Error == nil {
		t.Fatalf("Do(代理不可用) 期望 error, 实际 nil (Code=%d)", res.Code)
	}
	if res.Code != 0 {
		t.Fatalf("Do(代理不可用) Code = %d, 期望 0", res.Code)
	}
}

func TestHcXDoJSONBodyEcho(t *testing.T) {
	// 校验 json body 经过服务端解析后与原始语义一致（避免直接比较字节）。
	rec := &hcXRecord{}
	srvURL := hcXNewServer(t, rec, http.StatusOK, `{"received":true}`)
	req := &HttpReq{
		Method: "post",
		Url:    srvURL + "/json",
		Body:   []byte(`{"n":1,"s":"v"}`),
		Ctype:  "application/json; charset=UTF-8",
	}
	res := req.Do()
	if res.Error != nil {
		t.Fatalf("Do(POST json) 意外错误: %v", res.Error)
	}
	var got map[string]interface{}
	if err := json.Unmarshal([]byte(rec.Body), &got); err != nil {
		t.Fatalf("服务端收到 body 不是合法 json: %v (body=%q)", err, rec.Body)
	}
	if fmt.Sprint(got["n"]) != "1" || fmt.Sprint(got["s"]) != "v" {
		t.Fatalf("服务端解析 body = %v", got)
	}
	if res.Code != http.StatusOK {
		t.Fatalf("Code = %d", res.Code)
	}
}
