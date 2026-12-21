package excel

// 测试文件前缀：xeX（所有包级符号带唯一前缀，避免与他人测试冲突）
// 只新增测试，不修改生产代码；所有文件写入 t.TempDir()。

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// xeXDefaultRows 默认测试表格数据。
var xeXDefaultRows = [][]string{
	{"h1", "h2"},
	{"a1", "a2"},
	{"b1", "b2"},
}

// xeXCreateWorkbook 用被测 WriteListToExcel 生成 xlsx，返回路径。
func xeXCreateWorkbook(t *testing.T, rows [][]string, sheet string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.xlsx")
	if err := WriteListToExcel(rows, path, sheet); err != nil {
		t.Fatalf("WriteListToExcel(%q) 失败: %v", path, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("生成的 xlsx 不存在: %v", err)
	}
	return path
}

// xeXOpen 打开 xlsx 并在测试结束前关闭。
func xeXOpen(t *testing.T, path string) *excelize.File {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("excelize.OpenFile(%q) 失败: %v", path, err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// xeXWritePNG 生成 1x1 PNG 文件并返回路径。
func xeXWritePNG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成 PNG 失败: %v", err)
	}
	path := filepath.Join(t.TempDir(), "dot.png")
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatalf("写入 PNG 失败: %v", err)
	}
	return path
}

// xeXZipHasEntry 判断 xlsx（zip）内是否存在包含 substr 的条目。
func xeXZipHasEntry(t *testing.T, path, substr string) bool {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("打开 xlsx zip 失败: %v", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.Contains(f.Name, substr) {
			return true
		}
	}
	return false
}

// xeXCaptureOutput 捕获 f 执行期间 stdout。
func xeXCaptureOutput(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("创建管道失败: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		b, _ := ioReadAll(r)
		done <- string(b)
	}()
	f()
	if err := w.Close(); err != nil {
		os.Stdout = old
		t.Fatalf("关闭管道失败: %v", err)
	}
	os.Stdout = old
	return <-done
}

// ioReadAll 避免额外 import io（保持符号前缀私有）。
func ioReadAll(r *os.File) ([]byte, error) {
	var buf bytes.Buffer
	_, err := buf.ReadFrom(r)
	return buf.Bytes(), err
}

// ---------------------------------------------------------------------------
// 读写列表 / 字典
// ---------------------------------------------------------------------------

func TestXeXWriteListToExcel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "list.xlsx")
	if err := WriteListToExcel(xeXDefaultRows, path, "Sheet1"); err != nil {
		t.Fatalf("WriteListToExcel 失败: %v", err)
	}

	rows, err := ReadExcelToList(path, "Sheet1")
	if err != nil {
		t.Fatalf("ReadExcelToList 失败: %v", err)
	}
	if len(rows) != len(xeXDefaultRows) {
		t.Fatalf("行数 = %d, want %d (%v)", len(rows), len(xeXDefaultRows), rows)
	}
	for i := range xeXDefaultRows {
		for j := range xeXDefaultRows[i] {
			if rows[i][j] != xeXDefaultRows[i][j] {
				t.Fatalf("单元格(%d,%d) = %q, want %q", i+1, j+1, rows[i][j], xeXDefaultRows[i][j])
			}
		}
	}

	// 未知 sheet 会被 getTargetSheetName 创建为空表
	rows, err = ReadExcelToList(path, "CreatedSheet")
	if err != nil {
		t.Fatalf("读取新建 sheet 失败: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("新建 sheet 应为空，实际 %v", rows)
	}

	// 空数据（只建文件）
	emptyPath := filepath.Join(t.TempDir(), "empty.xlsx")
	if err := WriteListToExcel(nil, emptyPath, ""); err != nil {
		t.Fatalf("写入空表失败: %v", err)
	}
	rows, err = ReadExcelToList(emptyPath, "")
	if err != nil {
		t.Fatalf("读取空表失败: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("空表行数 = %d, want 0", len(rows))
	}

	// 不支持的扩展名
	badExt := filepath.Join(t.TempDir(), "bad.xls")
	err = WriteListToExcel(xeXDefaultRows, badExt, "")
	if err == nil {
		t.Fatalf(".xls 扩展名应返回错误")
	}
	if !strings.Contains(err.Error(), "仅支持") {
		t.Fatalf(".xls 错误信息 = %v, want 含'仅支持'", err)
	}

	// 目标路径是目录 → saveAs 失败
	dirPath := t.TempDir()
	if err := WriteListToExcel(xeXDefaultRows, dirPath, ""); err == nil {
		t.Fatalf("保存到目录路径应失败")
	}
}

func TestXeXWriteMapToExcel(t *testing.T) {
	// 空数据
	if err := WriteMapToExcel(nil, filepath.Join(t.TempDir(), "x.xlsx"), ""); err == nil {
		t.Fatalf("空数据应返回错误")
	}
	if err := WriteMapToExcel([]map[string]string{}, filepath.Join(t.TempDir(), "x.xlsx"), ""); err == nil {
		t.Fatalf("空切片应返回错误")
	}

	path := filepath.Join(t.TempDir(), "map.xlsx")
	data := []map[string]string{
		{"name": "\u5f20\u4e09", "age": "25"},
		{"name": "\u674e\u56db", "age": "30"},
	}
	if err := WriteMapToExcel(data, path, "Sheet1"); err != nil {
		t.Fatalf("WriteMapToExcel 失败: %v", err)
	}

	got, err := ReadExcelToMap(path, "Sheet1")
	if err != nil {
		t.Fatalf("ReadExcelToMap 失败: %v", err)
	}
	if len(got) != len(data) {
		t.Fatalf("行数 = %d, want %d (%v)", len(got), len(data), got)
	}
	if got[0]["name"] != data[0]["name"] || got[1]["age"] != data[1]["age"] {
		t.Fatalf("字典数据往返不一致: %v", got)
	}

	// 不支持的扩展名
	if err := WriteMapToExcel(data, filepath.Join(t.TempDir(), "m.xls"), ""); err == nil {
		t.Fatalf(".xls 应返回错误")
	}
}

func TestXeXReadExcelToMap(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	got, err := ReadExcelToMap(path, "Sheet1")
	if err != nil {
		t.Fatalf("ReadExcelToMap 失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("数据行数 = %d, want 2", len(got))
	}
	if got[0]["h1"] != "a1" || got[1]["h2"] != "b2" {
		t.Fatalf("ReadExcelToMap 内容错误: %v", got)
	}

	// 列数不足的行：缺失列填空字符串
	raggedPath := filepath.Join(t.TempDir(), "ragged.xlsx")
	if err := WriteListToExcel([][]string{{"c1", "c2", "c3"}, {"v1", "v2"}}, raggedPath, ""); err != nil {
		t.Fatalf("准备 ragged 文件失败: %v", err)
	}
	ragged, err := ReadExcelToMap(raggedPath, "")
	if err != nil {
		t.Fatalf("ragged ReadExcelToMap 失败: %v", err)
	}
	if len(ragged) != 1 || ragged[0]["c3"] != "" || ragged[0]["c1"] != "v1" {
		t.Fatalf("ragged 结果错误: %v", ragged)
	}

	// 空表 → 错误
	emptyPath := filepath.Join(t.TempDir(), "empty.xlsx")
	if err := WriteListToExcel(nil, emptyPath, ""); err != nil {
		t.Fatalf("准备空表失败: %v", err)
	}
	if _, err := ReadExcelToMap(emptyPath, ""); err == nil {
		t.Fatalf("空表 ReadExcelToMap 应返回错误")
	} else if !strings.Contains(err.Error(), "无数据") {
		t.Fatalf("空表错误 = %v, want 含'无数据'", err)
	}

	// 未知 sheet 被创建 → 空表错误
	if _, err := ReadExcelToMap(path, "NoSuchSheet"); err == nil {
		t.Fatalf("未知 sheet 应返回无数据错误")
	}
}

func TestXeXReadExcelToMapRowHead(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	cases := []struct {
		name    string
		rowHead int
		wantLen int
		check   func([]map[string]string) bool
	}{
		{
			name:    "rowHead_1",
			rowHead: 1,
			wantLen: 2,
			check:   func(m []map[string]string) bool { return m[1]["h1"] == "b1" && m[0]["h2"] == "a2" },
		},
		{
			name:    "rowHead_2",
			rowHead: 2,
			wantLen: 2,
			check:   func(m []map[string]string) bool { return m[0]["a1"] == "h1" && m[1]["a1"] == "b1" },
		},
		{
			name:    "rowHead_last",
			rowHead: 3,
			wantLen: 2,
			check:   func(m []map[string]string) bool { return m[0]["b1"] == "h1" && m[1]["b1"] == "a1" },
		},
		{
			name:    "rowHead_over_clamped",
			rowHead: 9,
			wantLen: 2,
			check:   func(m []map[string]string) bool { return m[0]["a1"] == "h1" },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ReadExcelToMapRowHead(path, "Sheet1", c.rowHead)
			if err != nil {
				t.Fatalf("ReadExcelToMapRowHead(%d) 失败: %v", c.rowHead, err)
			}
			if len(got) != c.wantLen {
				t.Fatalf("rowHead=%d 数据行数 = %d, want %d (%v)", c.rowHead, len(got), c.wantLen, got)
			}
			if !c.check(got) {
				t.Fatalf("rowHead=%d 内容错误: %v", c.rowHead, got)
			}
		})
	}

	// 空表
	if _, err := ReadExcelToMapRowHead(path, "NoSuchSheet", 1); err == nil {
		t.Fatalf("空表应返回错误")
	}
}

// P1 修复：rowHead=0/负数原会触发 rows[-1] 负下标 panic，现在应返回 error。
func TestXeXReadExcelToMapRowHeadZeroError(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	for _, rowHead := range []int{0, -1, -5} {
		if _, err := ReadExcelToMapRowHead(path, "Sheet1", rowHead); err == nil {
			t.Fatalf("rowHead=%d 应返回 error, 实际 nil", rowHead)
		}
	}

	// 单行工作表的越界 rowHead：钳制后没有表头行，应返回 error 而不是 panic。
	oneRow := xeXCreateWorkbook(t, [][]string{{"only"}}, "")
	if _, err := ReadExcelToMapRowHead(oneRow, "Sheet1", 5); err == nil {
		t.Fatalf("单行工作表 + rowHead=5 应返回 error, 实际 nil")
	}
}

// ---------------------------------------------------------------------------
// 文件 / sheet 信息
// ---------------------------------------------------------------------------

func TestXeXMultiSheet(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("打开文件失败: %v", err)
	}
	if _, err := f.NewSheet("Sheet2"); err != nil {
		t.Fatalf("NewSheet 失败: %v", err)
	}
	if err := f.SetCellValue("Sheet2", "A1", "s2v"); err != nil {
		t.Fatalf("写入 Sheet2 失败: %v", err)
	}
	if err := f.Save(); err != nil {
		t.Fatalf("保存 Sheet2 失败: %v", err)
	}
	_ = f.Close()

	names, err := GetExcelSheetNames(path)
	if err != nil {
		t.Fatalf("GetExcelSheetNames 失败: %v", err)
	}
	if len(names) != 2 || names[0] != "Sheet1" || names[1] != "Sheet2" {
		t.Fatalf("sheet 列表 = %v, want [Sheet1 Sheet2]", names)
	}

	// 指定第二张表读取
	rows, err := ReadExcelToList(path, "Sheet2")
	if err != nil {
		t.Fatalf("读取 Sheet2 失败: %v", err)
	}
	if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0] != "s2v" {
		t.Fatalf("Sheet2 数据 = %v", rows)
	}

	// 空 sheetName 取第一张表
	rows, err = ReadExcelToList(path, "")
	if err != nil {
		t.Fatalf("空 sheetName 读取失败: %v", err)
	}
	if len(rows) != len(xeXDefaultRows) {
		t.Fatalf("默认 sheet 行数 = %d, want %d", len(rows), len(xeXDefaultRows))
	}

	// Sheet2 仅一行数据，作为表头后无数据行
	m, err := ReadExcelToMap(path, "Sheet2")
	if err != nil {
		t.Fatalf("ReadExcelToMap(Sheet2) 失败: %v", err)
	}
	if len(m) != 0 {
		t.Fatalf("Sheet2 map 行数 = %d, want 0", len(m))
	}
}

func TestXeXExcelInfo(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	info, err := GetExcelInfo(path)
	if err != nil {
		t.Fatalf("GetExcelInfo 失败: %v", err)
	}
	if !strings.Contains(info, "工作表列表") || !strings.Contains(info, "Sheet1") {
		t.Fatalf("GetExcelInfo 缺少信息: %q", info)
	}
	if !strings.Contains(info, "ChromeBot") {
		t.Fatalf("GetExcelInfo 缺少 Creator: %q", info)
	}

	sheetInfo, err := GetSheetInfo(path, "Sheet1")
	if err != nil {
		t.Fatalf("GetSheetInfo 失败: %v", err)
	}
	if !strings.Contains(sheetInfo, "总行数") || !strings.Contains(sheetInfo, "总列数") {
		t.Fatalf("GetSheetInfo 缺少行列信息: %q", sheetInfo)
	}
	if !strings.Contains(sheetInfo, "合并单元格数量") {
		t.Fatalf("GetSheetInfo 缺少合并信息: %q", sheetInfo)
	}

	// 合并后数量应为 1
	if err := MergeCells(path, "Sheet1", "A1", "B1"); err != nil {
		t.Fatalf("MergeCells 失败: %v", err)
	}
	sheetInfo, err = GetSheetInfo(path, "Sheet1")
	if err != nil {
		t.Fatalf("合并后 GetSheetInfo 失败: %v", err)
	}
	if !strings.Contains(sheetInfo, "合并单元格数量：1") {
		t.Fatalf("合并后数量错误: %q", sheetInfo)
	}

	names, err := GetExcelSheetNames(path)
	if err != nil {
		t.Fatalf("GetExcelSheetNames 失败: %v", err)
	}
	found := false
	for _, n := range names {
		if n == "Sheet1" {
			found = true
		}
	}
	if !found || len(names) == 0 {
		t.Fatalf("GetExcelSheetNames = %v", names)
	}

	// 未知 sheet → 创建空表，GetSheetInfo 仍应成功
	if _, err := GetSheetInfo(path, "NewInfoSheet"); err != nil {
		t.Fatalf("未知 sheet GetSheetInfo 失败: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 单元格操作
// ---------------------------------------------------------------------------

func TestXeXCellOperations(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	v, err := ReadCell(path, "Sheet1", "A1")
	if err != nil || v != "h1" {
		t.Fatalf("ReadCell(A1) = %q, %v", v, err)
	}

	if err := WriteCell(path, "Sheet1", "B2", 42); err != nil {
		t.Fatalf("WriteCell 失败: %v", err)
	}
	v, err = ReadCell(path, "Sheet1", "B2")
	if err != nil || v != "42" {
		t.Fatalf("WriteCell 后 B2 = %q, %v", v, err)
	}

	if err := ClearCell(path, "Sheet1", "B2"); err != nil {
		t.Fatalf("ClearCell 失败: %v", err)
	}
	v, err = ReadCell(path, "Sheet1", "B2")
	if err != nil || v != "" {
		t.Fatalf("ClearCell 后 B2 = %q, %v", v, err)
	}

	// 缺陷：WriteCell 忽略 f.SetCellValue 的错误，非法单元格名仍返回 nil
	if err := WriteCell(path, "Sheet1", "bad", "x"); err != nil {
		t.Fatalf("当前实现应忽略 SetCellValue 错误并返回 nil（缺陷记录），实际 err=%v", err)
	}
	if _, err := ReadCell(path, "Sheet1", "bad"); err == nil {
		t.Fatalf("非法单元格名读取应返回错误")
	}

	// 按行列位置
	v, err = GetCellValueByPos(path, "Sheet1", 2, 1)
	if err != nil || v != "a1" {
		t.Fatalf("GetCellValueByPos(2,1) = %q, %v", v, err)
	}
	if _, err := GetCellValueByPos(path, "Sheet1", 0, 1); err == nil {
		t.Fatalf("row=0 应返回错误")
	}
	if _, err := GetCellValueByPos(path, "Sheet1", 1, 0); err == nil {
		t.Fatalf("col=0 应返回错误")
	}

	if err := SetCellValueByPos(path, "Sheet1", 4, 4, 3.14); err != nil {
		t.Fatalf("SetCellValueByPos 失败: %v", err)
	}
	v, err = GetCellValueByPos(path, "Sheet1", 4, 4)
	if err != nil || v != "3.14" {
		t.Fatalf("SetCellValueByPos 后 D4 = %q, %v", v, err)
	}
	if err := SetCellValueByPos(path, "Sheet1", 0, 1, "x"); err == nil {
		t.Fatalf("row=0 SetCellValueByPos 应返回错误")
	}
	if err := SetCellValueByPos(path, "Sheet1", 1, -1, "x"); err == nil {
		t.Fatalf("col=-1 SetCellValueByPos 应返回错误")
	}

	if err := ClearCellValueByPos(path, "Sheet1", 4, 4); err != nil {
		t.Fatalf("ClearCellValueByPos 失败: %v", err)
	}
	v, err = GetCellValueByPos(path, "Sheet1", 4, 4)
	if err != nil || v != "" {
		t.Fatalf("ClearCellValueByPos 后 D4 = %q, %v", v, err)
	}
	if err := ClearCellValueByPos(path, "Sheet1", 0, 0); err == nil {
		t.Fatalf("非法行列 ClearCellValueByPos 应返回错误")
	}
}

// ---------------------------------------------------------------------------
// 行操作
// ---------------------------------------------------------------------------

func TestXeXRows(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	row, err := ReadRow(path, "Sheet1", 2)
	if err != nil || len(row) != 2 || row[0] != "a1" || row[1] != "a2" {
		t.Fatalf("ReadRow(2) = %v, %v", row, err)
	}
	if _, err := ReadRow(path, "Sheet1", 0); err == nil {
		t.Fatalf("ReadRow(0) 应返回错误")
	}
	if _, err := ReadRow(path, "Sheet1", 99); err == nil {
		t.Fatalf("ReadRow(99) 应返回错误")
	}

	if err := WriteRow(path, "Sheet1", 4, []string{"w1", "w2"}); err != nil {
		t.Fatalf("WriteRow 失败: %v", err)
	}
	if v, _ := GetCellValueByPos(path, "Sheet1", 4, 1); v != "w1" {
		t.Fatalf("WriteRow 后 A4 = %q", v)
	}

	if err := DeleteRow(path, "Sheet1", 2); err != nil {
		t.Fatalf("DeleteRow 失败: %v", err)
	}
	rows, err := ReadExcelToList(path, "Sheet1")
	if err != nil {
		t.Fatalf("DeleteRow 后读取失败: %v", err)
	}
	if len(rows) != 3 || rows[1][0] != "b1" || rows[2][0] != "w1" {
		t.Fatalf("DeleteRow 后数据 = %v", rows)
	}
	if err := DeleteRow(path, "Sheet1", 0); err == nil {
		t.Fatalf("DeleteRow(0) 应返回错误")
	}
}

// ---------------------------------------------------------------------------
// 列操作（数字列号）
// ---------------------------------------------------------------------------

func TestXeXColumns(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	col, err := ReadColumn(path, "Sheet1", 1)
	if err != nil || len(col) != 3 || col[0] != "h1" || col[2] != "b1" {
		t.Fatalf("ReadColumn(1) = %v, %v", col, err)
	}
	if _, err := ReadColumn(path, "Sheet1", 0); err == nil {
		t.Fatalf("ReadColumn(0) 应返回错误")
	}
	col, err = ReadColumn(path, "Sheet1", 9)
	if err != nil || len(col) != 3 || col[0] != "" {
		t.Fatalf("ReadColumn(9) = %v, %v", col, err)
	}

	if err := WriteColumn(path, "Sheet1", 3, []string{"x", "y"}); err != nil {
		t.Fatalf("WriteColumn 失败: %v", err)
	}
	col, err = ReadColumn(path, "Sheet1", 3)
	if err != nil || col[0] != "x" || col[1] != "y" {
		t.Fatalf("WriteColumn 后 C 列 = %v, %v", col, err)
	}
	if err := WriteColumn(path, "Sheet1", 0, nil); err == nil {
		t.Fatalf("WriteColumn(0) 应返回错误")
	}
	if err := WriteColumn(path, "Sheet1", 20000, []string{"x"}); err == nil {
		t.Fatalf("WriteColumn(20000) 应返回错误")
	}

	if err := DeleteColumn(path, "Sheet1", 1); err != nil {
		t.Fatalf("DeleteColumn 失败: %v", err)
	}
	col, err = ReadColumn(path, "Sheet1", 1)
	if err != nil || col[0] != "h2" || col[1] != "a2" {
		t.Fatalf("DeleteColumn 后 A 列 = %v, %v", col, err)
	}
	if err := DeleteColumn(path, "Sheet1", 0); err == nil {
		t.Fatalf("DeleteColumn(0) 应返回错误")
	}
}

// ---------------------------------------------------------------------------
// 列操作（字母列名）
// ---------------------------------------------------------------------------

func TestXeXColumnCells(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	col, err := ReadColumnCell(path, "Sheet1", "B")
	if err != nil || len(col) != 3 || col[0] != "h2" || col[2] != "b2" {
		t.Fatalf("ReadColumnCell(B) = %v, %v", col, err)
	}
	if _, err := ReadColumnCell(path, "Sheet1", ""); err == nil {
		t.Fatalf("空列名应返回错误")
	}

	if err := WriteColumnCell(path, "Sheet1", "C", []string{"c1", "c2"}); err != nil {
		t.Fatalf("WriteColumnCell 失败: %v", err)
	}
	col, err = ReadColumnCell(path, "Sheet1", "C")
	if err != nil || col[0] != "c1" || col[1] != "c2" {
		t.Fatalf("WriteColumnCell 后 C 列 = %v, %v", col, err)
	}

	if err := DeleteColumnCell(path, "Sheet1", "A"); err != nil {
		t.Fatalf("DeleteColumnCell 失败: %v", err)
	}
	col, err = ReadColumnCell(path, "Sheet1", "A")
	if err != nil || col[0] != "h2" {
		t.Fatalf("DeleteColumnCell 后 A 列 = %v, %v", col, err)
	}
	if err := DeleteColumnCell(path, "Sheet1", "ZZZZ"); err == nil {
		t.Fatalf("非法列名 DeleteColumnCell 应返回错误")
	}
}

// ---------------------------------------------------------------------------
// 图片 / 样式 / 合并 / 图表 / 公式
// ---------------------------------------------------------------------------

func TestXeXInsertImage(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")
	pngPath := xeXWritePNG(t)

	if err := InsertImage(path, "Sheet1", "D1", pngPath); err != nil {
		t.Fatalf("InsertImage 失败: %v", err)
	}
	if !xeXZipHasEntry(t, path, "xl/media/image1.png") {
		t.Fatalf("xlsx 内缺少 xl/media/image1.png")
	}
	// 重新打开应成功，且仍只有一个 sheet
	f := xeXOpen(t, path)
	if len(f.GetSheetList()) == 0 {
		t.Fatalf("重新打开后 sheet 列表为空")
	}

	if err := InsertImage(path, "Sheet1", "D1", filepath.Join(t.TempDir(), "nope.png")); err == nil {
		t.Fatalf("不存在图片应返回错误")
	}
}

func TestXeXSetCellStyle(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	if err := SetCellStyle(path, "Sheet1", "A1", true, "FF0000", "E0E0E0", true); err != nil {
		t.Fatalf("SetCellStyle 失败: %v", err)
	}
	f := xeXOpen(t, path)
	id, err := f.GetCellStyle("Sheet1", "A1")
	if err != nil {
		t.Fatalf("GetCellStyle 失败: %v", err)
	}
	if id == 0 {
		t.Fatalf("A1 样式 ID = 0，样式未生效")
	}

	// 相同样式应复用同一 ID
	if err := SetCellStyle(path, "Sheet1", "B1", true, "FF0000", "E0E0E0", true); err != nil {
		t.Fatalf("第二次 SetCellStyle 失败: %v", err)
	}
	f = xeXOpen(t, path)
	id2, err := f.GetCellStyle("Sheet1", "B1")
	if err != nil || id2 != id {
		t.Fatalf("相同样式 ID = %d, want %d, err=%v", id2, id, err)
	}

	// 不同背景色 → 不同 ID
	if err := SetCellStyle(path, "Sheet1", "A2", false, "000000", "00FF00", false); err != nil {
		t.Fatalf("不同样式 SetCellStyle 失败: %v", err)
	}
	f = xeXOpen(t, path)
	id3, err := f.GetCellStyle("Sheet1", "A2")
	if err != nil || id3 == id {
		t.Fatalf("不同样式 ID = %d, 不应与 %d 相同, err=%v", id3, id, err)
	}

	if err := SetCellStyle(path, "Sheet1", "bad", true, "FF0000", "E0E0E0", false); err == nil {
		t.Fatalf("非法单元格 SetCellStyle 应返回错误")
	}
}

func TestXeXMergeCells(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")

	if err := MergeCells(path, "Sheet1", "A1", "B1"); err != nil {
		t.Fatalf("MergeCells 失败: %v", err)
	}
	f := xeXOpen(t, path)
	mcs, err := f.GetMergeCells("Sheet1")
	if err != nil {
		t.Fatalf("GetMergeCells 失败: %v", err)
	}
	if len(mcs) != 1 {
		t.Fatalf("合并单元格数量 = %d, want 1", len(mcs))
	}
	if err := MergeCells(path, "Sheet1", "bad", "B1"); err == nil {
		t.Fatalf("非法单元格 MergeCells 应返回错误")
	}
}

func TestXeXAddChart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chart.xlsx")
	rows := [][]string{{"name", "value"}, {"x", "1"}, {"y", "2"}, {"z", "3"}}
	if err := WriteListToExcel(rows, path, "Sheet1"); err != nil {
		t.Fatalf("准备图表数据失败: %v", err)
	}

	if err := AddChart(path, "Sheet1", "D2", "test-chart", "Sheet1!$A$2:$A$4", "Sheet1!$B$2:$B$4"); err != nil {
		t.Fatalf("AddChart 失败: %v", err)
	}
	if !xeXZipHasEntry(t, path, "xl/charts/chart1.xml") {
		t.Fatalf("xlsx 内缺少 chart1.xml")
	}
	if err := AddChart(path, "Sheet1", "bad", "t", "Sheet1!$A$2:$A$4", "Sheet1!$B$2:$B$4"); err == nil {
		t.Fatalf("非法单元格 AddChart 应返回错误")
	}
}

func TestXeXSetCellFormula(t *testing.T) {
	path := filepath.Join(t.TempDir(), "formula.xlsx")
	rows := [][]string{{"n"}, {"1"}, {"2"}, {"3"}}
	if err := WriteListToExcel(rows, path, "Sheet1"); err != nil {
		t.Fatalf("准备公式数据失败: %v", err)
	}

	if err := SetCellFormula(path, "Sheet1", "A5", "SUM(A2:A4)"); err != nil {
		t.Fatalf("SetCellFormula 失败: %v", err)
	}
	f := xeXOpen(t, path)
	formula, err := f.GetCellFormula("Sheet1", "A5")
	if err != nil {
		t.Fatalf("GetCellFormula 失败: %v", err)
	}
	if formula != "SUM(A2:A4)" {
		t.Fatalf("公式 = %q, want SUM(A2:A4)", formula)
	}

	// 计算失败分支（未知函数）
	if err := SetCellFormula(path, "Sheet1", "A6", "NOSUCHFN(1)"); err == nil {
		t.Fatalf("未知函数公式应返回错误")
	}
	if err := SetCellFormula(path, "Sheet1", "bad", "1+1"); err == nil {
		t.Fatalf("非法单元格公式应返回错误")
	}
}

// ---------------------------------------------------------------------------
// SQL 互转
// ---------------------------------------------------------------------------

func TestXeXSqlConversion(t *testing.T) {
	data := [][]string{{"h1", "h2"}, {"a1", "a2"}, {"b1", "b2"}}

	path := filepath.Join(t.TempDir(), "sql.xlsx")
	if err := SqlResultToExcel(data, path, "Sheet1"); err != nil {
		t.Fatalf("SqlResultToExcel 失败: %v", err)
	}
	if err := SqlResultToExcel(nil, path, "Sheet1"); err == nil {
		t.Fatalf("空 SQL 结果应返回错误")
	}

	sqls, err := ExcelToSql(path, "Sheet1", "tbl")
	if err != nil {
		t.Fatalf("ExcelToSql 失败: %v", err)
	}
	if len(sqls) != 2 {
		t.Fatalf("SQL 条数 = %d, want 2 (%v)", len(sqls), sqls)
	}
	for _, s := range sqls {
		if !strings.HasPrefix(s, "INSERT INTO tbl (") || !strings.Contains(s, "VALUES (") {
			t.Fatalf("SQL 格式错误: %q", s)
		}
		if !strings.Contains(s, "'a1'") && !strings.Contains(s, "'b1'") {
			t.Fatalf("SQL 缺少数据: %q", s)
		}
	}

	emptyPath := filepath.Join(t.TempDir(), "empty.xlsx")
	if err := WriteListToExcel(nil, emptyPath, ""); err != nil {
		t.Fatalf("准备空表失败: %v", err)
	}
	if _, err := ExcelToSql(emptyPath, "", "tbl"); err == nil {
		t.Fatalf("空表 ExcelToSql 应返回错误")
	}

	// 只有表头、无数据行 → ReadExcelToMap 返回空列表（err=nil），ExcelToSql 走无数据分支
	headerPath := xeXCreateWorkbook(t, [][]string{{"h1", "h2"}}, "")
	if _, err := ExcelToSql(headerPath, "Sheet1", "tbl"); err == nil {
		t.Fatalf("只有表头的 ExcelToSql 应返回错误")
	} else if !strings.Contains(err.Error(), "无数据") {
		t.Fatalf("只有表头的错误信息 = %v, want 含'无数据'", err)
	}
}

// 非法 sheet 名：getTargetSheetName 创建失败，后续 GetRows/GetCellValue 返回错误。
func TestXeXBadSheetNameErrors(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")
	const badSheet = "bad/name"

	calls := []struct {
		name string
		call func() error
	}{
		{"ReadExcelToList", func() error { _, err := ReadExcelToList(path, badSheet); return err }},
		{"ReadExcelToMap", func() error { _, err := ReadExcelToMap(path, badSheet); return err }},
		{"ReadExcelToMapRowHead", func() error { _, err := ReadExcelToMapRowHead(path, badSheet, 1); return err }},
		{"GetSheetInfo", func() error { _, err := GetSheetInfo(path, badSheet); return err }},
		{"ReadRow", func() error { _, err := ReadRow(path, badSheet, 1); return err }},
		{"ReadColumn", func() error { _, err := ReadColumn(path, badSheet, 1); return err }},
		{"ReadColumnCell", func() error { _, err := ReadColumnCell(path, badSheet, "A"); return err }},
		{"ReadCell", func() error { _, err := ReadCell(path, badSheet, "A1"); return err }},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(); err == nil {
				t.Fatalf("%s 非法 sheet 名应返回错误", c.name)
			}
		})
	}

	// ShowExcel 应打印错误而不是 panic
	out := xeXCaptureOutput(t, func() { ShowExcel(path, badSheet) })
	if len(out) == 0 {
		t.Fatalf("ShowExcel 非法 sheet 名应打印错误")
	}
}

// ---------------------------------------------------------------------------
// ShowExcel
// ---------------------------------------------------------------------------

func TestXeXShowExcel(t *testing.T) {
	path := xeXCreateWorkbook(t, [][]string{{"show1", "show2"}}, "")

	out := xeXCaptureOutput(t, func() {
		ShowExcel(path, "Sheet1")
	})
	if !strings.Contains(out, "show1") || !strings.Contains(out, "show2") {
		t.Fatalf("ShowExcel 输出缺少数据: %q", out)
	}

	// 文件不存在 → 打印错误，不 panic
	out = xeXCaptureOutput(t, func() {
		ShowExcel(filepath.Join(t.TempDir(), "missing.xlsx"), "")
	})
	if len(out) == 0 {
		t.Fatalf("ShowExcel 不存在文件应打印错误")
	}

	// sheet 名不存在 → 新建空表
	out = xeXCaptureOutput(t, func() {
		ShowExcel(path, "NoSuchSheet")
	})
	if len(out) != 0 {
		t.Fatalf("空表 ShowExcel 输出应为空: %q", out)
	}
}

// ---------------------------------------------------------------------------
// 列宽 / 行高（helper 无对应 API，直接验证其生成文件的兼容性）
// ---------------------------------------------------------------------------

func TestXeXColumnWidthRowHeight(t *testing.T) {
	path := xeXCreateWorkbook(t, xeXDefaultRows, "")
	f := xeXOpen(t, path)

	if err := f.SetColWidth("Sheet1", "A", "A", 25); err != nil {
		t.Fatalf("SetColWidth 失败: %v", err)
	}
	if err := f.SetRowHeight("Sheet1", 2, 30); err != nil {
		t.Fatalf("SetRowHeight 失败: %v", err)
	}
	if err := f.Save(); err != nil {
		t.Fatalf("保存宽高失败: %v", err)
	}

	w, err := f.GetColWidth("Sheet1", "A")
	if err != nil || w != 25 {
		t.Fatalf("A 列宽 = %v, want 25, err=%v", w, err)
	}
	h, err := f.GetRowHeight("Sheet1", 2)
	if err != nil || h != 30 {
		t.Fatalf("第2行行高 = %v, want 30, err=%v", h, err)
	}
}

// ---------------------------------------------------------------------------
// getTargetSheetName / saveAs 直接测试
// ---------------------------------------------------------------------------

func TestXeXGetTargetSheetName(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()

	got := getTargetSheetName(f, "")
	if got != "Sheet1" {
		t.Fatalf("空 sheetName 应返回第一个 sheet，实际 %q", got)
	}

	got = getTargetSheetName(f, "NewSheet")
	if got != "NewSheet" {
		t.Fatalf("未知 sheetName 应创建并返回，实际 %q", got)
	}
	found := false
	for _, n := range f.GetSheetList() {
		if n == "NewSheet" {
			found = true
		}
	}
	if !found {
		t.Fatalf("NewSheet 未被创建: %v", f.GetSheetList())
	}

	got = getTargetSheetName(f, "Sheet1")
	if got != "Sheet1" {
		t.Fatalf("已存在 sheetName 应原样返回，实际 %q", got)
	}
}

func TestXeXSaveAs(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	f.SetCellValue("Sheet1", "A1", "x")

	path := filepath.Join(t.TempDir(), "saveas.xlsx")
	if err := saveAs(f, path); err != nil {
		t.Fatalf("saveAs 失败: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("saveAs 未生成文件: %v", err)
	}

	// .xls → 特殊错误信息
	if err := saveAs(f, filepath.Join(t.TempDir(), "saveas.xls")); err == nil {
		t.Fatalf(".xls saveAs 应返回错误")
	} else if !strings.Contains(err.Error(), "仅支持") {
		t.Fatalf(".xls saveAs 错误 = %v", err)
	}
}

// ---------------------------------------------------------------------------
// 所有“打开文件失败”错误分支（文件不存在）
// ---------------------------------------------------------------------------

func TestXeXOpenFileErrors(t *testing.T) {
	pngPath := xeXWritePNG(t)

	calls := []struct {
		name string
		call func(path string) error
	}{
		{"ReadExcelToList", func(p string) error { _, err := ReadExcelToList(p, "Sheet1"); return err }},
		{"ReadExcelToMap", func(p string) error { _, err := ReadExcelToMap(p, "Sheet1"); return err }},
		{"ReadExcelToMapRowHead", func(p string) error { _, err := ReadExcelToMapRowHead(p, "Sheet1", 1); return err }},
		{"GetExcelInfo", func(p string) error { _, err := GetExcelInfo(p); return err }},
		{"GetSheetInfo", func(p string) error { _, err := GetSheetInfo(p, "Sheet1"); return err }},
		{"GetExcelSheetNames", func(p string) error { _, err := GetExcelSheetNames(p); return err }},
		{"ReadCell", func(p string) error { _, err := ReadCell(p, "Sheet1", "A1"); return err }},
		{"WriteCell", func(p string) error { return WriteCell(p, "Sheet1", "A1", "x") }},
		{"ClearCell", func(p string) error { return ClearCell(p, "Sheet1", "A1") }},
		{"GetCellValueByPos", func(p string) error { _, err := GetCellValueByPos(p, "Sheet1", 1, 1); return err }},
		{"SetCellValueByPos", func(p string) error { return SetCellValueByPos(p, "Sheet1", 1, 1, "x") }},
		{"ClearCellValueByPos", func(p string) error { return ClearCellValueByPos(p, "Sheet1", 1, 1) }},
		{"ReadRow", func(p string) error { _, err := ReadRow(p, "Sheet1", 1); return err }},
		{"WriteRow", func(p string) error { return WriteRow(p, "Sheet1", 1, []string{"x"}) }},
		{"DeleteRow", func(p string) error { return DeleteRow(p, "Sheet1", 1) }},
		{"ReadColumn", func(p string) error { _, err := ReadColumn(p, "Sheet1", 1); return err }},
		{"WriteColumn", func(p string) error { return WriteColumn(p, "Sheet1", 1, []string{"x"}) }},
		{"DeleteColumn", func(p string) error { return DeleteColumn(p, "Sheet1", 1) }},
		{"ReadColumnCell", func(p string) error { _, err := ReadColumnCell(p, "Sheet1", "A"); return err }},
		{"WriteColumnCell", func(p string) error { return WriteColumnCell(p, "Sheet1", "A", []string{"x"}) }},
		{"DeleteColumnCell", func(p string) error { return DeleteColumnCell(p, "Sheet1", "A") }},
		{"InsertImage", func(p string) error { return InsertImage(p, "Sheet1", "A1", pngPath) }},
		{"SetCellStyle", func(p string) error {
			return SetCellStyle(p, "Sheet1", "A1", true, "FF0000", "FFFFFF", false)
		}},
		{"MergeCells", func(p string) error { return MergeCells(p, "Sheet1", "A1", "B1") }},
		{"AddChart", func(p string) error {
			return AddChart(p, "Sheet1", "D2", "t", "Sheet1!$A$1:$A$2", "Sheet1!$B$1:$B$2")
		}},
		{"SetCellFormula", func(p string) error { return SetCellFormula(p, "Sheet1", "A1", "1+1") }},
		{"ExcelToSql", func(p string) error { _, err := ExcelToSql(p, "Sheet1", "t"); return err }},
	}

	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			// 每个用例使用独立临时目录，避免首个 Write* 用例把文件创建出来
			p := filepath.Join(t.TempDir(), "missing.xlsx")
			if err := c.call(p); err == nil {
				t.Fatalf("%s 打开不存在的文件应返回错误", c.name)
			}
		})
	}
}
