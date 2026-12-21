package builtins

import (
	"ChromeBot/dsl/interpreter"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBiXHasHostSupport(t *testing.T) {
	names := []string{"info", "name", "ip", "to", "disk", "ls", "file", "goto", "from", "s", "c", "d", "m", "cp", "r", "renm", "w", "a", "ping", "port", "zip", "unzip", "src", "dst"}
	for _, n := range names {
		if !hasHostSupport(n) {
			t.Fatalf("hasHostSupport(%q)=false want true", n)
		}
	}
	for _, n := range []string{"", "unknown", "INFO", "portscan"} {
		if hasHostSupport(n) {
			t.Fatalf("hasHostSupport(%q)=true want false", n)
		}
	}
}

func biXHostFunc(t *testing.T, interp *interpreter.Interpreter) interpreter.Function {
	t.Helper()
	fn, ok := interp.Global().GetFunc("host")
	if !ok {
		t.Fatal("host 未注册")
	}
	return fn
}

func biXCallHost(t *testing.T, fn interpreter.Function, args ...string) (interpreter.Value, error) {
	t.Helper()
	vals := make([]interpreter.Value, 0, len(args))
	for _, a := range args {
		vals = append(vals, a)
	}
	return fn(vals)
}

func TestBiXHostInfoAndName(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHostFunc(t, interp)

	if _, err := biXCallHost(t, fn); err == nil {
		t.Fatal("host 无参数应返回错误")
	}
	if _, err := biXCallHost(t, fn, "biXUnknown=1"); err == nil {
		t.Fatal("host 未知命令应返回错误")
	}
	if _, err := biXCallHost(t, fn, "biXUnknown"); err == nil {
		t.Fatal("host 无等号未知命令应返回错误")
	}

	if _, err := biXCallHost(t, fn, "info", "to=biXHostInfo"); err != nil {
		t.Fatalf("host info err=%v", err)
	}
	v, ok := interp.Global().GetVar("biXHostInfo")
	if !ok {
		t.Fatal("host info 未写入变量")
	}
	info, ok := v.(interpreter.DictType)
	if !ok {
		t.Fatalf("host info 类型=%T", v)
	}
	for _, key := range []string{"HostName", "OSType", "OSArch", "CpuCoreNumber", "InterfaceInfo"} {
		if _, exists := info[key]; !exists {
			t.Fatalf("host info 缺少 key %s: %v", key, info)
		}
	}

	if _, err := biXCallHost(t, fn, "name", "to=biXHostName"); err != nil {
		t.Fatalf("host name err=%v", err)
	}
	if v, _ := interp.Global().GetVar("biXHostName"); v == nil {
		t.Fatal("host name 未写入变量")
	} else if s, ok := v.(string); !ok || s == "" {
		t.Fatalf("host name=%T %v", v, v)
	}

	if _, err := biXCallHost(t, fn, "ip", "to=biXHostIP"); err != nil {
		t.Fatalf("host ip err=%v", err)
	}
	if v, _ := interp.Global().GetVar("biXHostIP"); v == nil {
		t.Fatal("host ip 未写入变量")
	} else if _, ok := v.(string); !ok {
		t.Fatalf("host ip 类型=%T", v)
	}

	// 不带 to 时只打印
	if _, err := biXCallHost(t, fn, "info"); err != nil {
		t.Fatalf("host info(no to) err=%v", err)
	}
	if _, err := biXCallHost(t, fn, "name"); err != nil {
		t.Fatalf("host name(no to) err=%v", err)
	}

	dir := t.TempDir()
	if _, err := biXCallHost(t, fn, "ls="+dir); err != nil {
		t.Fatalf("host ls err=%v", err)
	}
	if _, err := biXCallHost(t, fn, "ls="+filepath.Join(dir, "not-exist")); err != nil {
		t.Fatalf("host ls 不存在目录不应返回 err: %v", err)
	}

	if _, err := biXCallHost(t, fn, "ping=127.0.0.1"); err != nil {
		t.Fatalf("host ping 不应返回 err: %v", err)
	}

	// 参数类型是 string 的硬要求：非字符串会 panic（实现未校验），recover 记录。
	biXExpectPanic(t, "host 非字符串参数", func() {
		_, _ = fn([]interpreter.Value{int64(1)})
	})
}

func TestBiXHostFileReadWrite(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHostFunc(t, interp)
	dir := t.TempDir()

	src := filepath.Join(dir, "src.txt")
	if err := os.WriteFile(src, []byte("file-content"), 0644); err != nil {
		t.Fatalf("准备文件失败: %v", err)
	}

	// r + to：读取文件到变量
	if _, err := biXCallHost(t, fn, "file", "r="+src, "to=biXReadVar"); err != nil {
		t.Fatalf("host file r err=%v", err)
	}
	if v, ok := interp.Global().GetVar("biXReadVar"); !ok || v != "file-content" {
		t.Fatalf("file r 变量=%v ok=%v", v, ok)
	}
	// 缺少 to
	if _, err := biXCallHost(t, fn, "file", "r="+src); err != nil {
		t.Fatalf("file r 缺 to 不应返回 err: %v", err)
	}
	// 读取不存在文件 -> 打印错误后 break
	if _, err := biXCallHost(t, fn, "file", "r="+filepath.Join(dir, "nope.txt"), "to=biXNoFileVar"); err != nil {
		t.Fatalf("file r 不存在不应返回 err: %v", err)
	}
	if _, ok := interp.Global().GetVar("biXNoFileVar"); ok {
		t.Fatal("读取不存在文件不应写入变量")
	}

	// info + to
	if _, err := biXCallHost(t, fn, "file", "info="+src, "to=biXFileInfo"); err != nil {
		t.Fatalf("file info err=%v", err)
	}
	iv, ok := interp.Global().GetVar("biXFileInfo")
	if !ok {
		t.Fatal("file info 未写入变量")
	}
	if d, ok := iv.(interpreter.DictType); !ok || d["isdir"] != false || d["name"] != "src.txt" {
		t.Fatalf("file info=%T %v", iv, iv)
	}
	// info 目录
	if _, err := biXCallHost(t, fn, "file", "info="+dir, "to=biXDirInfo"); err != nil {
		t.Fatalf("file info dir err=%v", err)
	}
	if dv, ok := interp.Global().GetVar("biXDirInfo"); !ok {
		t.Fatal("file info dir 未写入变量")
	} else if d, ok := dv.(interpreter.DictType); !ok || d["isdir"] != true {
		t.Fatalf("file info dir=%T %v", dv, dv)
	}

	// 搜索
	// 已知缺陷：文档支持 file s=<keyword> root=<path>，但 hostSupport 没有登记 root，
	// 带 root 的用法会直接报“未知命令”。这里按现状断言。
	if _, err := biXCallHost(t, fn, "file", "s=src", "root="+dir); err == nil {
		t.Fatal("file 搜索带 root 当前应报未知命令（已知缺陷）")
	}
	// 不带 root 时默认用 utils.ScriptDir("")，搜索失败但只打印，不返回 error
	if _, err := biXCallHost(t, fn, "file", "s=none-match-xyz"); err != nil {
		t.Fatalf("file 搜索（无 root）不应返回 err: %v", err)
	}

	// 多个任务同时出现 -> 打印“一行指令代码只做一个任务”，不执行
	dstMulti := filepath.Join(dir, "multi.txt")
	if err := os.WriteFile(dstMulti, []byte("keep"), 0644); err != nil {
		t.Fatalf("准备 multi 失败: %v", err)
	}
	if _, err := biXCallHost(t, fn, "file", "r="+src, "d="+dstMulti); err != nil {
		t.Fatalf("file 多任务不应返回 err: %v", err)
	}
	if _, err := os.Stat(dstMulti); err != nil {
		t.Fatal("多任务时不应删除文件")
	}

	// w=<path> from=<var>：from 是变量名，内容取变量值（覆盖写）。
	wPath := filepath.Join(dir, "w-from-var.txt")
	if _, err := biXCallHost(t, fn, "file", "w="+wPath, "from=biXDataVar"); err != nil {
		t.Fatalf("file w 缺变量不应返回 err: %v", err)
	}
	if _, err := os.Stat(wPath); err == nil {
		t.Fatal("file w 变量不存在时不应写入文件")
	}
	interp.Global().SetVar("biXDataVar", "written-by-from-var")
	if _, err := biXCallHost(t, fn, "file", "w="+wPath, "from=biXDataVar"); err != nil {
		t.Fatalf("file w 写入 err=%v", err)
	}
	if buf, err := os.ReadFile(wPath); err != nil || string(buf) != "written-by-from-var" {
		t.Fatalf("file w 内容=%q err=%v", string(buf), err)
	}
	// 再次覆盖写，确认是覆盖而不是追加
	interp.Global().SetVar("biXDataVar", "overwrite")
	if _, err := biXCallHost(t, fn, "file", "w="+wPath, "from=biXDataVar"); err != nil {
		t.Fatalf("file w 覆盖写 err=%v", err)
	}
	if buf, _ := os.ReadFile(wPath); string(buf) != "overwrite" {
		t.Fatalf("file w 覆盖后内容=%q", string(buf))
	}

	// a=<path> from=<var>：追加写，使用 a 参数而不是 w 参数。
	aPath := filepath.Join(dir, "a-from-var.txt")
	if err := os.WriteFile(aPath, []byte("base"), 0644); err != nil {
		t.Fatalf("准备 a 文件失败: %v", err)
	}
	interp.Global().SetVar("biXDataVar", "append-data")
	if _, err := biXCallHost(t, fn, "file", "a="+aPath, "from=biXDataVar"); err != nil {
		t.Fatalf("file a 不应返回 err: %v", err)
	}
	if buf, _ := os.ReadFile(aPath); string(buf) != "baseappend-data" {
		t.Fatalf("file a 追加后内容=%q want baseappend-data", string(buf))
	}

	// c=<path> 创建文件（原实现误用 info 参数导致创建失败）。
	cPath := filepath.Join(dir, "created-by-c.txt")
	if _, err := biXCallHost(t, fn, "file", "c="+cPath); err != nil {
		t.Fatalf("file c 不应返回 err: %v", err)
	}
	if st, err := os.Stat(cPath); err != nil || st.IsDir() {
		t.Fatalf("file c 未创建文件: err=%v", err)
	}
	// 再次 c= 已存在文件：不应截断已有内容
	if err := os.WriteFile(cPath, []byte("keep"), 0644); err != nil {
		t.Fatalf("准备 c 已有文件失败: %v", err)
	}
	if _, err := biXCallHost(t, fn, "file", "c="+cPath); err != nil {
		t.Fatalf("file c 已存在 err=%v", err)
	}
	if buf, _ := os.ReadFile(cPath); string(buf) != "keep" {
		t.Fatalf("file c 不应截断已有文件, 内容=%q", string(buf))
	}
	// 以路径分隔符结尾时创建目录
	cDir := filepath.Join(dir, "created-dir") + string(os.PathSeparator)
	if _, err := biXCallHost(t, fn, "file", "c="+cDir); err != nil {
		t.Fatalf("file c 目录 err=%v", err)
	}
	if st, err := os.Stat(cDir); err != nil || !st.IsDir() {
		t.Fatalf("file c 未创建目录: err=%v", err)
	}

	// d 删除
	dPath := filepath.Join(dir, "to-delete.txt")
	if err := os.WriteFile(dPath, []byte("x"), 0644); err != nil {
		t.Fatalf("准备删除文件失败: %v", err)
	}
	if _, err := biXCallHost(t, fn, "file", "d="+dPath); err != nil {
		t.Fatalf("file d err=%v", err)
	}
	if _, err := os.Stat(dPath); !os.IsNotExist(err) {
		t.Fatal("file d 未删除文件")
	}
}

func TestBiXHostFileMoveCopyRename(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHostFunc(t, interp)
	dir := t.TempDir()

	writeFile := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatalf("准备 %s 失败: %v", name, err)
		}
		return p
	}

	// m 移动
	mSrc := writeFile("m-src.txt", "m")
	mDst := filepath.Join(dir, "moved", "m-dst.txt")
	if _, err := biXCallHost(t, fn, "file", "m="+mSrc, "goto="+mDst); err != nil {
		t.Fatalf("file m err=%v", err)
	}
	if _, err := os.Stat(mDst); err != nil {
		t.Fatalf("file m 目标不存在: %v", err)
	}
	if _, err := os.Stat(mSrc); !os.IsNotExist(err) {
		t.Fatal("file m 源文件仍存在")
	}
	// m 缺 goto
	mSrc2 := writeFile("m2-src.txt", "m2")
	if _, err := biXCallHost(t, fn, "file", "m="+mSrc2); err != nil {
		t.Fatalf("file m 缺 goto err=%v", err)
	}
	if _, err := os.Stat(mSrc2); err != nil {
		t.Fatal("file m 缺 goto 时源文件不应移动")
	}

	// cp 复制（文件与目录）
	cSrc := writeFile("cp-src.txt", "cp")
	cDst := filepath.Join(dir, "copied", "cp-dst.txt")
	if _, err := biXCallHost(t, fn, "file", "cp="+cSrc, "goto="+cDst); err != nil {
		t.Fatalf("file cp err=%v", err)
	}
	if buf, err := os.ReadFile(cDst); err != nil || string(buf) != "cp" {
		t.Fatalf("file cp 内容=%q err=%v", string(buf), err)
	}
	if _, err := os.Stat(cSrc); err != nil {
		t.Fatal("file cp 后源文件应保留")
	}
	// cp 缺 goto
	if _, err := biXCallHost(t, fn, "file", "cp="+cSrc); err != nil {
		t.Fatalf("file cp 缺 goto err=%v", err)
	}
	// 目录复制
	cpDirSrc := filepath.Join(dir, "cpdir")
	if err := os.MkdirAll(filepath.Join(cpDirSrc, "sub"), 0755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	writeFile(filepath.Join("cpdir", "a.txt"), "a")
	cpDirDst := filepath.Join(dir, "cpdir-dst")
	if _, err := biXCallHost(t, fn, "file", "cp="+cpDirSrc, "goto="+cpDirDst); err != nil {
		t.Fatalf("file cp dir err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(cpDirDst, "a.txt")); err != nil {
		t.Fatalf("目录复制失败: %v", err)
	}

	// renm 重命名
	rSrc := writeFile("rename-src.txt", "r")
	rDst := filepath.Join(dir, "renamed.txt")
	if _, err := biXCallHost(t, fn, "file", "renm="+rSrc, "goto="+rDst); err != nil {
		t.Fatalf("file renm err=%v", err)
	}
	if _, err := os.Stat(rDst); err != nil {
		t.Fatalf("renamed 文件不存在: %v", err)
	}
	if _, err := os.Stat(rSrc); !os.IsNotExist(err) {
		t.Fatal("file renm 源文件仍存在")
	}
	// renm 缺 goto
	rSrc2 := writeFile("rename2-src.txt", "r2")
	if _, err := biXCallHost(t, fn, "file", "renm="+rSrc2); err != nil {
		t.Fatalf("file renm 缺 goto err=%v", err)
	}
	if _, err := os.Stat(rSrc2); err != nil {
		t.Fatal("file renm 缺 goto 时源文件不应改名")
	}
}

func TestBiXHostZipUnzip(t *testing.T) {
	interp := biXNewInterp(t)
	fn := biXHostFunc(t, interp)
	dir := t.TempDir()

	zipSrc := filepath.Join(dir, "zs")
	if err := os.MkdirAll(zipSrc, 0755); err != nil {
		t.Fatalf("准备 zip 目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zipSrc, "a.txt"), []byte("A"), 0644); err != nil {
		t.Fatalf("准备 zip 文件失败: %v", err)
	}
	zipPath := filepath.Join(dir, "out.zip")
	if _, err := biXCallHost(t, fn, "zip", "src="+zipSrc, "dst="+zipPath); err != nil {
		t.Fatalf("host zip err=%v", err)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("host zip 未生成: %v", err)
	}

	unzipDst := filepath.Join(dir, "unzip")
	if _, err := biXCallHost(t, fn, "unzip", "src="+zipPath, "dst="+unzipDst); err != nil {
		t.Fatalf("host unzip err=%v", err)
	}
	if buf, err := os.ReadFile(filepath.Join(unzipDst, "zs", "a.txt")); err != nil || string(buf) != "A" {
		t.Fatalf("unzip 内容=%q err=%v", string(buf), err)
	}

	// 缺 src / 缺 dst 只打印，不执行
	if _, err := biXCallHost(t, fn, "zip"); err != nil {
		t.Fatalf("host zip 缺 src 不应返回 err: %v", err)
	}
	if _, err := biXCallHost(t, fn, "zip", "src="+zipSrc); err != nil {
		t.Fatalf("host zip 缺 dst 不应返回 err: %v", err)
	}
	if _, err := biXCallHost(t, fn, "unzip"); err != nil {
		t.Fatalf("host unzip 缺 src 不应返回 err: %v", err)
	}
	if _, err := biXCallHost(t, fn, "unzip", "src="+zipPath); err != nil {
		t.Fatalf("host unzip 缺 dst 不应返回 err: %v", err)
	}

	// 不存在的 src 解压 -> 打印错误，不 panic
	if _, err := biXCallHost(t, fn, "unzip", "src="+filepath.Join(dir, "no.zip"), "dst="+filepath.Join(dir, "no-dst")); err != nil {
		t.Fatalf("host unzip 不存在文件不应返回 err: %v", err)
	}
}

func TestBiXHostFnParams(t *testing.T) {
	// 所有网络方法先只测参数校验，避免真实外网访问
	if _, err := hostNsLookUp(nil); err == nil {
		t.Fatal("NsLookUp 缺参数应返回错误")
	}
	if _, err := hostNsLookUp([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("NsLookUp 类型错误应返回错误")
	}
	if _, err := hostNsLookUp([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("NsLookUp 参数过多应返回错误")
	}

	if _, err := hostWhois(nil); err == nil {
		t.Fatal("Whois 缺参数应返回错误")
	}
	if _, err := hostWhois([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("Whois 类型错误应返回错误")
	}
	if _, err := hostWhois([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("Whois 参数过多应返回错误")
	}

	if _, err := hostSearchPort(nil); err == nil {
		t.Fatal("SearchPort 缺参数应返回错误")
	}
	if _, err := hostSearchPort([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("SearchPort 类型错误应返回错误")
	}
	if _, err := hostSearchPort([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("SearchPort 参数过多应返回错误")
	}

	if _, err := hostWebSiteScanBadLink(nil); err == nil {
		t.Fatal("WebSiteScanBadLink 缺参数应返回错误")
	}
	if _, err := hostWebSiteScanBadLink([]interpreter.Value{"x"}); err == nil {
		t.Fatal("WebSiteScanBadLink 缺 depth 应返回错误")
	}
	if _, err := hostWebSiteScanBadLink([]interpreter.Value{int64(1), int64(1)}); err == nil {
		t.Fatal("WebSiteScanBadLink domain 类型错误应返回错误")
	}
	if _, err := hostWebSiteScanBadLink([]interpreter.Value{"x", "1"}); err == nil {
		t.Fatal("WebSiteScanBadLink depth 类型错误应返回错误")
	}

	if _, err := hostWebCertificateInfo(nil); err == nil {
		t.Fatal("WebCertificateInfo 缺参数应返回错误")
	}
	if _, err := hostWebCertificateInfo([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("WebCertificateInfo 类型错误应返回错误")
	}
	if _, err := hostWebCertificateInfo([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("WebCertificateInfo 参数过多应返回错误")
	}

	if _, err := hostWebScanUrl(nil); err == nil {
		t.Fatal("WebScanUrl 缺参数应返回错误")
	}
	if _, err := hostWebScanUrl([]interpreter.Value{"x"}); err == nil {
		t.Fatal("WebScanUrl 缺 depth 应返回错误")
	}
	if _, err := hostWebScanUrl([]interpreter.Value{int64(1), int64(1)}); err == nil {
		t.Fatal("WebScanUrl domain 类型错误应返回错误")
	}
	if _, err := hostWebScanUrl([]interpreter.Value{"x", "1"}); err == nil {
		t.Fatal("WebScanUrl depth 类型错误应返回错误")
	}

	// 已知实现/文档不一致：实现只接受 1 个参数，文档写的是 (domain, depth)
	if _, err := hostWebScanExtLinks(nil); err == nil {
		t.Fatal("WebScanExtLinks 缺参数应返回错误")
	}
	if _, err := hostWebScanExtLinks([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("WebScanExtLinks 类型错误应返回错误")
	}
	if _, err := hostWebScanExtLinks([]interpreter.Value{"a", "b"}); err == nil {
		t.Fatal("WebScanExtLinks 参数过多应返回错误（实现为1参数）")
	}

	if _, err := hostWebPageSpeedCheck(nil); err == nil {
		t.Fatal("WebPageSpeedCheck 缺参数应返回错误")
	}
	if _, err := hostWebPageSpeedCheck([]interpreter.Value{"x"}); err == nil {
		t.Fatal("WebPageSpeedCheck 缺 depth 应返回错误")
	}
	if _, err := hostWebPageSpeedCheck([]interpreter.Value{int64(1), int64(1)}); err == nil {
		t.Fatal("WebPageSpeedCheck domain 类型错误应返回错误")
	}
	if _, err := hostWebPageSpeedCheck([]interpreter.Value{"x", "1"}); err == nil {
		t.Fatal("WebPageSpeedCheck depth 类型错误应返回错误")
	}
}

func TestBiXHostFnLocalServer(t *testing.T) {
	// 只用 127.0.0.1 上的 httptest 站点，不访问真实外网
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/next" {
			_, _ = w.Write([]byte(`<html><body>next page</body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<html><body>
			<a href="/next">next</a>
			<a href="https://example.com/ext">ext</a>
			</body></html>`))
	}))
	defer srv.Close()

	if v, err := hostNsLookUp([]interpreter.Value{"127.0.0.1"}); err != nil || v != nil {
		t.Fatalf("NsLookUp(127.0.0.1): got=%v err=%v", v, err)
	}

	if v, err := hostWebSiteScanBadLink([]interpreter.Value{srv.URL, int64(0)}); err != nil || v != nil {
		t.Fatalf("WebSiteScanBadLink depth0: got=%v err=%v", v, err)
	}
	if v, err := hostWebSiteScanBadLink([]interpreter.Value{srv.URL, int64(1)}); err != nil || v != nil {
		t.Fatalf("WebSiteScanBadLink depth1: got=%v err=%v", v, err)
	}
	if v, err := hostWebScanUrl([]interpreter.Value{srv.URL, int64(0)}); err != nil || v != nil {
		t.Fatalf("WebScanUrl: got=%v err=%v", v, err)
	}
	if v, err := hostWebScanExtLinks([]interpreter.Value{srv.URL}); err != nil || v != nil {
		t.Fatalf("WebScanExtLinks: got=%v err=%v", v, err)
	}
	if v, err := hostWebPageSpeedCheck([]interpreter.Value{srv.URL, int64(1)}); err != nil || v != nil {
		t.Fatalf("WebPageSpeedCheck: got=%v err=%v", v, err)
	}
	// 不可达站点：内部只打印错误，不返回 error
	if v, err := hostWebSiteScanBadLink([]interpreter.Value{"http://127.0.0.1:1/x", int64(0)}); err != nil || v != nil {
		t.Fatalf("不可达站点现状: got=%v err=%v", v, err)
	}
}

func TestBiXHostFnCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	v, err := hostWebCertificateInfo([]interpreter.Value{srv.URL})
	if err != nil {
		t.Fatalf("WebCertificateInfo err=%v", err)
	}
	dict, ok := v.(interpreter.DictType)
	if !ok {
		t.Fatalf("WebCertificateInfo 返回类型=%T", v)
	}
	if dict["Url"] != srv.URL {
		t.Fatalf("证书 Url=%v want %s", dict["Url"], srv.URL)
	}
	// 自签证书在默认校验下不被信任，gathertool.GetCertificateInfo 返回零值（bool 被忽略），
	// 因此 Issuer 等字段为空。这里按真实行为断言。
	for _, key := range []string{"EffectiveTime", "NotBefore", "NotAfter", "DNSName", "OCSPServer", "CRLDistributionPoints", "Issuer", "IssuingCertificateURL", "PublicKeyAlgorithm", "Subject", "Version", "SignatureAlgorithm"} {
		if _, ok := dict[key]; !ok {
			t.Fatalf("WebCertificateInfo 缺少 key %s", key)
		}
	}
	if dict["Issuer"] != "" {
		t.Fatalf("自签证书 Issuer=%v want 空", dict["Issuer"])
	}

	if _, err := hostWebCertificateInfo([]interpreter.Value{"http://127.0.0.1:1/x"}); err != nil {
		t.Fatalf("不可达域名不应返回 err: %v", err)
	}
}

func TestBiXHostPortScanGuard(t *testing.T) {
	// 完整端口扫描不在测试内执行（65536 个端口、每个 Dial 超时 4s）；这里验证固定 worker pool
	// 在受限端口范围内的行为，确保不会为每个端口创建 goroutine。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听本地端口失败: %v", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	if got := scanPortRange("127.0.0.1", port, port, 4); len(got) != 1 || got[0] != port {
		t.Fatalf("scanPortRange 开放端口=%v want [%d]", got, port)
	}
	// workers<1 时会被规整为 1，仍能扫描
	if got := scanPortRange("127.0.0.1", port, port, 0); len(got) != 1 || got[0] != port {
		t.Fatalf("scanPortRange workers=0 开放端口=%v want [%d]", got, port)
	}
	// 非法/倒置范围直接返回空，不阻塞
	if got := scanPortRange("127.0.0.1", 70000, 80000, 4); len(got) != 0 {
		t.Fatalf("scanPortRange 越界范围=%v want 空", got)
	}
	if got := scanPortRange("127.0.0.1", 10, 9, 4); len(got) != 0 {
		t.Fatalf("scanPortRange 倒置范围=%v want 空", got)
	}
	// 参数校验分支：空 ip 在进入扫描前返回错误
	if _, err := hostSearchPort([]interpreter.Value{""}); err == nil {
		t.Fatal("SearchPort 空 ip 应返回错误")
	}
}
