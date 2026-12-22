package host

// 本文件由 host 测试 Agent 新增（前缀 ihX），只做白盒测试，不改生产代码。
// 规则：t.TempDir() 数据、无真实外网、无真实弹窗、无 TestMain。
// 弹窗调用现可通过 ui.go 的 DialogUI seam 注入测试（见 zz_host_ui_test.go 的 SetDialogUI(fake)，
// 以及 CHROMEBOT_HEADLESS=1）；仍无法自动化的是 dialog_box.go 的 Win32 窗口过程 wndProc 与
// 消息循环，它们必须依赖真实桌面会话。

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"ChromeBot/utils"
)

// ihXWriteFile 在指定路径写入内容（父目录不存在时创建）。
func ihXWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("ihXWriteFile: MkdirAll(%q) 失败: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("ihXWriteFile: WriteFile(%q) 失败: %v", path, err)
	}
}

// ihXReadFile 读取文件内容。
func ihXReadFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ihXReadFile: ReadFile(%q) 失败: %v", path, err)
	}
	return string(b)
}

// ihXMakeZip 在 zipPath 处构造一个 zip，entries 为 "zip 内文件名" -> 内容。
// 文件名以 "/" 结尾表示目录条目。
func ihXMakeZip(t *testing.T, zipPath string, entries map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(zipPath), 0755); err != nil {
		t.Fatalf("ihXMakeZip: MkdirAll 失败: %v", err)
	}
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("ihXMakeZip: Create(%q) 失败: %v", zipPath, err)
	}
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			_ = f.Close()
			t.Fatalf("ihXMakeZip: Create 条目 %q 失败: %v", name, err)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if _, err := w.Write([]byte(entries[name])); err != nil {
			_ = f.Close()
			t.Fatalf("ihXMakeZip: 写入条目 %q 失败: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		t.Fatalf("ihXMakeZip: 关闭 zip writer 失败: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("ihXMakeZip: 关闭文件失败: %v", err)
	}
}

// ihXZipNames 返回 zip 内所有条目名。
func ihXZipNames(t *testing.T, zipPath string) []string {
	t.Helper()
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("ihXZipNames: OpenReader(%q) 失败: %v", zipPath, err)
	}
	defer r.Close()
	names := make([]string, 0, len(r.File))
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

// ihXPaths 把 SearchFilesDir 结果转换为排序后的路径列表，便于比较。
func ihXPaths(results []SearchResult) []string {
	ps := make([]string, 0, len(results))
	for _, r := range results {
		ps = append(ps, filepath.Clean(r.Path))
	}
	sort.Strings(ps)
	return ps
}

func TestIhXCheckPath(t *testing.T) {
	tmp := t.TempDir()
	oldScriptDir := utils.ScriptDir
	utils.ScriptDir = tmp
	t.Cleanup(func() { utils.ScriptDir = oldScriptDir })

	dir := filepath.Join(tmp, "sub")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	file := filepath.Join(tmp, "a.txt")
	ihXWriteFile(t, file, "x")

	missingAbs := filepath.Join(tmp, "ghost", "none.txt")
	cases := []struct {
		name     string
		input    string
		wantPath string
		wantType int
	}{
		{"空串返回脚本目录", "", filepath.Clean(tmp), 2},
		{"绝对目录", dir, filepath.Clean(dir), 2},
		{"绝对文件", file, filepath.Clean(file), 1},
		{"不存在默认为目录", missingAbs, filepath.Clean(missingAbs), 2},
		{"相对目录按脚本目录解析", "sub", filepath.Clean(filepath.Join(tmp, "sub")), 2},
		{"相对文件按脚本目录解析", "a.txt", filepath.Clean(filepath.Join(tmp, "a.txt")), 1},
		{"带点号的路径会被 Clean", filepath.Join(tmp, "sub", "..", "a.txt"), filepath.Clean(file), 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotPath, gotType := CheckPath(c.input)
			if gotPath != c.wantPath {
				t.Fatalf("CheckPath(%q) path = %q, 期望 %q", c.input, gotPath, c.wantPath)
			}
			if gotType != c.wantType {
				t.Fatalf("CheckPath(%q) type = %d, 期望 %d", c.input, gotType, c.wantType)
			}
		})
	}
}

func TestIhXGetFileInfo(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "info.txt")
	ihXWriteFile(t, file, "abcd")

	info, err := GetFileInfo(file)
	if err != nil {
		t.Fatalf("GetFileInfo(%q) 意外错误: %v", file, err)
	}
	if info == nil {
		t.Fatalf("GetFileInfo(%q) 返回 nil", file)
	}

	if got, want := info["name"], "info.txt"; got != want {
		t.Fatalf("name = %v, 期望 %v", got, want)
	}
	if got, want := info["path"], file; got != want {
		t.Fatalf("path = %v, 期望 %v", got, want)
	}
	size, ok := info["size"].(int64)
	if !ok {
		t.Fatalf("size 类型错误: %T", info["size"])
	}
	if size != 4 {
		t.Fatalf("size = %d, 期望 4", size)
	}
	if got, want := info["sizeStr"], "4 B"; got != want {
		t.Fatalf("sizeStr = %v, 期望 %v", got, want)
	}
	if got, want := info["isdir"], false; got != want {
		t.Fatalf("isdir = %v, 期望 %v", got, want)
	}
	modtime, ok := info["modtime"].(string)
	if !ok {
		t.Fatalf("modtime 类型错误: %T", info["modtime"])
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`).MatchString(modtime) {
		t.Fatalf("modtime 格式异常: %q", modtime)
	}
	mode, ok := info["mode"].(string)
	if !ok || mode == "" {
		t.Fatalf("mode = %v, 期望非空字符串", info["mode"])
	}

	dirInfo, err := GetFileInfo(tmp)
	if err != nil {
		t.Fatalf("GetFileInfo(目录) 意外错误: %v", err)
	}
	if got, want := dirInfo["isdir"], true; got != want {
		t.Fatalf("目录 isdir = %v, 期望 %v", got, want)
	}

	if _, err := GetFileInfo(filepath.Join(tmp, "nope.txt")); err == nil {
		t.Fatalf("GetFileInfo(不存在文件) 期望 error, 实际 nil")
	}
}

func TestIhXGetDirInfo(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "d")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	ihXWriteFile(t, filepath.Join(dir, "a.txt"), "1")
	ihXWriteFile(t, filepath.Join(dir, "b.txt"), "22")

	info, err := GetDirInfo(dir)
	if err != nil {
		t.Fatalf("GetDirInfo(%q) 意外错误: %v", dir, err)
	}
	if got, want := info["name"], "d"; got != want {
		t.Fatalf("name = %v, 期望 %v", got, want)
	}
	if got, want := info["path"], dir; got != want {
		t.Fatalf("path = %v, 期望 %v", got, want)
	}
	if got, want := info["dircount"], 1; got != want {
		t.Fatalf("dircount = %v, 期望 %v", got, want)
	}
	if got, want := info["filecount"], 2; got != want {
		t.Fatalf("filecount = %v, 期望 %v", got, want)
	}
	if got, want := info["count"], 3; got != want {
		t.Fatalf("count = %v, 期望 %v", got, want)
	}
	if got, want := info["isdir"], true; got != want {
		t.Fatalf("isdir = %v, 期望 %v", got, want)
	}

	// 记录当前行为：把文件路径传给 GetDirInfo 不会返回错误，而是返回 isdir=false、
	// 计数全为 0 的误导性结果（见 findings）。
	f := filepath.Join(dir, "a.txt")
	fileAsDir, err := GetDirInfo(f)
	if err != nil {
		t.Fatalf("GetDirInfo(文件路径) 当前行为应为 nil error, 实际: %v", err)
	}
	if got, want := fileAsDir["isdir"], false; got != want {
		t.Fatalf("文件路径 isdir = %v, 期望 %v", got, want)
	}
	if got := fileAsDir["count"]; got != 0 {
		t.Fatalf("文件路径 count = %v, 期望 0（当前缺陷行为）", got)
	}

	if _, err := GetDirInfo(filepath.Join(tmp, "ghost")); err == nil {
		t.Fatalf("GetDirInfo(不存在目录) 期望 error, 实际 nil")
	}
}

func TestIhXSearchFilesDir(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "root")
	ihXWriteFile(t, filepath.Join(root, "alpha.txt"), "a")
	ihXWriteFile(t, filepath.Join(root, "MiXeD.TXT"), "m")
	ihXWriteFile(t, filepath.Join(root, "sub", "needle.txt"), "n")
	ihXWriteFile(t, filepath.Join(root, "sub", "deep", "needle2.log"), "n2")

	cases := []struct {
		name      string
		keyword   string
		recursive bool
		ignore    bool
		want      int
		wantPaths []string
	}{
		{"命中不递归", "alpha", false, false, 1, []string{filepath.Join(root, "alpha.txt")}},
		{"未命中不递归", "needle", false, false, 0, nil},
		{"递归命中子目录", "needle", true, false, 2, []string{
			filepath.Join(root, "sub", "needle.txt"),
			filepath.Join(root, "sub", "deep", "needle2.log"),
		}},
		{"忽略大小写命中", "mixed", false, true, 1, []string{filepath.Join(root, "MiXeD.TXT")}},
		{"区分大小写未命中", "mixed", false, false, 0, nil},
		{"空关键词匹配全部顶层", "", false, false, 3, []string{
			filepath.Join(root, "alpha.txt"),
			filepath.Join(root, "MiXeD.TXT"),
			filepath.Join(root, "sub"),
		}},
		{"空关键词匹配全部递归", "", true, false, 6, []string{
			filepath.Join(root, "alpha.txt"),
			filepath.Join(root, "MiXeD.TXT"),
			filepath.Join(root, "sub"),
			filepath.Join(root, "sub", "needle.txt"),
			filepath.Join(root, "sub", "deep"),
			filepath.Join(root, "sub", "deep", "needle2.log"),
		}},
		{"目录名命中", "sub", false, false, 1, []string{filepath.Join(root, "sub")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := SearchFilesDir(root, c.keyword, c.recursive, c.ignore)
			if err != nil {
				t.Fatalf("SearchFilesDir(%q) 意外错误: %v", c.keyword, err)
			}
			if len(res) != c.want {
				t.Fatalf("SearchFilesDir(%q, rec=%v, ignore=%v) 命中 %d 条, 期望 %d; 结果=%v",
					c.keyword, c.recursive, c.ignore, len(res), c.want, ihXPaths(res))
			}
			if c.wantPaths != nil {
				got := ihXPaths(res)
				want := append([]string(nil), c.wantPaths...)
				sort.Strings(want)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("SearchFilesDir(%q) 路径 = %v, 期望 %v", c.keyword, got, want)
				}
			}
			for _, r := range res {
				if r.Name == "" {
					t.Fatalf("结果 Name 为空: %+v", r)
				}
			}
		})
	}

	if _, err := SearchFilesDir(filepath.Join(tmp, "ghost"), "x", true, true); err == nil {
		t.Fatalf("SearchFilesDir(不存在根目录) 期望 error, 实际 nil")
	}
}

func TestIhXCreateAndDelete(t *testing.T) {
	tmp := t.TempDir()
	nested := filepath.Join(tmp, "a", "b", "c")
	if err := CreateDir(nested); err != nil {
		t.Fatalf("CreateDir(%q) 意外错误: %v", nested, err)
	}
	if st, err := os.Stat(nested); err != nil || !st.IsDir() {
		t.Fatalf("CreateDir 后 Stat 失败或不是目录: st=%v err=%v", st, err)
	}
	if err := CreateDir(nested); err != nil {
		t.Fatalf("CreateDir 重复调用应幂等, 实际 error: %v", err)
	}

	file := filepath.Join(tmp, "x", "y.txt")
	if err := CreateFile(file); err != nil {
		t.Fatalf("CreateFile(%q) 意外错误: %v", file, err)
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatalf("CreateFile 后 Stat(%q) 失败: %v", file, err)
	}
	if st.Size() != 0 {
		t.Fatalf("CreateFile 后大小 = %d, 期望 0", st.Size())
	}

	blocker := filepath.Join(tmp, "blocker.txt")
	ihXWriteFile(t, blocker, "b")
	if err := CreateDir(filepath.Join(blocker, "sub")); err == nil {
		t.Fatalf("CreateDir(父路径是文件) 期望 error, 实际 nil")
	}
	if err := CreateFile(filepath.Join(blocker, "sub.txt")); err == nil {
		t.Fatalf("CreateFile(父路径是文件) 期望 error, 实际 nil")
	}

	if err := DeleteFile(filepath.Join(tmp, "x")); err != nil {
		t.Fatalf("DeleteFile(%q) 意外错误: %v", filepath.Join(tmp, "x"), err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "x")); !os.IsNotExist(err) {
		t.Fatalf("DeleteFile 后文件仍存在: err=%v", err)
	}
	if err := DeleteFile(filepath.Join(tmp, "ghost")); err != nil {
		t.Fatalf("DeleteFile(不存在路径) 按 os.RemoveAll 语义应 nil, 实际: %v", err)
	}
}

func TestIhXMoveFile(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src.txt")
	ihXWriteFile(t, src, "move-me")
	dst := filepath.Join(tmp, "nested", "dst.txt")
	if err := MoveFile(src, dst); err != nil {
		t.Fatalf("MoveFile(%q,%q) 意外错误: %v", src, dst, err)
	}
	if got := ihXReadFile(t, dst); got != "move-me" {
		t.Fatalf("移动后内容 = %q, 期望 %q", got, "move-me")
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("移动后源文件仍存在: err=%v", err)
	}

	if err := MoveFile(filepath.Join(tmp, "ghost.txt"), filepath.Join(tmp, "g2.txt")); err == nil {
		t.Fatalf("MoveFile(源不存在) 期望 error, 实际 nil")
	}

	blocker := filepath.Join(tmp, "blocker.txt")
	ihXWriteFile(t, blocker, "b")
	f2 := filepath.Join(tmp, "f2.txt")
	ihXWriteFile(t, f2, "c")
	if err := MoveFile(f2, filepath.Join(blocker, "z.txt")); err == nil {
		t.Fatalf("MoveFile(目标父路径是文件) 期望 error, 实际 nil")
	}

	// 自移动：不应损坏文件内容。
	self := filepath.Join(tmp, "self.txt")
	ihXWriteFile(t, self, "self-data")
	if err := MoveFile(self, self); err != nil {
		t.Fatalf("MoveFile(自身) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, self); got != "self-data" {
		t.Fatalf("自移动后内容 = %q, 期望 %q", got, "self-data")
	}

	// 移动目录
	dirSrc := filepath.Join(tmp, "d1")
	ihXWriteFile(t, filepath.Join(dirSrc, "z.txt"), "z")
	dirDst := filepath.Join(tmp, "d2")
	if err := MoveFile(dirSrc, dirDst); err != nil {
		t.Fatalf("MoveFile(目录) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, filepath.Join(dirDst, "z.txt")); got != "z" {
		t.Fatalf("移动目录后内容 = %q, 期望 %q", got, "z")
	}
}

func TestIhXCopyFile(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src.txt")
	ihXWriteFile(t, src, "copy-me")
	dst := filepath.Join(tmp, "out", "dst.txt")
	if err := CopyFile(src, dst); err != nil {
		t.Fatalf("CopyFile(%q,%q) 意外错误: %v", src, dst, err)
	}
	if got := ihXReadFile(t, dst); got != "copy-me" {
		t.Fatalf("复制后内容 = %q, 期望 %q", got, "copy-me")
	}
	if got := ihXReadFile(t, src); got != "copy-me" {
		t.Fatalf("复制后源内容 = %q, 期望 %q", got, "copy-me")
	}

	// 覆盖已存在的目标
	over := filepath.Join(tmp, "over.txt")
	ihXWriteFile(t, over, "old-content")
	if err := CopyFile(src, over); err != nil {
		t.Fatalf("CopyFile(覆盖) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, over); got != "copy-me" {
		t.Fatalf("覆盖后内容 = %q, 期望 %q", got, "copy-me")
	}

	if err := CopyFile(filepath.Join(tmp, "ghost.txt"), filepath.Join(tmp, "g.txt")); err == nil {
		t.Fatalf("CopyFile(源不存在) 期望 error, 实际 nil")
	}

	blocker := filepath.Join(tmp, "blocker.txt")
	ihXWriteFile(t, blocker, "b")
	if err := CopyFile(src, filepath.Join(blocker, "dst.txt")); err == nil {
		t.Fatalf("CopyFile(目标父路径是文件) 期望 error, 实际 nil")
	}

	// 自复制：应返回明确错误，且源文件内容不得被截断（P1 修复）。
	self := filepath.Join(tmp, "self.txt")
	ihXWriteFile(t, self, "self-data")
	if err := CopyFile(self, self); err == nil {
		t.Fatalf("CopyFile(自身) 期望 error, 实际 nil")
	}
	if got := ihXReadFile(t, self); got != "self-data" {
		t.Fatalf("CopyFile(自身) 后内容 = %q, 期望 %q（源文件不得被清空）", got, "self-data")
	}

	// 目录自复制同样应返回错误，且源目录内容保持不变。
	selfDir := filepath.Join(tmp, "selfdir")
	ihXWriteFile(t, filepath.Join(selfDir, "keep.txt"), "keep")
	if err := CopyFile(selfDir, selfDir); err == nil {
		t.Fatalf("CopyFile(目录自身) 期望 error, 实际 nil")
	}
	if got := ihXReadFile(t, filepath.Join(selfDir, "keep.txt")); got != "keep" {
		t.Fatalf("目录自复制后 keep.txt = %q, 期望 %q", got, "keep")
	}

	// 目录递归复制
	srcDir := filepath.Join(tmp, "srcdir")
	ihXWriteFile(t, filepath.Join(srcDir, "a.txt"), "A")
	ihXWriteFile(t, filepath.Join(srcDir, "sub", "b.txt"), "B")
	dstDir := filepath.Join(tmp, "dstdir")
	if err := CopyFile(srcDir, dstDir); err != nil {
		t.Fatalf("CopyFile(目录) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, filepath.Join(dstDir, "a.txt")); got != "A" {
		t.Fatalf("目录复制 a.txt = %q, 期望 %q", got, "A")
	}
	if got := ihXReadFile(t, filepath.Join(dstDir, "sub", "b.txt")); got != "B" {
		t.Fatalf("目录复制 sub/b.txt = %q, 期望 %q", got, "B")
	}

	// 目录递归复制中子目录创建失败分支
	dstBlocked := filepath.Join(tmp, "dblocked")
	if err := os.MkdirAll(dstBlocked, 0755); err != nil {
		t.Fatalf("准备 dblocked 失败: %v", err)
	}
	ihXWriteFile(t, filepath.Join(dstBlocked, "sub"), "i-am-a-file")
	if err := CopyFile(srcDir, dstBlocked); err == nil {
		t.Fatalf("CopyFile(子目录目标是文件) 期望 error, 实际 nil")
	}

	// 目录复制中单文件创建失败分支
	srcOne := filepath.Join(tmp, "srcOne")
	ihXWriteFile(t, filepath.Join(srcOne, "one.txt"), "1")
	dstOne := filepath.Join(tmp, "dstOne")
	if err := os.MkdirAll(filepath.Join(dstOne, "one.txt"), 0755); err != nil {
		t.Fatalf("准备 dstOne/one.txt 目录失败: %v", err)
	}
	if err := CopyFile(srcOne, dstOne); err == nil {
		t.Fatalf("CopyFile(文件目标位置是目录) 期望 error, 实际 nil")
	}
}

func TestIhXReadWriteAppendRename(t *testing.T) {
	tmp := t.TempDir()
	f := filepath.Join(tmp, "rw.txt")
	ihXWriteFile(t, f, "hello")
	got, err := ReadFileToString(f)
	if err != nil {
		t.Fatalf("ReadFileToString(%q) 意外错误: %v", f, err)
	}
	if got != "hello" {
		t.Fatalf("ReadFileToString = %q, 期望 %q", got, "hello")
	}
	if _, err := ReadFileToString(filepath.Join(tmp, "ghost.txt")); err == nil {
		t.Fatalf("ReadFileToString(不存在) 期望 error, 实际 nil")
	}

	blob := filepath.Join(tmp, "deep", "over.txt")
	if err := WriteFileOverwrite(blob, "v1"); err != nil {
		t.Fatalf("WriteFileOverwrite 首次写入失败: %v", err)
	}
	if err := WriteFileOverwrite(blob, "v2-longer"); err != nil {
		t.Fatalf("WriteFileOverwrite 覆盖失败: %v", err)
	}
	if got := ihXReadFile(t, blob); got != "v2-longer" {
		t.Fatalf("覆盖写入 = %q, 期望 %q", got, "v2-longer")
	}
	blocker := filepath.Join(tmp, "blocker.txt")
	ihXWriteFile(t, blocker, "b")
	if err := WriteFileOverwrite(filepath.Join(blocker, "x.txt"), "x"); err == nil {
		t.Fatalf("WriteFileOverwrite(父路径是文件) 期望 error, 实际 nil")
	}

	app := filepath.Join(tmp, "app", "log.txt")
	if err := AppendToFile(app, "a"); err != nil {
		t.Fatalf("AppendToFile 首次(建文件)失败: %v", err)
	}
	if err := AppendToFile(app, "b"); err != nil {
		t.Fatalf("AppendToFile 追加失败: %v", err)
	}
	if got := ihXReadFile(t, app); got != "ab" {
		t.Fatalf("追加结果 = %q, 期望 %q", got, "ab")
	}
	if err := AppendToFile(filepath.Join(blocker, "x.txt"), "x"); err == nil {
		t.Fatalf("AppendToFile(父路径是文件) 期望 error, 实际 nil")
	}

	oldPath := filepath.Join(tmp, "old.txt")
	ihXWriteFile(t, oldPath, "rename-me")
	newPath := filepath.Join(tmp, "newdir", "new.txt")
	if err := RenameOrMove(oldPath, newPath); err != nil {
		t.Fatalf("RenameOrMove 意外错误: %v", err)
	}
	if got := ihXReadFile(t, newPath); got != "rename-me" {
		t.Fatalf("重命名后内容 = %q, 期望 %q", got, "rename-me")
	}
	if err := RenameOrMove(filepath.Join(tmp, "ghost.txt"), filepath.Join(tmp, "n2.txt")); err == nil {
		t.Fatalf("RenameOrMove(源不存在) 期望 error, 实际 nil")
	}
	if err := RenameOrMove(newPath, filepath.Join(blocker, "n3.txt")); err == nil {
		t.Fatalf("RenameOrMove(目标父路径是文件) 期望 error, 实际 nil")
	}
}

func TestIhXCalcDirSizeParallel(t *testing.T) {
	tmp := t.TempDir()
	empty := filepath.Join(tmp, "empty")
	if err := os.MkdirAll(empty, 0755); err != nil {
		t.Fatalf("准备空目录失败: %v", err)
	}
	if got := calcDirSizeParallel(empty); got != 0 {
		t.Fatalf("空目录大小 = %d, 期望 0", got)
	}

	root := filepath.Join(tmp, "root")
	ihXWriteFile(t, filepath.Join(root, "a.bin"), strings.Repeat("a", 100))
	ihXWriteFile(t, filepath.Join(root, "b.bin"), strings.Repeat("b", 200))
	ihXWriteFile(t, filepath.Join(root, "sub", "c.bin"), strings.Repeat("c", 50))
	if got := calcDirSizeParallel(root); got != 350 {
		t.Fatalf("calcDirSizeParallel = %d, 期望 350", got)
	}

	// 再次调用验证全局 channel/waitgroup 重置后可复用
	if got := calcDirSizeParallel(root); got != 350 {
		t.Fatalf("第二次 calcDirSizeParallel = %d, 期望 350", got)
	}

	if got := calcDirSizeParallel(filepath.Join(tmp, "ghost")); got != 0 {
		t.Fatalf("不存在目录大小 = %d, 期望 0", got)
	}
}

func TestIhXFormatSize(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{-1, "-1 B"},
		{0, "0 B"},
		{1, "1 B"},
		{1023, "1023 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1024 * 1024, "1.00 MB"},
		{3*1024*1024 + 512*1024, "3.50 MB"},
		{1024 * 1024 * 1024, "1.00 GB"},
		{1024 * 1024 * 1024 * 1024, "1.00 TB"},
	}
	for _, c := range cases {
		if got := formatSize(c.in); got != c.want {
			t.Fatalf("formatSize(%d) = %q, 期望 %q", c.in, got, c.want)
		}
	}

	// 边界记录：>= 1PB 时单位数组越界 panic（见 findings P2）。
	recovered := false
	func() {
		defer func() {
			if r := recover(); r != nil {
				recovered = true
				t.Logf("formatSize(1<<50) panic 记录: %v", r)
			}
		}()
		_ = formatSize(1 << 50)
	}()
	if !recovered {
		t.Fatalf("formatSize(1<<50) 当前实现应 panic（越界），实际未 panic")
	}
}

func TestIhXDiroFile(t *testing.T) {
	if got, want := dirOrFile(true), "\u76ee\u5f55"; got != want {
		t.Fatalf("dirOrFile(true) = %q, 期望 %q", got, want)
	}
	if got, want := dirOrFile(false), "\u6587\u4ef6"; got != want {
		t.Fatalf("dirOrFile(false) = %q, 期望 %q", got, want)
	}
}

func TestIhXErrorBranches(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "adir")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}

	// CreateFile 的 os.Create 失败分支：目标本身是已存在的目录。
	if err := CreateFile(dir); err == nil {
		t.Fatalf("CreateFile(已存在目录) 期望 error, 实际 nil")
	}

	// copyFile 的 os.Open 失败分支（绕过导出函数的 Stat 前置检查）。
	if err := copyFile(filepath.Join(tmp, "ghost-src"), filepath.Join(tmp, "dst")); err == nil {
		t.Fatalf("copyFile(源不存在) 期望 error, 实际 nil")
	}

	// copyFile 直接调用时的自复制保护：返回 error 且不截断源文件。
	selfFile := filepath.Join(tmp, "self-direct.txt")
	ihXWriteFile(t, selfFile, "direct")
	if err := copyFile(selfFile, selfFile); err == nil {
		t.Fatalf("copyFile(自身) 期望 error, 实际 nil")
	}
	if got := ihXReadFile(t, selfFile); got != "direct" {
		t.Fatalf("copyFile(自身) 后内容 = %q, 期望 %q", got, "direct")
	}

	// copyDir 的 os.ReadDir 失败分支。
	if err := copyDir(filepath.Join(tmp, "ghost-dir"), filepath.Join(tmp, "dst-dir")); err == nil {
		t.Fatalf("copyDir(源目录不存在) 期望 error, 实际 nil")
	}

	// copyDir 直接调用时的自复制保护。
	selfDirDirect := filepath.Join(tmp, "self-dir-direct")
	ihXWriteFile(t, filepath.Join(selfDirDirect, "d.txt"), "dir")
	if err := copyDir(selfDirDirect, selfDirDirect); err == nil {
		t.Fatalf("copyDir(自身) 期望 error, 实际 nil")
	}
	if got := ihXReadFile(t, filepath.Join(selfDirDirect, "d.txt")); got != "dir" {
		t.Fatalf("copyDir(自身) 后 d.txt = %q, 期望 %q", got, "dir")
	}

	// AppendToFile 的 os.OpenFile 失败分支：目标本身是目录。
	if err := AppendToFile(dir, "x"); err == nil {
		t.Fatalf("AppendToFile(目录) 期望 error, 实际 nil")
	}
}

func TestIhXLS(t *testing.T) {
	tmp := t.TempDir()
	ihXWriteFile(t, filepath.Join(tmp, "a.txt"), "abc")
	ihXWriteFile(t, filepath.Join(tmp, "sub", "b.txt"), "12345")

	outPath := filepath.Join(tmp, "ls.out")
	outFile, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("创建输出文件失败: %v", err)
	}
	oldStdout := os.Stdout
	os.Stdout = outFile
	lsErr := LS(tmp)
	os.Stdout = oldStdout
	if closeErr := outFile.Close(); closeErr != nil {
		t.Fatalf("关闭输出文件失败: %v", closeErr)
	}
	if lsErr != nil {
		t.Fatalf("LS(%q) 意外错误: %v", tmp, lsErr)
	}

	out := ihXReadFile(t, outPath)
	for _, want := range []string{"a.txt", "sub", "5 B", "8 B", "\u76ee\u5f55\u603b\u5927\u5c0f"} {
		if !strings.Contains(out, want) {
			t.Fatalf("LS 输出缺少 %q; 实际输出:\n%s", want, out)
		}
	}

	if err := LS(filepath.Join(tmp, "ghost")); err == nil {
		t.Fatalf("LS(不存在目录) 期望 error, 实际 nil")
	}
	if err := LS(filepath.Join(tmp, "a.txt")); err == nil {
		t.Fatalf("LS(文件路径) 期望 Readdir error, 实际 nil")
	}
}

func TestIhXZipUnzipRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	ihXWriteFile(t, filepath.Join(srcDir, "a.txt"), "aaa")
	ihXWriteFile(t, filepath.Join(srcDir, "empty.txt"), "")
	ihXWriteFile(t, filepath.Join(srcDir, "sub", "b.txt"), "bbb")

	zipDir := filepath.Join(tmp, "dir.zip")
	if err := Zip(srcDir, zipDir); err != nil {
		t.Fatalf("Zip(目录) 意外错误: %v", err)
	}
	names := ihXZipNames(t, zipDir)
	for _, want := range []string{"src/a.txt", "src/empty.txt", "src/sub/b.txt"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("zip 条目缺少 %q; 实际条目: %v", want, names)
		}
	}

	dstDir := filepath.Join(tmp, "dst")
	if err := Unzip(zipDir, dstDir); err != nil {
		t.Fatalf("Unzip(目录 zip) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, filepath.Join(dstDir, "src", "a.txt")); got != "aaa" {
		t.Fatalf("解压 a.txt = %q, 期望 %q", got, "aaa")
	}
	if got := ihXReadFile(t, filepath.Join(dstDir, "src", "sub", "b.txt")); got != "bbb" {
		t.Fatalf("解压 sub/b.txt = %q, 期望 %q", got, "bbb")
	}
	emptySt, err := os.Stat(filepath.Join(dstDir, "src", "empty.txt"))
	if err != nil {
		t.Fatalf("解压空文件 Stat 失败: %v", err)
	}
	if emptySt.Size() != 0 {
		t.Fatalf("解压空文件大小 = %d, 期望 0", emptySt.Size())
	}

	// 单文件压缩 + 解压
	singleDir := filepath.Join(tmp, "single.zip")
	if err := Zip(filepath.Join(srcDir, "a.txt"), singleDir); err != nil {
		t.Fatalf("Zip(单文件) 意外错误: %v", err)
	}
	singleNames := ihXZipNames(t, singleDir)
	if len(singleNames) != 1 || singleNames[0] != "a.txt" {
		t.Fatalf("单文件 zip 条目 = %v, 期望 [a.txt]", singleNames)
	}
	dstSingle := filepath.Join(tmp, "dstSingle")
	if err := Unzip(singleDir, dstSingle); err != nil {
		t.Fatalf("Unzip(单文件 zip) 意外错误: %v", err)
	}
	if got := ihXReadFile(t, filepath.Join(dstSingle, "a.txt")); got != "aaa" {
		t.Fatalf("单文件解压 = %q, 期望 %q", got, "aaa")
	}
}

func TestIhXZipUnzipErrors(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	ihXWriteFile(t, filepath.Join(srcDir, "a.txt"), "aaa")
	zipPath := filepath.Join(tmp, "ok.zip")
	if err := Zip(srcDir, zipPath); err != nil {
		t.Fatalf("准备 zip 失败: %v", err)
	}

	// 源不存在：返回 error，但目标 zip 已被提前创建（记录该副作用）。
	ghostZip := filepath.Join(tmp, "ghost.zip")
	if err := Zip(filepath.Join(tmp, "ghost-src"), ghostZip); err == nil {
		t.Fatalf("Zip(源不存在) 期望 error, 实际 nil")
	}
	if _, err := os.Stat(ghostZip); err != nil {
		t.Fatalf("Zip(源不存在) 当前实现会留下空 zip 文件, 实际 Stat: %v", err)
	}

	// 目标父目录不存在
	if err := Zip(srcDir, filepath.Join(tmp, "missingdir", "x.zip")); err == nil {
		t.Fatalf("Zip(目标父目录不存在) 期望 error, 实际 nil")
	}
	// 目标是目录
	if err := Zip(srcDir, srcDir); err == nil {
		t.Fatalf("Zip(目标为目录) 期望 error, 实际 nil")
	}

	// 解压不存在的 zip（注意不能用 ghostZip：Zip 失败时已留下一个合法的空 zip）
	if err := Unzip(filepath.Join(tmp, "missing.zip"), filepath.Join(tmp, "u1")); err == nil {
		t.Fatalf("Unzip(不存在 zip) 期望 error, 实际 nil")
	}
	// 解压非 zip 文件
	notZip := filepath.Join(tmp, "not.zip")
	ihXWriteFile(t, notZip, "not a zip")
	if err := Unzip(notZip, filepath.Join(tmp, "u2")); err == nil {
		t.Fatalf("Unzip(非 zip 文件) 期望 error, 实际 nil")
	}

	// 解压目标父路径是文件
	blocker := filepath.Join(tmp, "blocker.txt")
	ihXWriteFile(t, blocker, "b")
	if err := Unzip(zipPath, filepath.Join(blocker, "dir")); err == nil {
		t.Fatalf("Unzip(目标父路径是文件) 期望 error, 实际 nil")
	}

	// zip 条目目录被同名文件占据 -> MkdirAll 失败
	blockedZip := filepath.Join(tmp, "blocked.zip")
	ihXMakeZip(t, blockedZip, map[string]string{"blocked/x.txt": "x"})
	blockedDst := filepath.Join(tmp, "blockedDst")
	if err := os.MkdirAll(blockedDst, 0755); err != nil {
		t.Fatalf("准备 blockedDst 失败: %v", err)
	}
	ihXWriteFile(t, filepath.Join(blockedDst, "blocked"), "file")
	if err := Unzip(blockedZip, blockedDst); err == nil {
		t.Fatalf("Unzip(条目目录被文件占据) 期望 error, 实际 nil")
	}

	// zip 条目目标位置是目录 -> os.Create 失败
	collideZip := filepath.Join(tmp, "collide.zip")
	ihXMakeZip(t, collideZip, map[string]string{"collide.txt": "x"})
	collideDst := filepath.Join(tmp, "collideDst")
	if err := os.MkdirAll(filepath.Join(collideDst, "collide.txt"), 0755); err != nil {
		t.Fatalf("准备 collideDst 失败: %v", err)
	}
	if err := Unzip(collideZip, collideDst); err == nil {
		t.Fatalf("Unzip(条目目标位置是目录) 期望 error, 实际 nil")
	}
}

func TestIhXUnzipZipSlip(t *testing.T) {
	// 只在 t.TempDir() 内验证 ZipSlip 现状：../evil.txt 的落点仍在 TempDir 内。
	tmp := t.TempDir()
	evilZip := filepath.Join(tmp, "evil.zip")
	ihXMakeZip(t, evilZip, map[string]string{
		"../evil.txt":            "pwned",
		"nested/../../evil2.txt": "pwned2",
		"ok.txt":                 "good",
		"nested/ok2.txt":         "good2",
	})
	dst := filepath.Join(tmp, "dst")
	if err := Unzip(evilZip, dst); err != nil {
		t.Fatalf("Unzip(evil.zip) 意外错误: %v", err)
	}

	// 当前行为：Unzip 的前缀检查会跳过越界条目，不写出 dst 之外的文件。
	if _, err := os.Stat(filepath.Join(tmp, "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("ZipSlip: dst 之外的 evil.txt 被写入, Stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "evil2.txt")); !os.IsNotExist(err) {
		t.Fatalf("ZipSlip: dst 之外的 evil2.txt 被写入, Stat err=%v", err)
	}
	if got := ihXReadFile(t, filepath.Join(dst, "ok.txt")); got != "good" {
		t.Fatalf("正常条目 ok.txt = %q, 期望 %q", got, "good")
	}
	if got := ihXReadFile(t, filepath.Join(dst, "nested", "ok2.txt")); got != "good2" {
		t.Fatalf("正常条目 nested/ok2.txt = %q, 期望 %q", got, "good2")
	}
}

func TestIhXInfo(t *testing.T) {
	if GetSysType() != runtime.GOOS {
		t.Fatalf("GetSysType() = %q, 期望 %q", GetSysType(), runtime.GOOS)
	}
	if GetSysArch() != runtime.GOARCH {
		t.Fatalf("GetSysArch() = %q, 期望 %q", GetSysArch(), runtime.GOARCH)
	}
	wantCPU := fmt.Sprintf("%d\u6838", runtime.GOMAXPROCS(0))
	if got := GetCpuCoreNumber(); got != wantCPU {
		t.Fatalf("GetCpuCoreNumber() = %q, 期望 %q", got, wantCPU)
	}

	hostName := GetHostName()
	if strings.TrimSpace(hostName) == "" {
		t.Fatalf("GetHostName() 为空")
	}

	iface := GetInterfaceInfo()
	if strings.TrimSpace(iface) != "" {
		reLine := regexp.MustCompile(`^.*ip:.*mac:.*;$`)
		for _, line := range strings.Split(strings.TrimSpace(iface), "\n") {
			if !reLine.MatchString(strings.TrimSpace(line)) {
				t.Fatalf("GetInterfaceInfo() 行格式异常: %q (完整=%q)", line, iface)
			}
		}
	}

	info := GetOSInfo()
	if info.HostName != hostName {
		t.Fatalf("GetOSInfo().HostName = %q, 期望 %q", info.HostName, hostName)
	}
	if info.OSType != runtime.GOOS {
		t.Fatalf("GetOSInfo().OSType = %q, 期望 %q", info.OSType, runtime.GOOS)
	}
	if info.OSArch != runtime.GOARCH {
		t.Fatalf("GetOSInfo().OSArch = %q, 期望 %q", info.OSArch, runtime.GOARCH)
	}
	if info.CpuCoreNumber != wantCPU {
		t.Fatalf("GetOSInfo().CpuCoreNumber = %q, 期望 %q", info.CpuCoreNumber, wantCPU)
	}
	if info.InterfaceInfo != iface {
		t.Fatalf("GetOSInfo().InterfaceInfo = %q, 期望 %q", info.InterfaceInfo, iface)
	}

	if GetOSName() != hostName {
		t.Fatalf("GetOSName() = %q, 期望 %q", GetOSName(), hostName)
	}
	if GetOSIP() != iface {
		t.Fatalf("GetOSIP() = %q, 期望 %q", GetOSIP(), iface)
	}
}

func TestIhXPing(t *testing.T) {
	start := time.Now()
	dur, err := Ping("127.0.0.1")
	elapsed := time.Since(start)
	t.Logf("Ping(127.0.0.1) dur=%v err=%v elapsed=%v", dur, err, elapsed)
	if elapsed > 2*time.Second {
		t.Fatalf("Ping(127.0.0.1) 耗时 %v, 超过 2s", elapsed)
	}
	if err == nil && dur <= 0 {
		t.Fatalf("Ping(127.0.0.1) 成功但时长为 %v", dur)
	}
	// Windows 非特权账户下 ip4:icmp 可能直接报错，允许 error，只要求不 panic、快速返回。

	// 非法地址：只用不会触发 DNS 解析的输入（带字母的非法 IP 会走真实 DNS，
	// 违反禁止真实外网规则；带 port 的地址会被 ip4:icmp 立即拒绝）。
	for _, ip := range []string{"", "127.0.0.1:80"} {
		start := time.Now()
		_, err := Ping(ip)
		elapsed := time.Since(start)
		if elapsed > 2*time.Second {
			t.Fatalf("Ping(%q) 耗时 %v, 超过 2s", ip, elapsed)
		}
		if err == nil {
			t.Fatalf("Ping(%q) 期望 error, 实际 nil", ip)
		}
	}
}

func TestIhXThreeButtonDialog(t *testing.T) {
	d := NewThreeButtonDialog("标题", "内容")
	if d == nil {
		t.Fatalf("NewThreeButtonDialog 返回 nil")
	}
	if d.Title != "标题" || d.Message != "内容" {
		t.Fatalf("Title/Message = %q/%q, 期望 %q/%q", d.Title, d.Message, "标题", "内容")
	}
	if d.Button1 != "\u6309\u94ae1" || d.Button2 != "\u6309\u94ae2" || d.Button3 != "\u6309\u94ae3" {
		t.Fatalf("默认按钮文本 = %q/%q/%q", d.Button1, d.Button2, d.Button3)
	}
	if d.BoxType != MB_YESNOCANCEL {
		t.Fatalf("默认 BoxType = %#x, 期望 %#x", d.BoxType, uint(MB_YESNOCANCEL))
	}
	if d.IconType != MB_ICONINFORMATION {
		t.Fatalf("默认 IconType = %#x, 期望 %#x", d.IconType, uint(MB_ICONINFORMATION))
	}
	if d.DefaultButton != 1 {
		t.Fatalf("默认 DefaultButton = %d, 期望 1", d.DefaultButton)
	}

	if ret := d.SetButtons("A", "B", "C"); ret != d {
		t.Fatalf("SetButtons 未返回自身指针")
	}
	if d.Button1 != "A" || d.Button2 != "B" || d.Button3 != "C" {
		t.Fatalf("SetButtons 后 = %q/%q/%q", d.Button1, d.Button2, d.Button3)
	}

	if ret := d.SetBoxType(MB_ABORTRETRYIGNORE); ret != d {
		t.Fatalf("SetBoxType 未返回自身指针")
	}
	if d.BoxType != MB_ABORTRETRYIGNORE {
		t.Fatalf("SetBoxType 后 = %#x, 期望 %#x", d.BoxType, uint(MB_ABORTRETRYIGNORE))
	}

	if ret := d.SetIcon(MB_ICONWARNING); ret != d {
		t.Fatalf("SetIcon 未返回自身指针")
	}
	if d.IconType != MB_ICONWARNING {
		t.Fatalf("SetIcon 后 = %#x, 期望 %#x", d.IconType, uint(MB_ICONWARNING))
	}

	if ret := d.SetDefaultButton(2); ret != d {
		t.Fatalf("SetDefaultButton 未返回自身指针")
	}
	if d.DefaultButton != 2 {
		t.Fatalf("SetDefaultButton(2) 后 = %d, 期望 2", d.DefaultButton)
	}
	d.SetDefaultButton(3)
	if d.DefaultButton != 3 {
		t.Fatalf("SetDefaultButton(3) 后 = %d, 期望 3", d.DefaultButton)
	}
	// 非法值不应修改当前值
	d.SetDefaultButton(0)
	if d.DefaultButton != 3 {
		t.Fatalf("SetDefaultButton(0) 后 = %d, 期望保持 3", d.DefaultButton)
	}
	d.SetDefaultButton(4)
	if d.DefaultButton != 3 {
		t.Fatalf("SetDefaultButton(4) 后 = %d, 期望保持 3", d.DefaultButton)
	}
	d.SetDefaultButton(-1)
	if d.DefaultButton != 3 {
		t.Fatalf("SetDefaultButton(-1) 后 = %d, 期望保持 3", d.DefaultButton)
	}
}
