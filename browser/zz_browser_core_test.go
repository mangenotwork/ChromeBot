package browser

// zz_browser_core_test.go: fake-CDP harness (prefix brX) + tests for the
// hand written chrome_*.go core.  No real Chrome, no network beyond a
// httptest server on 127.0.0.1, no dialogs.
//
// The harness extends the hpX prototype: /json/list entries carry
// url/type/title/webSocketDebuggerUrl (required by getAllTabData, whose
// unguarded type assertions panic when the keys are missing), and the
// websocket echo can be made silent / can return per-method payloads.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/html"
)

var brXUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type brXFakeCDP struct {
	srv    *httptest.Server
	wsBase string

	mu          sync.Mutex
	silent      bool
	listBody    string
	versionBody string
	tabs        []map[string]any
	hook        func(method string) map[string]any
	errorFor    map[string]string
	methods     map[string]int
}

func brXDefaultTabs(wsBase string) []map[string]any {
	return []map[string]any{
		{
			"id":                   "t1",
			"title":                "fake-tab",
			"url":                  "https://fake.local/t1",
			"type":                 "page",
			"webSocketDebuggerUrl": wsBase + "/devtools/page/t1",
		},
	}
}

func brXTab(wsBase, id, title string) map[string]any {
	return map[string]any{
		"id":                   id,
		"title":                title,
		"url":                  "https://fake.local/" + id,
		"type":                 "page",
		"webSocketDebuggerUrl": wsBase + "/devtools/page/" + id,
	}
}

func brXStartFake(t *testing.T) *brXFakeCDP {
	t.Helper()
	f := &brXFakeCDP{methods: map[string]int{}}
	mux := http.NewServeMux()

	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		vb := f.versionBody
		f.mu.Unlock()
		if vb == "" {
			vb = fmt.Sprintf(`{"webSocketDebuggerUrl":%q}`, f.wsBase+"/browser")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(vb))
	})

	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		lb := f.listBody
		tabs := f.tabs
		f.mu.Unlock()
		if lb != "" {
			_, _ = w.Write([]byte(lb))
			return
		}
		if tabs == nil {
			tabs = brXDefaultTabs(f.wsBase)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tabs)
	})

	echo := func(w http.ResponseWriter, r *http.Request) {
		c, err := brXUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			for {
				_, msg, err := c.ReadMessage()
				if err != nil {
					return
				}
				var req struct {
					ID     int    `json:"id"`
					Method string `json:"method"`
				}
				_ = json.Unmarshal(msg, &req)

				f.mu.Lock()
				f.methods[req.Method]++
				silent := f.silent
				hook := f.hook
				errMsg := ""
				if f.errorFor != nil {
					errMsg = f.errorFor[req.Method]
				}
				f.mu.Unlock()

				if silent {
					continue
				}

				resp := map[string]any{"id": req.ID, "sessionId": "sess1"}
				if errMsg != "" {
					resp["error"] = map[string]any{"code": -1, "message": errMsg}
				} else {
					res := map[string]any{"enabled": true, "value": "fake", "sessionId": "sess1"}
					if hook != nil {
						if hr := hook(req.Method); hr != nil {
							res = hr
						}
					}
					resp["result"] = res
				}
				b, _ := json.Marshal(resp)
				if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
					return
				}
			}
		}()
	}
	mux.HandleFunc("/browser", echo)
	mux.HandleFunc("/devtools/page/", echo)

	srv := httptest.NewServer(mux)
	f.srv = srv
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("brXStartFake: parse httptest url: %v", err)
	}
	f.wsBase = "ws://" + u.Host
	t.Cleanup(srv.Close)
	return f
}

func (f *brXFakeCDP) port(t *testing.T) int {
	t.Helper()
	u, err := url.Parse(f.srv.URL)
	if err != nil {
		t.Fatalf("brXFakeCDP.port: parse url: %v", err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("brXFakeCDP.port: bad port %q: %v", u.Port(), err)
	}
	return p
}

func (f *brXFakeCDP) setSilent(v bool) {
	f.mu.Lock()
	f.silent = v
	f.mu.Unlock()
}

func (f *brXFakeCDP) setTabs(tabs []map[string]any) {
	f.mu.Lock()
	f.tabs = tabs
	f.mu.Unlock()
}

func (f *brXFakeCDP) setListBody(s string) {
	f.mu.Lock()
	f.listBody = s
	f.mu.Unlock()
}

func (f *brXFakeCDP) setVersionBody(s string) {
	f.mu.Lock()
	f.versionBody = s
	f.mu.Unlock()
}

func (f *brXFakeCDP) setHook(h func(string) map[string]any) {
	f.mu.Lock()
	f.hook = h
	f.mu.Unlock()
}

func (f *brXFakeCDP) setErrorFor(method, msg string) {
	f.mu.Lock()
	if f.errorFor == nil {
		f.errorFor = map[string]string{}
	}
	f.errorFor[method] = msg
	f.mu.Unlock()
}

func (f *brXFakeCDP) methodCount(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.methods[method]
}

func brXDrain() {
	for {
		select {
		case <-messageQueue:
		default:
			return
		}
	}
}

// brXSetup installs a fake-backed global chromeInstance and restores all
// package global state at test cleanup. withTab additionally dials the fake
// tab websocket (which starts the messageQueue reader goroutine).
func brXSetup(t *testing.T, f *brXFakeCDP, withTab bool) *ChromeProcess {
	t.Helper()
	brXDrain()
	hpXResetGlobals(t)
	inst := &ChromeProcess{
		Port:           f.port(t),
		NextID:         brXUniqueIDBase(),
		NowTabTargetId: "t1",
		NowTabWSUrl:    f.wsBase + "/devtools/page/t1",
	}
	chromeInstance = inst
	isInitialized = true
	if withTab {
		conn, err := ConnTab()
		if err != nil {
			t.Fatalf("brXSetup: ConnTab err = %v", err)
		}
		inst.setNowTabWS(conn)
	}
	return inst
}

// brXArmLoadEvent replaces the global load-event channel with a buffered one
// that already holds one event, so Click/OpenUrl do not have to wait 6s.
func brXArmLoadEvent(t *testing.T) {
	t.Helper()
	old := NowPageLoadEventFired
	NowPageLoadEventFired = make(chan string, 1)
	NowPageLoadEventFired <- "sess1"
	t.Cleanup(func() { NowPageLoadEventFired = old })
}

func brXCloseTabConn(inst *ChromeProcess) {
	if inst != nil && inst.nowTabWS() != nil {
		_ = inst.nowTabWS().Close()
	}
}

func brXFindTag(n *DOMNode, tag string) *DOMNode {
	if n == nil {
		return nil
	}
	if n.Type == html.ElementNode && n.TagName == tag {
		return n
	}
	for _, c := range n.Children {
		if got := brXFindTag(c, tag); got != nil {
			return got
		}
	}
	return nil
}

func brXFindType(n *DOMNode, typ html.NodeType) *DOMNode {
	if n == nil {
		return nil
	}
	if n.Type == typ {
		return n
	}
	for _, c := range n.Children {
		if got := brXFindType(c, typ); got != nil {
			return got
		}
	}
	return nil
}

func TestBrXRemoveNodeSuffix(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"/", "/"},
		{"/html[1]/body[1]/button[1]", "/html[1]/body[1]/button[1]"},
		{"/html[1]/body[1]/button[1]/text()[1]", "/html[1]/body[1]/button[1]"},
		{"/html[1]/body[1]/div[1]/comment()[1]", "/html[1]/body[1]/div[1]"},
		{"/html[1]/body[1]/div[1]/*[1]", "/html[1]/body[1]/div[1]"},
		{"/html[1]/body[1]/div[1]/text()[2]/comment()[1]", "/html[1]/body[1]/div[1]"},
		{"/text()[1]", "/"},
		{"text()[1]", "text()[1]"},
	}
	for _, c := range cases {
		got := RemoveNodeSuffix(c.in)
		if got != c.want {
			t.Fatalf("RemoveNodeSuffix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestBrXHtmlDecode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"<p>&lt;x&gt; \\u4e2d</p>", "<p><x> \u4e2d</p>"},
		{"\\U0001F600", "\U0001F600"},
		{"\\uZZZZ", "\\uZZZZ"},
		{"\\u12", "\\u12"},
		{"plain", "plain"},
		{"\\U0000006", "\\U0000006"},
	}
	for _, c := range cases {
		got, err := decodeUnicodeInHTML(c.in)
		if err != nil {
			t.Fatalf("decodeUnicodeInHTML(%q) err = %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("decodeUnicodeInHTML(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// decodeHTMLWithUnicode is the same helper, exercised directly.
	if got, err := decodeHTMLWithUnicode("&amp;"); err != nil || got != "&" {
		t.Fatalf("decodeHTMLWithUnicode(&amp;) = %q, %v", got, err)
	}
}

func TestBrXDemoDOM(t *testing.T) {
	htmlText := `<html><body><div id="a"><p class="x">hi</p><!--cc--></div></body></html>`
	root, err := ParseHTMLToDOM(htmlText)
	if err != nil {
		t.Fatalf("ParseHTMLToDOM err = %v", err)
	}
	if root.Type != html.DocumentNode || root.XPath != "/" {
		t.Fatalf("root = %+v, want DocumentNode with XPath /", root)
	}
	p := brXFindTag(root, "p")
	if p == nil || p.XPath != "/html[1]/body[1]/div[1]/p[1]" {
		t.Fatalf("p XPath = %v", p)
	}
	if p.Attributes["class"] != "x" {
		t.Fatalf("p class attr = %q", p.Attributes["class"])
	}
	comment := brXFindType(root, html.CommentNode)
	if comment == nil || comment.Content != "cc" || !strings.Contains(comment.XPath, "comment()[1]") {
		t.Fatalf("comment node = %+v", comment)
	}

	PrintDOM(root, 0)
	PrintDOM(nil, 0)

	if got := buildXPath("", nil); got != "/" {
		t.Fatalf("buildXPath(nil) = %q", got)
	}
	if got := convertToDOMNode(nil, ""); got != nil {
		t.Fatalf("convertToDOMNode(nil) = %+v", got)
	}
	if !isWhitespaceTextNode(&html.Node{Type: html.TextNode, Data: "  \n"}) {
		t.Fatalf("whitespace text node not detected")
	}
	if isWhitespaceTextNode(&html.Node{Type: html.TextNode, Data: "x"}) {
		t.Fatalf("non whitespace text node detected as whitespace")
	}
	if isWhitespaceTextNode(&html.Node{Type: html.ElementNode, Data: "p"}) {
		t.Fatalf("element node detected as whitespace text")
	}

	textXPath := MatchContentDOM(root, "hi")
	if !strings.HasSuffix(textXPath, "text()[1]") {
		t.Fatalf("MatchContentDOM(root, hi) = %q", textXPath)
	}
	if got := MatchContentDOM(nil, "hi"); got != "" {
		t.Fatalf("MatchContentDOM(nil) = %q", got)
	}
	// Fixed: the recursive call result is now propagated, so nested matches are found.
	if got := MatchContentPrintDOM(root, "hi"); got == "" || !strings.HasSuffix(got, "text()[1]") {
		t.Fatalf("MatchContentPrintDOM(root, hi) = %q, want nested text xpath", got)
	}

	wsRoot, err := ParseHTMLToDOM(`<html><body>   </body></html>`)
	if err != nil {
		t.Fatalf("ParseHTMLToDOM(whitespace) err = %v", err)
	}
	body := brXFindTag(wsRoot, "body")
	if body == nil || len(body.Children) != 0 {
		t.Fatalf("body children = %v, want empty", body)
	}
}

func TestBrXDemoMatch(t *testing.T) {
	dom := `<html><body><p>x</p></body></html>`
	ShowDemoTree(dom)
	ShowDemoTree("")

	// Fixed: MatchDemoContent now returns the nested text xpath instead of "".
	if got := MatchDemoContent(dom, "x"); got == "" || !strings.Contains(got, "/p[1]/text()[1]") {
		t.Fatalf("MatchDemoContent = %q, want nested xpath containing /p[1]/text()[1]", got)
	}
	btn := `<html><body><button>submit</button></body></html>`
	if got := MatchDemoContentOP(btn, "submit"); got != "/html[1]/body[1]/button[1]" {
		t.Fatalf("MatchDemoContentOP = %q", got)
	}
	if got := MatchDemoContentOP(btn, "missing"); got != "" {
		t.Fatalf("MatchDemoContentOP(missing) = %q", got)
	}

	cases := []struct {
		name string
		html string
		want string
	}{
		{"input", `<html><body><input type="text" name="q"></body></html>`, "/input"},
		{"textarea", `<html><body><textarea name="t"></textarea></body></html>`, "/textarea"},
		{"hidden", `<html><body><input type="hidden" name="h"></body></html>`, ""},
		{"display-none", `<html><body><input style="display:none" name="h"></body></html>`, ""},
		{"submit", `<html><body><input type="submit"></body></html>`, ""},
		{"none", `<html><body><div>no input</div></body></html>`, ""},
		// Doc says inputs that already have a value are excluded; the
		// implementation never looks at the value attribute.
		{"documented-value-exclusion", `<html><body><input type="text" value="filled"></body></html>`, "/input"},
	}
	for _, c := range cases {
		got := GetInputFirstXpath(c.html)
		if c.want == "" {
			if got != "" {
				t.Fatalf("%s: GetInputFirstXpath = %q, want empty", c.name, got)
			}
		} else if !strings.Contains(got, c.want) {
			t.Fatalf("%s: GetInputFirstXpath = %q, want contains %q", c.name, got, c.want)
		}
	}
	list := make([]string, 0)
	MatchInput(nil, &list)
	if len(list) != 0 {
		t.Fatalf("MatchInput(nil) appended %v", list)
	}
}

func TestBrXDevice(t *testing.T) {
	if len(chromeDevice) < 20 {
		t.Fatalf("chromeDevice entries = %d, want >= 20", len(chromeDevice))
	}
	for name, d := range chromeDevice {
		if !strings.HasPrefix(d.userAgent, "--user-agent=") {
			t.Fatalf("device %q userAgent = %q", name, d.userAgent)
		}
		if !strings.HasPrefix(d.windowSize, "--window-size=") || !strings.Contains(d.windowSize, ",") {
			t.Fatalf("device %q windowSize = %q", name, d.windowSize)
		}
	}
	if chromeDevice["iphone"].windowSize != "--window-size=430,932" {
		t.Fatalf("iphone windowSize = %q", chromeDevice["iphone"].windowSize)
	}
}

func TestBrXBinFind(t *testing.T) {
	t.Run("decode-wmi", func(t *testing.T) {
		u16 := []byte{0xFF, 0xFE, 'C', 0, 'h', 0, 'r', 0, 'o', 0, 'm', 0, 'e', 0}
		if got := decodeWMIOutput(u16); got != "Chrome" {
			t.Fatalf("decodeWMIOutput(utf16) = %q", got)
		}
		if got := decodeWMIOutput([]byte("hello")); got != "hello" {
			t.Fatalf("decodeWMIOutput(utf8) = %q", got)
		}
		bad := []byte{0xC3, 0x28}
		if got := decodeWMIOutput(bad); got != string(bad) {
			t.Fatalf("decodeWMIOutput(invalid utf8) = %q", got)
		}
	})

	t.Run("clean-path", func(t *testing.T) {
		cases := []struct{ in, want string }{
			{`"\??\C:\Chrome\chrome.exe"`, `C:\Chrome\chrome.exe`},
			{`  '\\?\D:\x\chrome.exe'  `, `D:\x\chrome.exe`},
			{`plain`, `plain`},
		}
		for _, c := range cases {
			if got := cleanWMIPath(c.in); got != c.want {
				t.Fatalf("cleanWMIPath(%q) = %q, want %q", c.in, got, c.want)
			}
		}
	})

	t.Run("extract-and-validate", func(t *testing.T) {
		base := t.TempDir()
		chromeExe := filepath.Join(base, "chrome.exe")
		if err := os.WriteFile(chromeExe, []byte("x"), 0644); err != nil {
			t.Fatalf("write chrome.exe: %v", err)
		}
		if got := extractPathFromLine(`"` + chromeExe + `"`); got != chromeExe {
			t.Fatalf("extractPathFromLine(quoted exe) = %q", got)
		}
		if got := extractPathFromLine(base); got != chromeExe {
			t.Fatalf("extractPathFromLine(dir) = %q, want %q", got, chromeExe)
		}
		if got := extractPathFromLine(""); got != "" {
			t.Fatalf("extractPathFromLine(empty) = %q", got)
		}
		if got := extractPathFromLine(filepath.Join(base, "nope")); got != "" {
			t.Fatalf("extractPathFromLine(nonexistent) = %q", got)
		}
		appDir := filepath.Join(base, "Application")
		if err := os.MkdirAll(appDir, 0755); err != nil {
			t.Fatalf("mkdir app dir: %v", err)
		}
		appExe := filepath.Join(appDir, "chrome.exe")
		if err := os.WriteFile(appExe, []byte("x"), 0644); err != nil {
			t.Fatalf("write app chrome.exe: %v", err)
		}
		if got := extractPathFromLine(base); got != chromeExe && got != appExe {
			t.Fatalf("extractPathFromLine(dir with Application) = %q", got)
		}

		if validateChromePath("") {
			t.Fatalf("validateChromePath(empty) = true")
		}
		if validateChromePath(filepath.Join(base, "nope.exe")) {
			t.Fatalf("validateChromePath(nonexistent) = true")
		}
		txt := filepath.Join(base, "a.txt")
		if err := os.WriteFile(txt, []byte("x"), 0644); err != nil {
			t.Fatalf("write txt: %v", err)
		}
		if validateChromePath(txt) {
			t.Fatalf("validateChromePath(.txt) = true")
		}
		if !validateChromePath(chromeExe) {
			t.Fatalf("validateChromePath(chrome.exe) = false")
		}
		msedge := filepath.Join(base, "msedge.exe")
		if err := os.WriteFile(msedge, []byte("x"), 0644); err != nil {
			t.Fatalf("write msedge.exe: %v", err)
		}
		if !validateChromePath(msedge) {
			t.Fatalf("validateChromePath(msedge.exe) = false")
		}
	})

	t.Run("common-paths-found", func(t *testing.T) {
		base := t.TempDir()
		exe := filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe")
		if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(exe, []byte("x"), 0644); err != nil {
			t.Fatalf("write exe: %v", err)
		}
		empty := t.TempDir()
		t.Setenv("ProgramFiles", base)
		t.Setenv("ProgramFiles(x86)", empty)
		t.Setenv("LOCALAPPDATA", empty)
		t.Setenv("ProgramW6432", empty)
		got, err := findChromeByCommonPaths()
		if err != nil {
			t.Fatalf("findChromeByCommonPaths err = %v", err)
		}
		if got != exe {
			t.Fatalf("findChromeByCommonPaths = %q, want %q", got, exe)
		}
	})

	t.Run("common-paths-not-found", func(t *testing.T) {
		empty := t.TempDir()
		t.Setenv("ProgramFiles", empty)
		t.Setenv("ProgramFiles(x86)", empty)
		t.Setenv("LOCALAPPDATA", empty)
		t.Setenv("ProgramW6432", empty)
		if _, err := findChromeByCommonPaths(); err == nil {
			t.Fatalf("findChromeByCommonPaths expected error")
		}
	})
}

func TestBrXProcess(t *testing.T) {
	p1 := getAvailablePort()
	if p1 <= 0 || p1 > 65535 {
		t.Fatalf("getAvailablePort = %d", p1)
	}
	p2 := getAvailablePort()
	if p2 <= 0 {
		t.Fatalf("second getAvailablePort = %d", p2)
	}

	gbk, err := gbkToUtf8([]byte{0xD6, 0xD0, 0xCE, 0xC4})
	if err != nil {
		t.Fatalf("gbkToUtf8(GBK) err = %v", err)
	}
	if gbk != "\u4e2d\u6587" {
		t.Fatalf("gbkToUtf8(GBK) = %q, want \\u4e2d\\u6587", gbk)
	}
	if got, err := gbkToUtf8([]byte("  abc  ")); err != nil || got != "abc" {
		t.Fatalf("gbkToUtf8(ascii) = %q, %v", got, err)
	}

	ok, _ := isProcessRunning(os.Getpid())
	if !ok {
		t.Fatalf("isProcessRunning(self) = false")
	}
	for _, pid := range []int{-1, 0, 2147483000} {
		run, _ := isProcessRunning(pid)
		if run {
			t.Fatalf("isProcessRunning(%d) = true", pid)
		}
	}

	t.Run("GetPID-with-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{PID: 4242}
		isInitialized = true
		if got := GetPID(); got != 4242 {
			t.Fatalf("GetPID() = %d, want 4242 (fixed inverted condition)", got)
		}
	})
	t.Run("GetPID-uninitialized", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = false
		if got := GetPID(); got != 0 {
			t.Fatalf("GetPID() = %d", got)
		}
	})
	t.Run("GetPID-nil-instance-no-panic", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = true
		panicked := false
		got := 0
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			got = GetPID()
		}()
		if panicked {
			t.Fatalf("GetPID() panicked with isInitialized=true, chromeInstance=nil")
		}
		if got != 0 {
			t.Fatalf("GetPID() = %d, want 0", got)
		}
	})

	t.Run("GetChromeInstance-and-session", func(t *testing.T) {
		hpXResetGlobals(t)
		inst := &ChromeProcess{NowTabSession: "sess1"}
		chromeInstance = inst
		if got := GetChromeInstance(); got != inst {
			t.Fatalf("GetChromeInstance = %p, want %p", got, inst)
		}
		if got := GetNowTabSession(); got != "sess1" {
			t.Fatalf("GetNowTabSession = %q", got)
		}
	})
	t.Run("GetNowTabSession-nil-no-panic", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		panicked := false
		got := "x"
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			got = GetNowTabSession()
		}()
		if panicked {
			t.Fatalf("GetNowTabSession() panicked with nil instance")
		}
		if got != "" {
			t.Fatalf("GetNowTabSession() = %q, want empty", got)
		}
	})

	t.Run("Close-uninitialized", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = false
		if err := Close(); err != nil {
			t.Fatalf("Close() err = %v", err)
		}
	})
	t.Run("Close-dead-pid", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{PID: 2147483000}
		isInitialized = true
		if err := Close(); err != nil {
			t.Fatalf("Close() err = %v", err)
		}
	})
}

func TestBrXInfo(t *testing.T) {
	dir := t.TempDir()
	nonexistent := filepath.Join(dir, "none.exe")
	if _, err := GetChromeInfo(nonexistent); err == nil {
		t.Fatalf("GetChromeInfo(nonexistent) expected error")
	}
	txt := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(txt, []byte("not a pe"), 0644); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	if _, err := GetChromeInfo(txt); err == nil {
		t.Fatalf("GetChromeInfo(non-PE) expected error")
	}
	if _, err := GetFileVersionInfoSize("bad\x00path"); err == nil {
		t.Fatalf("GetFileVersionInfoSize(bad path) expected error")
	}
	if _, err := GetFileVersionInfo("bad\x00path", 8); err == nil {
		t.Fatalf("GetFileVersionInfo(bad path) expected error")
	}
	if _, _, err := VerQueryValue([]byte{0, 0, 0, 0}, "bad\x00query"); err == nil {
		t.Fatalf("VerQueryValue(bad query) expected error")
	}
	if size, err := GetFileVersionInfoSize(txt); err == nil && size != 0 {
		t.Fatalf("GetFileVersionInfoSize(txt) = %d, want 0 or error", size)
	}

	// Fixed: size 0 / empty buffer are rejected with an error instead of &buf[0] panicking.
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	panicked := false
	var zeroErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
			}
		}()
		_, zeroErr = GetFileVersionInfo(exe, 0)
	}()
	if panicked {
		t.Fatalf("GetFileVersionInfo(size=0) panicked, want error")
	}
	if zeroErr == nil {
		t.Fatalf("GetFileVersionInfo(size=0) expected error")
	}
	// Same root cause on an empty buffer.
	panicked = false
	var emptyErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
			}
		}()
		_, _, emptyErr = VerQueryValue(nil, `\`)
	}()
	if panicked {
		t.Fatalf("VerQueryValue(nil buffer) panicked, want error")
	}
	if emptyErr == nil {
		t.Fatalf("VerQueryValue(nil buffer) expected error")
	}

	// Success path: a real Windows PE with a version resource (read-only use).
	candidates := []string{
		filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"),
		filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"),
	}
	for _, c := range candidates {
		if _, statErr := os.Stat(c); statErr != nil {
			continue
		}
		info, infoErr := GetChromeInfo(c)
		if infoErr != nil {
			t.Logf("GetChromeInfo(%s) err = %v", c, infoErr)
			continue
		}
		if len(info) == 0 {
			t.Fatalf("GetChromeInfo(%s) returned empty info", c)
		}
		if _, ok := info["数字文件版本"]; !ok {
			t.Logf("GetChromeInfo(%s) keys = %v", c, info)
		}
		return
	}
	t.Logf("no Windows PE with version resource available for success path")
}

func TestBrXLocalRecord(t *testing.T) {
	old := ChromeLocalRecordFilePath
	t.Cleanup(func() { ChromeLocalRecordFilePath = old })

	t.Run("atomic-save-and-has", func(t *testing.T) {
		ChromeLocalRecordFilePath = filepath.Join(t.TempDir(), "record")
		AddLocalRecord("", 1)
		AddLocalRecord("u", 0)
		AddLocalRecord("u", os.Getpid())
		if !HasLocalRecord("u") {
			t.Fatalf("HasLocalRecord(u) = false for live pid")
		}
		if HasLocalRecord("") {
			t.Fatalf("HasLocalRecord(empty) = true")
		}
		if HasLocalRecord("missing") {
			t.Fatalf("HasLocalRecord(missing) = true")
		}
	})

	t.Run("dead-pid-entry-removed", func(t *testing.T) {
		ChromeLocalRecordFilePath = filepath.Join(t.TempDir(), "record")
		AddLocalRecord("dead", 2147483000)
		if HasLocalRecord("dead") {
			t.Fatalf("HasLocalRecord(dead) = true")
		}
		b, err := os.ReadFile(ChromeLocalRecordFilePath)
		if err != nil {
			t.Fatalf("read record: %v", err)
		}
		var data map[string]int
		if err := json.Unmarshal(b, &data); err != nil {
			t.Fatalf("unmarshal record: %v", err)
		}
		if _, ok := data["dead"]; ok {
			t.Fatalf("dead entry not removed: %v", data)
		}
	})

	t.Run("corrupt-file", func(t *testing.T) {
		ChromeLocalRecordFilePath = filepath.Join(t.TempDir(), "record")
		if err := os.WriteFile(ChromeLocalRecordFilePath, []byte("{not json"), 0644); err != nil {
			t.Fatalf("write corrupt: %v", err)
		}
		if HasLocalRecord("x") {
			t.Fatalf("HasLocalRecord on corrupt file = true")
		}
	})

	t.Run("path-is-directory", func(t *testing.T) {
		ChromeLocalRecordFilePath = t.TempDir()
		AddLocalRecord("u", os.Getpid())
		if HasLocalRecord("u") {
			t.Fatalf("HasLocalRecord with directory path = true")
		}
	})
}

func TestBrXCountSubDirs(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(base, name), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "f.txt"), []byte("x"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	n, err := countDirectSubDirs(base, false)
	if err != nil || n != 2 {
		t.Fatalf("countDirectSubDirs = %d, %v", n, err)
	}
	n, err = countDirectSubDirs(base, true)
	if err != nil || n != 2 {
		t.Fatalf("countDirectSubDirs(skipHidden) = %d, %v", n, err)
	}
	if _, err := countDirectSubDirs(filepath.Join(base, "f.txt"), false); err == nil {
		t.Fatalf("countDirectSubDirs(file) expected error")
	}
	if _, err := countDirectSubDirs(filepath.Join(base, "absent"), false); err == nil {
		t.Fatalf("countDirectSubDirs(absent) expected error")
	}
}

func TestBrXMessageQueue(t *testing.T) {
	t.Run("next-id", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{NextID: 5}
		if got := GetNextMsgID(); got != 5 {
			t.Fatalf("GetNextMsgID = %d, want 5", got)
		}
		if chromeInstance.NextID != 6 {
			t.Fatalf("NextID = %d, want 6", chromeInstance.NextID)
		}
	})
	t.Run("nil-instance-no-panic", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		panicked := false
		got := -1
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			got = GetNextMsgID()
		}()
		if panicked {
			t.Fatalf("GetNextMsgID() panicked with nil instance")
		}
		if got != 0 {
			t.Fatalf("GetNextMsgID() = %d, want 0", got)
		}
	})
}

func TestBrXInitAndBrowserWS(t *testing.T) {
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		if DefaultBrowserWS() {
			t.Fatalf("DefaultBrowserWS() = true with nil instance")
		}
	})
	t.Run("ok", func(t *testing.T) {
		f := brXStartFake(t)
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t)}
		isInitialized = true
		if !DefaultBrowserWS() {
			t.Fatalf("DefaultBrowserWS() = false")
		}
		if chromeInstance.browserWS() == nil {
			t.Fatalf("BrowserWSConn not set")
		}
		if !strings.Contains(chromeInstance.WebSocketDebuggerUrl, "/browser") {
			t.Fatalf("WebSocketDebuggerUrl = %q", chromeInstance.WebSocketDebuggerUrl)
		}
	})
	t.Run("bad-version-json", func(t *testing.T) {
		f := brXStartFake(t)
		f.setVersionBody("not json")
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t)}
		isInitialized = true
		if DefaultBrowserWS() {
			t.Fatalf("DefaultBrowserWS() = true with broken version JSON")
		}
	})
	t.Run("unreachable-port", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: 1}
		isInitialized = true
		if DefaultBrowserWS() {
			t.Fatalf("DefaultBrowserWS() = true on unreachable port")
		}
	})
	t.Run("ConnBrowserWS-empty-url", func(t *testing.T) {
		if _, err := ConnBrowserWS(""); err == nil {
			t.Fatalf("ConnBrowserWS(\"\") expected error")
		}
	})
	t.Run("ChromeInit-early-return", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{PID: os.Getpid(), NextID: 7}
		isInitialized = true
		ChromeInit("", "", "", "", false)
		if chromeInstance == nil || chromeInstance.PID != os.Getpid() || isInitialized != true {
			t.Fatalf("ChromeInit early-return changed globals: %+v", chromeInstance)
		}
	})
}

func TestBrXDefaultNowTab(t *testing.T) {
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		isInitialized = false
		if DefaultNowTab(true) {
			t.Fatalf("DefaultNowTab(true) = true with nil instance")
		}
	})
	t.Run("tab-conn-ready", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		if !DefaultNowTab(true) {
			t.Fatalf("DefaultNowTab(true) = false with ready tab conn")
		}
	})
	t.Run("full-init", func(t *testing.T) {
		f := brXStartFake(t)
		brXDrain()
		hpXResetGlobals(t)
		userPath := t.TempDir()
		inst := &ChromeProcess{
			Port:           f.port(t),
			NextID:         brXUniqueIDBase(),
			NowTabTargetId: "t1",
			UserPath:       userPath,
		}
		chromeInstance = inst
		isInitialized = true
		if !DefaultNowTab(true) {
			t.Fatalf("DefaultNowTab(true) init = false")
		}
		if inst.nowTabWS() == nil {
			t.Fatalf("NowTabWSConn not established")
		}
		if inst.nowTabTargetID() != "t1" {
			t.Fatalf("NowTabTargetId = %q, want t1", inst.nowTabTargetID())
		}
		if inst.nowTabSession() != "sess1" {
			t.Fatalf("NowTabSession = %q, want sess1", inst.nowTabSession())
		}
	})
	t.Run("full-init-new-environment", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		brXDrain()
		hpXResetGlobals(t)
		inst := &ChromeProcess{
			Port:           f.port(t),
			NextID:         brXUniqueIDBase(),
			NowTabTargetId: "t1",
			UserPath:       "",
		}
		chromeInstance = inst
		isInitialized = true
		if !DefaultNowTab(true) {
			t.Fatalf("DefaultNowTab(true) new-env = false")
		}
		if inst.nowTabTargetID() != "t2" {
			t.Fatalf("NowTabTargetId = %q, want t2 (index 1 for new env)", inst.nowTabTargetID())
		}
		if !strings.Contains(inst.NowTabWSUrl, "/devtools/page/t2") {
			t.Fatalf("NowTabWSUrl = %q", inst.NowTabWSUrl)
		}
	})
}

func TestBrXFirstTabWs(t *testing.T) {
	t.Run("one-tab", func(t *testing.T) {
		f := brXStartFake(t)
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{
			Port:     f.port(t),
			UserPath: t.TempDir(),
		}
		isInitialized = true
		id, wsURL, err := GetFirstTabWs()
		if err != nil {
			t.Fatalf("GetFirstTabWs err = %v", err)
		}
		if id != "t1" || !strings.Contains(wsURL, "/devtools/page/t1") {
			t.Fatalf("GetFirstTabWs = %q, %q", id, wsURL)
		}
		if chromeInstance.nowTab() != "fake-tab" {
			t.Fatalf("NowTab = %q", chromeInstance.nowTab())
		}
	})
	t.Run("two-tabs-new-env", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), UserPath: ""}
		isInitialized = true
		id, wsURL, err := GetFirstTabWs()
		if err != nil {
			t.Fatalf("GetFirstTabWs err = %v", err)
		}
		if id != "t2" || !strings.Contains(wsURL, "/devtools/page/t2") {
			t.Fatalf("GetFirstTabWs = %q, %q", id, wsURL)
		}
	})
	t.Run("empty-list-error", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{})
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), UserPath: ""}
		isInitialized = true
		id, wsURL, err := GetFirstTabWs()
		// Fixed: empty target list returns an explicit error instead of ("", "", nil).
		if err == nil {
			t.Fatalf("GetFirstTabWs(empty) err = nil, want error (id=%q ws=%q)", id, wsURL)
		}
		if id != "" || wsURL != "" {
			t.Fatalf("GetFirstTabWs(empty) = %q, %q", id, wsURL)
		}
	})
	t.Run("missing-fields-error", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{{"title": "no-id"}})
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), UserPath: t.TempDir()}
		isInitialized = true
		if _, _, err := GetFirstTabWs(); err == nil {
			t.Fatalf("GetFirstTabWs(missing id/ws) expected error")
		}
	})
	t.Run("malformed-json", func(t *testing.T) {
		f := brXStartFake(t)
		f.setListBody("{")
		hpXResetGlobals(t)
		chromeInstance = &ChromeProcess{Port: f.port(t), UserPath: ""}
		isInitialized = true
		if _, _, err := GetFirstTabWs(); err == nil {
			t.Fatalf("GetFirstTabWs(malformed) expected error")
		}
	})
}

func TestBrXAttachActivate(t *testing.T) {
	t.Run("get-session-ok", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		sess, err := GetSession()
		if err != nil {
			t.Fatalf("GetSession err = %v", err)
		}
		if sess != "sess1" {
			t.Fatalf("GetSession = %q, want sess1", sess)
		}
		if f.methodCount("Target.attachToTarget") < 1 || f.methodCount("Target.activateTarget") < 1 {
			t.Fatalf("methods = %v", f.methods)
		}
	})
	t.Run("timeout-when-silent", func(t *testing.T) {
		f := brXStartFake(t)
		f.setSilent(true)
		brXSetup(t, f, true)
		start := time.Now()
		sess, err := attachToTarget()
		el := time.Since(start)
		if err == nil {
			t.Fatalf("attachToTarget expected timeout error")
		}
		if sess != "" {
			t.Fatalf("attachToTarget session = %q", sess)
		}
		if el < 4*time.Second {
			t.Fatalf("attachToTarget returned too fast: %v", el)
		}
		if el > 9*time.Second {
			t.Fatalf("attachToTarget took too long: %v", el)
		}
	})
	t.Run("activate-target-ok", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		sess, err := activateTarget()
		if err != nil || sess != "sess1" {
			t.Fatalf("activateTarget = %q, %v", sess, err)
		}
	})
	t.Run("session-not-string-returns-error", func(t *testing.T) {
		// Fixed: sessionId is asserted with the comma-ok form and returns an error.
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{"sessionId": 123}
		})
		panicked := false
		sess := ""
		var sessErr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			sess, sessErr = attachToTarget()
		}()
		if panicked {
			t.Fatalf("attachToTarget panicked when sessionId is not a string")
		}
		if sessErr == nil {
			t.Fatalf("attachToTarget sessionId not string: expected error, got sess=%q", sess)
		}
	})
}

func TestBrXTabOps(t *testing.T) {
	t.Run("get-all-tab-missing-keys-no-panic", func(t *testing.T) {
		// Fixed: url/type/id/title use comma-ok assertions and bad entries are skipped.
		f := brXStartFake(t)
		f.setTabs([]map[string]any{{"id": "t1", "title": "x"}})
		brXSetup(t, f, true)
		panicked := false
		tabs := map[string]string(nil)
		var tabsErr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			tabs, tabsErr = getAllTabData()
		}()
		if panicked {
			t.Fatalf("getAllTabData panicked for tab entries lacking url/type")
		}
		if tabsErr != nil {
			t.Fatalf("getAllTabData err = %v", tabsErr)
		}
		if len(tabs) != 0 {
			t.Fatalf("getAllTabData = %v, want empty (entries skipped)", tabs)
		}
	})
	t.Run("get-all-tab-type-mismatch-no-panic", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{{"id": 1.0, "title": 2.0, "url": 3.0, "type": 4.0}})
		brXSetup(t, f, true)
		tabs, err := getAllTabData()
		if err != nil {
			t.Fatalf("getAllTabData err = %v", err)
		}
		if len(tabs) != 0 {
			t.Fatalf("getAllTabData = %v, want empty", tabs)
		}
	})
	t.Run("get-all-tab-nil", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		tabs, err := GetAllTab()
		if err != nil || len(tabs) != 0 {
			t.Fatalf("GetAllTab(nil) = %v, %v", tabs, err)
		}
	})
	t.Run("get-all-tab-filter", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{
			brXTab(f.wsBase, "t1", "one"),
			brXTab(f.wsBase, "t2", "two"),
			{"id": "omni", "title": "omni", "url": "chrome://omnibox-popup.top-chrome/", "type": "page", "webSocketDebuggerUrl": f.wsBase + "/devtools/page/omni"},
			{"id": "bg", "title": "bg", "url": "https://bg", "type": "background_page", "webSocketDebuggerUrl": f.wsBase + "/devtools/page/bg"},
		})
		brXSetup(t, f, true)
		tabs, err := GetAllTab()
		if err != nil {
			t.Fatalf("GetAllTab err = %v", err)
		}
		if len(tabs) != 2 {
			t.Fatalf("GetAllTab = %v, want 2 page tabs", tabs)
		}
		if tabs["t1"] != "one" || tabs["t2"] != "two" {
			t.Fatalf("GetAllTab = %v", tabs)
		}
	})
	t.Run("check-tab-present", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		CheckTab()
	})
	t.Run("select-tab", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		inst := brXSetup(t, f, true)
		SelectTab("t2")
		if inst.nowTabTargetID() != "t2" {
			t.Fatalf("NowTabTargetId = %q", inst.nowTabTargetID())
		}
		if !strings.Contains(inst.NowTabWSUrl, "/devtools/page/t2") || inst.nowTab() != "two" {
			t.Fatalf("tab globals = %q / %q", inst.NowTabWSUrl, inst.nowTab())
		}
		if inst.nowTabWS() == nil || inst.nowTabSession() != "sess1" {
			t.Fatalf("tab conn/session = %v / %q", inst.nowTabWS() != nil, inst.nowTabSession())
		}
	})
	t.Run("select-tab-missing", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		SelectTab("nope")
		if inst.nowTabTargetID() != "t1" {
			t.Fatalf("NowTabTargetId = %q, want t1 unchanged", inst.nowTabTargetID())
		}
	})
	t.Run("new-tab", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		inst := brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			if method == "Target.createTarget" {
				return map[string]any{"targetId": "t2"}
			}
			return nil
		})
		id, err := NewTab()
		if err != nil {
			t.Fatalf("NewTab err = %v", err)
		}
		if id != "t2" {
			t.Fatalf("NewTab = %q", id)
		}
		if inst.nowTabTargetID() != "t2" {
			t.Fatalf("NewTab did not switch tab, NowTabTargetId = %q", inst.nowTabTargetID())
		}
	})
	t.Run("tab-info", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		NowTabInfo()
	})
	t.Run("close-single-tab", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		before := inst.NextID
		NowTabClose()
		if inst.NextID != before {
			t.Fatalf("NowTabClose single-tab incremented NextID %d -> %d", before, inst.NextID)
		}
	})
	t.Run("close-and-switch", func(t *testing.T) {
		f := brXStartFake(t)
		f.setTabs([]map[string]any{brXTab(f.wsBase, "t1", "one"), brXTab(f.wsBase, "t2", "two")})
		inst := brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			if method == "Target.closeTarget" {
				return map[string]any{"success": true}
			}
			return nil
		})
		NowTabClose()
		if inst.nowTabTargetID() != "t2" {
			t.Fatalf("NowTabClose did not switch to remaining tab, NowTabTargetId = %q", inst.nowTabTargetID())
		}
	})
}

func TestBrXPageEnable(t *testing.T) {
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		if err := PageEnable(); err == nil {
			t.Fatalf("PageEnable(nil) expected error")
		}
	})
	t.Run("ok", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		before := inst.NextID
		if err := PageEnable(); err != nil {
			t.Fatalf("PageEnable err = %v", err)
		}
		if inst.NextID <= before {
			t.Fatalf("PageEnable did not advance NextID")
		}
		if f.methodCount("Page.enable") < 1 {
			t.Fatalf("Page.enable not sent")
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if err := PageEnable(); err == nil {
			t.Fatalf("PageEnable(closed conn) expected error")
		}
	})
}

func TestBrXOpenUrl(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		brXArmLoadEvent(t)
		content, err := OpenUrl("https://example.com/x")
		if err != nil {
			t.Fatalf("OpenUrl err = %v", err)
		}
		if !strings.Contains(content, `"id"`) || !strings.Contains(content, `"result"`) {
			t.Fatalf("OpenUrl content = %q", content)
		}
		if f.methodCount("Page.navigate") != 1 {
			t.Fatalf("Page.navigate count = %d", f.methodCount("Page.navigate"))
		}
	})
	t.Run("protocol-fix", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		brXArmLoadEvent(t)
		if _, err := OpenUrl("example.com"); err != nil {
			t.Fatalf("OpenUrl(no protocol) err = %v", err)
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		content, err := OpenUrl("https://example.com")
		if err != nil || content != "" {
			t.Fatalf("OpenUrl(nil) = %q, %v", content, err)
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if _, err := OpenUrl("https://example.com"); err == nil {
			t.Fatalf("OpenUrl(closed conn) expected error")
		}
	})
}

func TestBrXGetHtml(t *testing.T) {
	t.Run("ok-with-unicode", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{
				"result": map[string]any{
					"type":  "object",
					"value": map[string]any{"html": "<p>\\u4e2d</p>"},
				},
			}
		})
		got, err := GetHtml()
		if err != nil {
			t.Fatalf("GetHtml err = %v", err)
		}
		if got != "<p>\u4e2d</p>" {
			t.Fatalf("GetHtml = %q", got)
		}
		if f.methodCount("Runtime.evaluate") < 1 {
			t.Fatalf("Runtime.evaluate not sent")
		}
	})
	t.Run("value-with-error", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{
				"result": map[string]any{"type": "object", "value": map[string]any{"error": "boom"}},
			}
		})
		if _, err := GetHtml(); err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("GetHtml(value error) err = %v", err)
		}
	})
	t.Run("default-payload-has-no-html", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		if _, err := GetHtml(); err == nil {
			t.Fatalf("GetHtml expected error for payload without html")
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if _, err := GetHtml(); err == nil || !strings.Contains(err.Error(), "发送消息失败") {
			t.Fatalf("GetHtml(closed conn) err = %v", err)
		}
	})
	t.Run("value-map-without-html-or-error-returns-error", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{
				"result": map[string]any{"type": "object", "value": map[string]any{"x": 1}},
			}
		})
		panicked := false
		var getErr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			_, getErr = GetHtml()
		}()
		if panicked {
			t.Fatalf("GetHtml panicked for value map lacking html/error")
		}
		if getErr == nil {
			t.Fatalf("GetHtml expected error for value map lacking html/error")
		}
	})
	t.Run("html-not-string-returns-error", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{
				"result": map[string]any{"type": "object", "value": map[string]any{"html": 42}},
			}
		})
		if _, err := GetHtml(); err == nil {
			t.Fatalf("GetHtml(html not string) expected error")
		}
	})
}

func TestBrXCheck(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{"result": map[string]any{"type": "boolean", "value": true}}
		})
		ok, err := Check("/html[1]/body[1]")
		if err != nil || !ok {
			t.Fatalf("Check = %v, %v", ok, err)
		}
	})
	t.Run("false", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		ok, err := Check("/html[1]/body[1]")
		if err != nil || ok {
			t.Fatalf("Check = %v, %v", ok, err)
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if _, err := Check("/x"); err == nil {
			t.Fatalf("Check(closed conn) expected error")
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		ok, err := Check("/x")
		if err != nil || ok {
			t.Fatalf("Check(nil) = %v, %v", ok, err)
		}
	})
}

func TestBrXInput(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		if err := Input("/x", "hello"); err != nil {
			t.Fatalf("Input err = %v", err)
		}
		if f.methodCount("Runtime.evaluate") < 1 {
			t.Fatalf("Runtime.evaluate not sent")
		}
	})
	t.Run("quote-escaping", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		if err := Input(`/x[@a="b"]`, `he"llo`); err != nil {
			t.Fatalf("Input(quotes) err = %v", err)
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if err := Input("/x", "v"); err == nil {
			t.Fatalf("Input(closed conn) expected error")
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		if err := Input("/x", "v"); err != nil {
			t.Fatalf("Input(nil) err = %v", err)
		}
	})
}

func TestBrXClick(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		brXArmLoadEvent(t)
		if err := Click("/x"); err != nil {
			t.Fatalf("Click err = %v", err)
		}
	})
	t.Run("runtime-error-subtype", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{"result": map[string]any{"type": "object", "subtype": "error"}}
		})
		// Still pre-arm, the subtype error must short-circuit before waiting.
		brXArmLoadEvent(t)
		if err := Click("/x"); err == nil || !strings.Contains(err.Error(), "点击出现了错误") {
			t.Fatalf("Click(subtype error) err = %v", err)
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if err := Click("/x"); err == nil {
			t.Fatalf("Click(closed conn) expected error")
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		if err := Click("/x"); err == nil || !strings.Contains(err.Error(), "浏览器未初始化") {
			t.Fatalf("Click(nil) err = %v", err)
		}
	})
}

func TestBrXScroll(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{"result": map[string]any{"value": map[string]any{"success": true}}}
		})
		res, err := scroll("1")
		if err != nil || res == nil || !res.Success {
			t.Fatalf("scroll = %+v, %v", res, err)
		}
		if err := ScrollByPixel(10, 20); err != nil {
			t.Fatalf("ScrollByPixel err = %v", err)
		}
		if err := ScrollToElement("/x"); err != nil {
			t.Fatalf("ScrollToElement err = %v", err)
		}
	})
	t.Run("failure", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(func(method string) map[string]any {
			return map[string]any{"result": map[string]any{"value": map[string]any{"success": false, "error": "bad", "message": "no element"}}}
		})
		res, err := scroll("1")
		if err == nil || res == nil || res.Success {
			t.Fatalf("scroll = %+v, %v", res, err)
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		res, err := scroll("1")
		if err != nil || res == nil || res.Success {
			t.Fatalf("scroll(nil) = %+v, %v", res, err)
		}
	})
	t.Run("closed-conn", func(t *testing.T) {
		f := brXStartFake(t)
		inst := brXSetup(t, f, true)
		brXCloseTabConn(inst)
		if _, err := scroll("1"); err == nil {
			t.Fatalf("scroll(closed conn) expected error")
		}
	})
}

func TestBrXScreenshot(t *testing.T) {
	t.Run("save-image-ok", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "sub", "shot.png")
		if err := saveBase64ToImage(base64.StdEncoding.EncodeToString([]byte("hello")), path); err != nil {
			t.Fatalf("saveBase64ToImage err = %v", err)
		}
		b, err := os.ReadFile(path)
		if err != nil || string(b) != "hello" {
			t.Fatalf("saved content = %q, %v", b, err)
		}
	})
	t.Run("save-image-bad-base64", func(t *testing.T) {
		if err := saveBase64ToImage("!!!not-base64", filepath.Join(t.TempDir(), "x.png")); err == nil {
			t.Fatalf("saveBase64ToImage(bad base64) expected error")
		}
	})
	t.Run("save-image-empty", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "empty.png")
		if err := saveBase64ToImage("", path); err != nil {
			t.Fatalf("saveBase64ToImage(empty) err = %v", err)
		}
		if fi, err := os.Stat(path); err != nil || fi.Size() != 0 {
			t.Fatalf("empty image file = %v, %v", fi, err)
		}
	})
	t.Run("save-image-write-error", func(t *testing.T) {
		dir := t.TempDir()
		if err := saveBase64ToImage("aGVsbG8=", dir); err == nil {
			t.Fatalf("saveBase64ToImage(directory target) expected error")
		}
	})

	pngData := base64.StdEncoding.EncodeToString([]byte("fake-png"))
	captureHook := func(method string) map[string]any {
		switch method {
		case "Page.captureScreenshot":
			return map[string]any{"data": pngData}
		case "Runtime.evaluate":
			return map[string]any{
				"result": map[string]any{
					"type":  "object",
					"value": map[string]any{"width": 300, "height": 200},
				},
			}
		}
		return nil
	}

	t.Run("capture-with-path", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(captureHook)
		out := filepath.Join(t.TempDir(), "shot.png")
		res, err := CaptureFullPageScreenshot(out)
		if err != nil {
			t.Fatalf("CaptureFullPageScreenshot err = %v", err)
		}
		if !res.Success || res.Width != 300 || res.Height != 200 {
			t.Fatalf("result = %+v", res)
		}
		if res.FilePath != out {
			t.Fatalf("FilePath = %q, want %q", res.FilePath, out)
		}
		b, err := os.ReadFile(out)
		if err != nil || string(b) != "fake-png" {
			t.Fatalf("screenshot content = %q, %v", b, err)
		}
	})
	t.Run("capture-without-path", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(captureHook)
		res, err := CaptureFullPageScreenshot("")
		if err != nil {
			t.Fatalf("CaptureFullPageScreenshot err = %v", err)
		}
		if !res.Success || res.FilePath != "" {
			t.Fatalf("result = %+v", res)
		}
	})
	t.Run("capture-cdp-error", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(captureHook)
		f.setErrorFor("Page.captureScreenshot", "boom")
		res, err := CaptureFullPageScreenshot("")
		if err == nil || !strings.Contains(err.Error(), "截图执行失败") {
			t.Fatalf("err = %v, result = %+v", err, res)
		}
	})
	t.Run("capture-write-error", func(t *testing.T) {
		f := brXStartFake(t)
		brXSetup(t, f, true)
		f.setHook(captureHook)
		res, err := CaptureFullPageScreenshot(t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "保存截图文件失败") {
			t.Fatalf("err = %v, result = %+v", err, res)
		}
	})
	t.Run("nil-instance", func(t *testing.T) {
		hpXResetGlobals(t)
		chromeInstance = nil
		res, err := CaptureFullPageScreenshot("")
		if err != nil || res == nil || res.Success {
			t.Fatalf("CaptureFullPageScreenshot(nil) = %+v, %v", res, err)
		}
	})
	t.Run("non-map-size-value-returns-error", func(t *testing.T) {
		// Fixed: getPageFullSize uses the comma-ok form; a string "value" now
		// yields an error instead of a type-assertion panic.
		f := brXStartFake(t)
		brXSetup(t, f, true)
		panicked := false
		var captureErr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			_, captureErr = CaptureFullPageScreenshot("")
		}()
		if panicked {
			t.Fatalf("getPageFullSize panicked for non-map value")
		}
		if captureErr == nil || !strings.Contains(captureErr.Error(), "获取页面尺寸失败") {
			t.Fatalf("CaptureFullPageScreenshot err = %v, want 获取页面尺寸失败", captureErr)
		}
	})
}

func TestBrXCloseNowTabConn(t *testing.T) {
	f := brXStartFake(t)
	brXSetup(t, f, true)
	done := make(chan struct{})
	go func() {
		CloseNowTabConn()
		close(done)
	}()
	select {
	case <-done:
		t.Logf("CloseNowTabConn returned immediately")
	case <-time.After(time.Second):
		// Fixed: buffered channel + bounded timeout notification never blocks
		// even while the reader is parked in ReadMessage.
		t.Fatalf("CloseNowTabConn blocked with an idle reader (want non-blocking/timeout notify)")
	}
}
