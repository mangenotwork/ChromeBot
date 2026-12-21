package builtins

import (
	"ChromeBot/dsl/interpreter"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func biXExcelSaveBook(t *testing.T, path string, rows [][]string, sheetName ...interpreter.Value) {
	t.Helper()
	data := make([]interpreter.Value, 0, len(rows))
	for _, r := range rows {
		item := make([]interpreter.Value, 0, len(r))
		for _, c := range r {
			item = append(item, c)
		}
		data = append(data, item)
	}
	args := []interpreter.Value{path, data}
	if len(sheetName) > 0 {
		args = append(args, sheetName...)
	}
	if _, err := excelSave(args); err != nil {
		t.Fatalf("ExcelSave 初始化失败: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("ExcelSave 未生成文件 %s: %v", path, err)
	}
}

func biXExcelReadList(t *testing.T, path string, sheet ...string) [][]string {
	t.Helper()
	args := []interpreter.Value{path}
	if len(sheet) > 0 {
		args = append(args, sheet[0])
	}
	v, err := excelReadList(args)
	if err != nil {
		t.Fatalf("ExcelReadList err=%v", err)
	}
	data, ok := v.([][]string)
	if !ok {
		t.Fatalf("ExcelReadList 返回类型=%T", v)
	}
	return data
}

func TestBiXExcelSaveRead(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "list.xlsx")
	rows := [][]string{{"a", "b", "c"}, {"1", "2", "3"}}
	biXExcelSaveBook(t, path, rows)
	got := biXExcelReadList(t, path)
	if len(got) != 2 || len(got[0]) != 3 || got[0][0] != "a" || got[1][2] != "3" {
		t.Fatalf("ExcelReadList 结果错误: %v", got)
	}

	pathSheet := filepath.Join(dir, "sheet.xlsx")
	biXExcelSaveBook(t, pathSheet, rows, "S1")
	got = biXExcelReadList(t, pathSheet, "S1")
	if len(got) != 2 || got[0][1] != "b" {
		t.Fatalf("ExcelReadList(sheet) 结果错误: %v", got)
	}

	// 单个标量
	pathScalar := filepath.Join(dir, "scalar.xlsx")
	if _, err := excelSave([]interpreter.Value{pathScalar, "only"}); err != nil {
		t.Fatalf("ExcelSave(scalar) err=%v", err)
	}
	v, err := excelGetByCell([]interpreter.Value{pathScalar, "A1"})
	if err != nil || v != "only" {
		t.Fatalf("ExcelSave(scalar) A1: got=%v err=%v", v, err)
	}

	// 字典列表 -> 表头+数据
	pathDict := filepath.Join(dir, "dict.xlsx")
	dataDict := []interpreter.Value{
		interpreter.DictType{"name": "n1", "age": "18"},
		interpreter.DictType{"name": "n2", "age": "20"},
	}
	if _, err := excelSave([]interpreter.Value{pathDict, dataDict}); err != nil {
		t.Fatalf("ExcelSave(dict list) err=%v", err)
	}
	dv, err := excelReadDict([]interpreter.Value{pathDict})
	if err != nil {
		t.Fatalf("ExcelReadDict err=%v", err)
	}
	dicts, ok := dv.([]map[string]string)
	if !ok || len(dicts) != 2 {
		t.Fatalf("ExcelReadDict=%T %v", dv, dv)
	}
	if dicts[0]["name"] != "n1" || dicts[1]["age"] != "20" {
		t.Fatalf("ExcelReadDict 内容错误: %v", dicts)
	}

	// 单个字典
	pathSingle := filepath.Join(dir, "single.xlsx")
	if _, err := excelSave([]interpreter.Value{pathSingle, interpreter.DictType{"k": "v"}}); err != nil {
		t.Fatalf("ExcelSave(single dict) err=%v", err)
	}
	if dv, err := excelReadDict([]interpreter.Value{pathSingle}); err != nil {
		t.Fatalf("ExcelReadDict(single) err=%v", err)
	} else if ds := dv.([]map[string]string); len(ds) != 1 || ds[0]["k"] != "v" {
		t.Fatalf("ExcelReadDict(single)=%v", ds)
	}

	// 参数错误
	if _, err := excelSave(nil); err == nil {
		t.Fatal("ExcelSave 缺参数应返回错误")
	}
	if _, err := excelSave([]interpreter.Value{int64(1), "x"}); err == nil {
		t.Fatal("ExcelSave path 非字符串应返回错误")
	}
	if _, err := excelSave([]interpreter.Value{path, "x", int64(1)}); err == nil {
		t.Fatal("ExcelSave sheetName 非字符串应返回错误")
	}
	if _, err := excelReadList(nil); err == nil {
		t.Fatal("ExcelReadList 缺参数应返回错误")
	}
	if _, err := excelReadList([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("ExcelReadList path 非字符串应返回错误")
	}
	if _, err := excelReadList([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelReadList sheetName 非字符串应返回错误")
	}
	if _, err := excelReadDict(nil); err == nil {
		t.Fatal("ExcelReadDict 缺参数应返回错误")
	}
	if _, err := excelReadDict([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("ExcelReadDict path 非字符串应返回错误")
	}
	if _, err := excelReadDict([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelReadDict sheetName 非字符串应返回错误")
	}
}

func TestBiXExcelInfoAndSheet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "info.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"h1", "h2"}, {"a", "b"}, {"c", "d"}})

	info, err := excelInfo([]interpreter.Value{path})
	if err != nil {
		t.Fatalf("ExcelInfo err=%v", err)
	}
	if s := info.(string); len(s) == 0 || !biXContains(s, "工作表列表") {
		t.Fatalf("ExcelInfo=%q", s)
	}

	si, err := excelSheetInfo([]interpreter.Value{path})
	if err != nil || !biXContains(si.(string), "总行数") {
		t.Fatalf("ExcelSheetInfo: got=%v err=%v", si, err)
	}
	si, err = excelSheetInfo([]interpreter.Value{path, "Sheet1"})
	if err != nil || !biXContains(si.(string), "总行数") {
		t.Fatalf("ExcelSheetInfo(sheet): got=%v err=%v", si, err)
	}
	// 不存在的 sheet 会被自动创建，行数为0
	si, err = excelSheetInfo([]interpreter.Value{path, "NoSheet"})
	if err != nil || !biXContains(si.(string), "总行数：0") {
		t.Fatalf("ExcelSheetInfo(NoSheet): got=%q err=%v", si, err)
	}

	sh, err := excelSheet([]interpreter.Value{path})
	if err != nil {
		t.Fatalf("ExcelSheet err=%v", err)
	}
	names, ok := sh.([]string)
	if !ok || len(names) < 1 {
		t.Fatalf("ExcelSheet=%T %v", sh, sh)
	}

	if v, err := excelGetByCell([]interpreter.Value{path, "A1"}); err != nil || v != "h1" {
		t.Fatalf("ExcelGetByCell A1: got=%v err=%v", v, err)
	}
	if v, err := excelGetByCell([]interpreter.Value{path, "B2"}); err != nil || v != "b" {
		t.Fatalf("ExcelGetByCell B2: got=%v err=%v", v, err)
	}
	if v, err := excelGetByPos([]interpreter.Value{path, int64(1), int64(1)}); err != nil || v != "h1" {
		t.Fatalf("ExcelGetByPos 1,1: got=%v err=%v", v, err)
	}
	// 非法位置：内部不返回 error（只打印），按现状断言
	if v, err := excelGetByPos([]interpreter.Value{path, int64(0), int64(1)}); err != nil || v != "" {
		t.Fatalf("ExcelGetByPos 0,1 现状: got=%q err=%v", v, err)
	}

	// 越界/非法单元格参数
	if _, err := excelGetByCell([]interpreter.Value{path, "ZZZ"}); err != nil {
		t.Fatalf("ExcelGetByCell 非法 cell 不应返回 error: %v", err)
	}
	if _, err := excelGetByPos([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelGetByPos 缺参数应返回错误")
	}
	if _, err := excelGetByPos([]interpreter.Value{path, "1", int64(1)}); err == nil {
		t.Fatal("ExcelGetByPos row 类型错误应返回错误")
	}
	if _, err := excelGetByPos([]interpreter.Value{path, int64(1), "1"}); err == nil {
		t.Fatal("ExcelGetByPos col 类型错误应返回错误")
	}
	if _, err := excelGetByPos([]interpreter.Value{path, int64(1), int64(1), int64(3)}); err == nil {
		t.Fatal("ExcelGetByPos sheetName 类型错误应返回错误")
	}

	// 不存在的文件：Info/SheetInfo/Sheet 会返回错误
	noFile := filepath.Join(dir, "nope.xlsx")
	if _, err := excelInfo([]interpreter.Value{noFile}); err == nil {
		t.Fatal("ExcelInfo 不存在文件应返回错误")
	}
	if _, err := excelSheetInfo([]interpreter.Value{noFile}); err == nil {
		t.Fatal("ExcelSheetInfo 不存在文件应返回错误")
	}
	if _, err := excelSheet([]interpreter.Value{noFile}); err == nil {
		t.Fatal("ExcelSheet 不存在文件应返回错误")
	}
	// ReadList/ReadDict/GetByCell 吞掉了错误（只打印），按现状断言（返回空数据、err=nil）
	if v, err := excelReadList([]interpreter.Value{noFile}); err != nil {
		t.Fatalf("ExcelReadList 不存在文件 err=%v", err)
	} else if data, ok := v.([][]string); !ok || len(data) != 0 {
		t.Fatalf("ExcelReadList 不存在文件现状: %T %v", v, v)
	}
	if v, err := excelReadDict([]interpreter.Value{noFile}); err != nil {
		t.Fatalf("ExcelReadDict 不存在文件 err=%v", err)
	} else if data, ok := v.([]map[string]string); !ok || len(data) != 0 {
		t.Fatalf("ExcelReadDict 不存在文件现状: %T %v", v, v)
	}
	if v, err := excelGetByCell([]interpreter.Value{noFile, "A1"}); err != nil || v != "" {
		t.Fatalf("ExcelGetByCell 不存在文件现状: got=%v err=%v", v, err)
	}
}

func TestBiXExcelSetClear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "set.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"a1", "b1"}, {"a2", "b2"}})

	if _, err := excelSetByCell([]interpreter.Value{path, "A1", "newA1"}); err != nil {
		t.Fatalf("ExcelSetByCell err=%v", err)
	}
	if v, err := excelGetByCell([]interpreter.Value{path, "A1"}); err != nil || v != "newA1" {
		t.Fatalf("SetByCell 后读取: got=%v err=%v", v, err)
	}
	if _, err := excelSetByPos([]interpreter.Value{path, int64(2), int64(1), "newA2"}); err != nil {
		t.Fatalf("ExcelSetByPos err=%v", err)
	}
	if v, err := excelGetByPos([]interpreter.Value{path, int64(2), int64(1)}); err != nil || v != "newA2" {
		t.Fatalf("SetByPos 后读取: got=%v err=%v", v, err)
	}
	// 带 sheetName
	if _, err := excelSetByCell([]interpreter.Value{path, "A1", "sheetA1", "Sheet1"}); err != nil {
		t.Fatalf("ExcelSetByCell(sheet) err=%v", err)
	}
	if v, err := excelGetByCell([]interpreter.Value{path, "A1", "Sheet1"}); err != nil || v != "sheetA1" {
		t.Fatalf("SetByCell(sheet) 后读取: got=%v err=%v", v, err)
	}
	if _, err := excelSetByPos([]interpreter.Value{path, int64(2), int64(2), "sheetB2", "Sheet1"}); err != nil {
		t.Fatalf("ExcelSetByPos(sheet) err=%v", err)
	}

	if _, err := excelClearByCell([]interpreter.Value{path, "A1"}); err != nil {
		t.Fatalf("ExcelClearByCell err=%v", err)
	}
	if v, err := excelGetByCell([]interpreter.Value{path, "A1"}); err != nil || v != "" {
		t.Fatalf("ClearByCell 后读取: got=%q err=%v", v, err)
	}
	if _, err := excelClearByPos([]interpreter.Value{path, int64(2), int64(1)}); err != nil {
		t.Fatalf("ExcelClearByPos err=%v", err)
	}
	if v, err := excelGetByPos([]interpreter.Value{path, int64(2), int64(1)}); err != nil || v != "" {
		t.Fatalf("ClearByPos 后读取: got=%q err=%v", v, err)
	}

	// 参数校验
	if _, err := excelSetByCell(nil); err == nil {
		t.Fatal("ExcelSetByCell 缺参数应返回错误")
	}
	if _, err := excelSetByCell([]interpreter.Value{path, int64(1), "x"}); err == nil {
		t.Fatal("ExcelSetByCell cell 非字符串应返回错误")
	}
	if _, err := excelSetByCell([]interpreter.Value{path, "A1", "x", int64(1)}); err == nil {
		t.Fatal("ExcelSetByCell sheetName 非字符串应返回错误")
	}
	if _, err := excelSetByPos(nil); err == nil {
		t.Fatal("ExcelSetByPos 缺参数应返回错误")
	}
	if _, err := excelSetByPos([]interpreter.Value{path, "1", int64(1), "x"}); err == nil {
		t.Fatal("ExcelSetByPos row 类型错误应返回错误")
	}
	if _, err := excelSetByPos([]interpreter.Value{path, int64(1), "1", "x"}); err == nil {
		t.Fatal("ExcelSetByPos col 类型错误应返回错误")
	}
	if _, err := excelSetByPos([]interpreter.Value{path, int64(1), int64(1), "x", int64(1)}); err == nil {
		t.Fatal("ExcelSetByPos sheetName 类型错误应返回错误")
	}
	if _, err := excelClearByCell(nil); err == nil {
		t.Fatal("ExcelClearByCell 缺参数应返回错误")
	}
	if _, err := excelClearByCell([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelClearByCell cell 非字符串应返回错误")
	}
	if _, err := excelClearByCell([]interpreter.Value{path, "A1", int64(1)}); err == nil {
		t.Fatal("ExcelClearByCell sheetName 非字符串应返回错误")
	}
	if _, err := excelClearByPos(nil); err == nil {
		t.Fatal("ExcelClearByPos 缺参数应返回错误")
	}
	if _, err := excelClearByPos([]interpreter.Value{path, "1", int64(1)}); err == nil {
		t.Fatal("ExcelClearByPos row 类型错误应返回错误")
	}
	if _, err := excelClearByPos([]interpreter.Value{path, int64(1), "1"}); err == nil {
		t.Fatal("ExcelClearByPos col 类型错误应返回错误")
	}
}

func TestBiXExcelRowsAndCols(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rows.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"r1c1", "r1c2"}, {"r2c1", "r2c2"}})

	if v, err := excelReadRow([]interpreter.Value{path, int64(1)}); err != nil || len(v.([]string)) != 2 || v.([]string)[0] != "r1c1" {
		t.Fatalf("ExcelReadRow 1: got=%v err=%v", v, err)
	}
	if v, err := excelReadRow([]interpreter.Value{path, int64(1), "Sheet1"}); err != nil || v.([]string)[1] != "r1c2" {
		t.Fatalf("ExcelReadRow 1 sheet: got=%v err=%v", v, err)
	}
	if _, err := excelReadRow([]interpreter.Value{path, int64(99)}); err == nil {
		t.Fatal("ExcelReadRow 越界应返回错误")
	}

	if _, err := excelWriteRow([]interpreter.Value{path, int64(3), []interpreter.Value{"x", "y"}}); err != nil {
		t.Fatalf("ExcelWriteRow err=%v", err)
	}
	if v, err := excelReadRow([]interpreter.Value{path, int64(3)}); err != nil || v.([]string)[1] != "y" {
		t.Fatalf("WriteRow 后读取: got=%v err=%v", v, err)
	}
	if _, err := excelWriteRow([]interpreter.Value{path, int64(3), []interpreter.Value{"x"}, "Sheet1"}); err != nil {
		t.Fatalf("ExcelWriteRow sheet err=%v", err)
	}
	if _, err := excelDeleteRow([]interpreter.Value{path, int64(3)}); err != nil {
		t.Fatalf("ExcelDeleteRow err=%v", err)
	}
	if _, err := excelReadRow([]interpreter.Value{path, int64(3)}); err == nil {
		t.Fatal("DeleteRow 后第3行应越界")
	}

	if _, err := excelReadRow(nil); err == nil {
		t.Fatal("ExcelReadRow 缺参数应返回错误")
	}
	if _, err := excelReadRow([]interpreter.Value{path, "1"}); err == nil {
		t.Fatal("ExcelReadRow row 类型错误应返回错误")
	}
	if _, err := excelReadRow([]interpreter.Value{path, int64(1), int64(2)}); err == nil {
		t.Fatal("ExcelReadRow sheetName 类型错误应返回错误")
	}
	if _, err := excelWriteRow(nil); err == nil {
		t.Fatal("ExcelWriteRow 缺参数应返回错误")
	}
	if _, err := excelWriteRow([]interpreter.Value{path, "1", []interpreter.Value{"x"}}); err == nil {
		t.Fatal("ExcelWriteRow row 类型错误应返回错误")
	}
	if _, err := excelWriteRow([]interpreter.Value{path, int64(1), "not-list"}); err == nil {
		t.Fatal("ExcelWriteRow list 非列表应返回错误")
	}
	if _, err := excelWriteRow([]interpreter.Value{path, int64(1), []interpreter.Value{"x"}, int64(1)}); err == nil {
		t.Fatal("ExcelWriteRow sheetName 类型错误应返回错误")
	}
	if _, err := excelDeleteRow(nil); err == nil {
		t.Fatal("ExcelDeleteRow 缺参数应返回错误")
	}
	if _, err := excelDeleteRow([]interpreter.Value{path, "1"}); err == nil {
		t.Fatal("ExcelDeleteRow row 类型错误应返回错误")
	}
	if _, err := excelDeleteRow([]interpreter.Value{path, int64(1), int64(1)}); err == nil {
		t.Fatal("ExcelDeleteRow sheetName 类型错误应返回错误")
	}

	// 列操作（独立文件）
	pathCol := filepath.Join(dir, "cols.xlsx")
	biXExcelSaveBook(t, pathCol, [][]string{{"a", "b", "c"}, {"d", "e", "f"}})
	if v, err := excelReadCol([]interpreter.Value{pathCol, int64(1)}); err != nil || len(v.([]string)) != 2 || v.([]string)[0] != "a" {
		t.Fatalf("ExcelReadCol 1: got=%v err=%v", v, err)
	}
	if _, err := excelReadCol([]interpreter.Value{pathCol, int64(0)}); err == nil {
		t.Fatal("ExcelReadCol col 0 应返回错误")
	}
	if _, err := excelWriteCol([]interpreter.Value{pathCol, int64(2), []interpreter.Value{"B1", "B2"}}); err != nil {
		t.Fatalf("ExcelWriteCol err=%v", err)
	}
	if v, err := excelReadCol([]interpreter.Value{pathCol, int64(2)}); err != nil || v.([]string)[0] != "B1" || v.([]string)[1] != "B2" {
		t.Fatalf("WriteCol 后读取: got=%v err=%v", v, err)
	}
	if _, err := excelDeleteCol([]interpreter.Value{pathCol, int64(2)}); err != nil {
		t.Fatalf("ExcelDeleteCol err=%v", err)
	}
	if v, err := excelReadCol([]interpreter.Value{pathCol, int64(2)}); err != nil {
		t.Fatalf("DeleteCol 后读取 err=%v", err)
	} else if cols := v.([]string); len(cols) != 2 || cols[0] != "c" || cols[1] != "f" {
		// 删除第2列后原第3列左移为第2列
		t.Fatalf("DeleteCol 后第2列=%v want [c f]", cols)
	}
	if _, err := excelReadCol(nil); err == nil {
		t.Fatal("ExcelReadCol 缺参数应返回错误")
	}
	if _, err := excelReadCol([]interpreter.Value{pathCol, "1"}); err == nil {
		t.Fatal("ExcelReadCol col 类型错误应返回错误")
	}
	if _, err := excelWriteCol(nil); err == nil {
		t.Fatal("ExcelWriteCol 缺参数应返回错误")
	}
	if _, err := excelWriteCol([]interpreter.Value{pathCol, "1", []interpreter.Value{"x"}}); err == nil {
		t.Fatal("ExcelWriteCol col 类型错误应返回错误")
	}
	if _, err := excelWriteCol([]interpreter.Value{pathCol, int64(1), "not-list"}); err == nil {
		t.Fatal("ExcelWriteCol list 非列表应返回错误")
	}
	if _, err := excelWriteCol([]interpreter.Value{pathCol, int64(1), []interpreter.Value{"x"}, int64(1)}); err == nil {
		t.Fatal("ExcelWriteCol sheetName 类型错误应返回错误")
	}
	if _, err := excelDeleteCol(nil); err == nil {
		t.Fatal("ExcelDeleteCol 缺参数应返回错误")
	}
	if _, err := excelDeleteCol([]interpreter.Value{pathCol, "1"}); err == nil {
		t.Fatal("ExcelDeleteCol col 类型错误应返回错误")
	}
}

func TestBiXExcelCellColumn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cell.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"a", "b"}, {"c", "d"}})

	if v, err := excelReadCell([]interpreter.Value{path, "A"}); err != nil || len(v.([]string)) != 2 || v.([]string)[0] != "a" {
		t.Fatalf("ExcelReadCell A: got=%v err=%v", v, err)
	}
	if v, err := excelReadCell([]interpreter.Value{path, "B", "Sheet1"}); err != nil || v.([]string)[1] != "d" {
		t.Fatalf("ExcelReadCell B sheet: got=%v err=%v", v, err)
	}
	if _, err := excelReadCell([]interpreter.Value{path, "ZZZ"}); err == nil {
		t.Fatal("ExcelReadCell 非法列名应返回错误")
	}

	if _, err := excelWriteCell([]interpreter.Value{path, "B", []interpreter.Value{"x", "y"}}); err != nil {
		t.Fatalf("ExcelWriteCell err=%v", err)
	}
	if v, err := excelReadCell([]interpreter.Value{path, "B"}); err != nil || v.([]string)[0] != "x" || v.([]string)[1] != "y" {
		t.Fatalf("WriteCell 后读取: got=%v err=%v", v, err)
	}
	if _, err := excelDeleteCell([]interpreter.Value{path, "B"}); err != nil {
		t.Fatalf("ExcelDeleteCell err=%v", err)
	}
	if v, err := excelReadCell([]interpreter.Value{path, "B"}); err != nil {
		t.Fatalf("DeleteCell 后读取 err=%v", err)
	} else if cols := v.([]string); len(cols) != 2 {
		t.Fatalf("DeleteCell 后列长度=%d want 2", len(cols))
	}

	if _, err := excelReadCell(nil); err == nil {
		t.Fatal("ExcelReadCell 缺参数应返回错误")
	}
	if _, err := excelReadCell([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelReadCell cell 非字符串应返回错误")
	}
	if _, err := excelReadCell([]interpreter.Value{path, "A", int64(1)}); err == nil {
		t.Fatal("ExcelReadCell sheetName 非字符串应返回错误")
	}
	if _, err := excelWriteCell(nil); err == nil {
		t.Fatal("ExcelWriteCell 缺参数应返回错误")
	}
	if _, err := excelWriteCell([]interpreter.Value{path, int64(1), []interpreter.Value{"x"}}); err == nil {
		t.Fatal("ExcelWriteCell cell 非字符串应返回错误")
	}
	if _, err := excelWriteCell([]interpreter.Value{path, "A", "not-list"}); err == nil {
		t.Fatal("ExcelWriteCell list 非列表应返回错误")
	}
	if _, err := excelWriteCell([]interpreter.Value{path, "A", []interpreter.Value{"x"}, int64(1)}); err == nil {
		t.Fatal("ExcelWriteCell sheetName 类型错误应返回错误")
	}
	if _, err := excelDeleteCell(nil); err == nil {
		t.Fatal("ExcelDeleteCell 缺参数应返回错误")
	}
	if _, err := excelDeleteCell([]interpreter.Value{path, int64(1)}); err == nil {
		t.Fatal("ExcelDeleteCell cell 非字符串应返回错误")
	}
	if _, err := excelDeleteCell([]interpreter.Value{path, "ZZZ"}); err == nil {
		t.Fatal("ExcelDeleteCell 非法列名应返回错误")
	}
}

func TestBiXExcelImgStyleMergeFormula(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deco.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"a"}})

	imgPath := filepath.Join(dir, "dot.png")
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("创建 png 失败: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("编码 png 失败: %v", err)
	}
	_ = f.Close()

	if _, err := excelImg([]interpreter.Value{path, "A1", imgPath}); err != nil {
		t.Fatalf("ExcelImg err=%v", err)
	}
	if _, err := excelImg([]interpreter.Value{path, "A1", imgPath, "Sheet1"}); err != nil {
		t.Fatalf("ExcelImg(sheet) err=%v", err)
	}
	if _, err := excelImg([]interpreter.Value{path, "A1", filepath.Join(dir, "missing.png")}); err == nil {
		t.Fatal("ExcelImg 图片不存在应返回错误")
	}

	style := interpreter.DictType{
		"fontBold":    true,
		"fontColor":   "FF0000",
		"bgColor":     "E0E0E0",
		"alignCenter": true,
	}
	if _, err := excelCellStyle([]interpreter.Value{path, "A1", style}); err != nil {
		t.Fatalf("ExcelCellStyle err=%v", err)
	}
	style2 := interpreter.DictType{"fontBold": true, "fontColor": "FF0000", "bgColor": "E0E0E0", "alignCenter": false}
	if _, err := excelCellStyle([]interpreter.Value{path, "A1", style2, "Sheet1"}); err != nil {
		t.Fatalf("ExcelCellStyle(sheet) err=%v", err)
	}
	// style 缺 key / 类型不对时直接 type assert panic（实现未校验），recover 记录。
	biXExpectPanic(t, "ExcelCellStyle 缺 key", func() {
		_, _ = excelCellStyle([]interpreter.Value{path, "A1", interpreter.DictType{}})
	})
	biXExpectPanic(t, "ExcelCellStyle 非字典", func() {
		_, _ = excelCellStyle([]interpreter.Value{path, "A1", "not-dict"})
	})

	if _, err := excelMergeCells([]interpreter.Value{path, "A1", "B2"}); err != nil {
		t.Fatalf("ExcelMergeCells err=%v", err)
	}
	si, err := excelSheetInfo([]interpreter.Value{path})
	if err != nil || !biXContains(si.(string), "合并单元格") {
		t.Fatalf("合并后 SheetInfo: got=%q err=%v", si, err)
	}

	if _, err := excelSetFormula([]interpreter.Value{path, "C1", "=1+2"}); err != nil {
		t.Fatalf("ExcelSetFormula err=%v", err)
	}
	if _, err := excelSetFormula([]interpreter.Value{path, "C1", "=1+2", "Sheet1"}); err != nil {
		t.Fatalf("ExcelSetFormula(sheet) err=%v", err)
	}
	if _, err := excelSetFormula([]interpreter.Value{path, "C1", "=1+2", int64(1)}); err == nil {
		t.Fatal("ExcelSetFormula sheetName 类型错误应返回错误")
	}

	if _, err := excelImg(nil); err == nil {
		t.Fatal("ExcelImg 缺参数应返回错误")
	}
	if _, err := excelImg([]interpreter.Value{path, int64(1), imgPath}); err == nil {
		t.Fatal("ExcelImg cell 非字符串应返回错误")
	}
	if _, err := excelImg([]interpreter.Value{path, "A1", int64(1)}); err == nil {
		t.Fatal("ExcelImg imgPath 非字符串应返回错误")
	}
	if _, err := excelImg([]interpreter.Value{path, "A1", imgPath, int64(1)}); err == nil {
		t.Fatal("ExcelImg sheetName 非字符串应返回错误")
	}
	if _, err := excelCellStyle(nil); err == nil {
		t.Fatal("ExcelCellStyle 缺参数应返回错误")
	}
	if _, err := excelCellStyle([]interpreter.Value{path, int64(1), style}); err == nil {
		t.Fatal("ExcelCellStyle cell 非字符串应返回错误")
	}
	if _, err := excelCellStyle([]interpreter.Value{path, "A1", style, int64(1)}); err == nil {
		t.Fatal("ExcelCellStyle sheetName 非字符串应返回错误")
	}
	if _, err := excelMergeCells(nil); err == nil {
		t.Fatal("ExcelMergeCells 缺参数应返回错误")
	}
	if _, err := excelMergeCells([]interpreter.Value{path, int64(1), "B2"}); err == nil {
		t.Fatal("ExcelMergeCells startCell 非字符串应返回错误")
	}
	if _, err := excelMergeCells([]interpreter.Value{path, "A1", int64(1)}); err == nil {
		t.Fatal("ExcelMergeCells endCell 非字符串应返回错误")
	}
	if _, err := excelMergeCells([]interpreter.Value{path, "A1", "B2", int64(1)}); err == nil {
		t.Fatal("ExcelMergeCells sheetName 非字符串应返回错误")
	}
	if _, err := excelSetFormula(nil); err == nil {
		t.Fatal("ExcelSetFormula 缺参数应返回错误")
	}
	if _, err := excelSetFormula([]interpreter.Value{path, int64(1), "=1"}); err == nil {
		t.Fatal("ExcelSetFormula cell 非字符串应返回错误")
	}
	if _, err := excelSetFormula([]interpreter.Value{path, "A1", int64(1)}); err == nil {
		t.Fatal("ExcelSetFormula formula 非字符串应返回错误")
	}
}

func TestBiXExcelToFromJson(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "json.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"name", "age"}, {"n1", "18"}, {"n2", "20"}})

	v, err := excelToJson([]interpreter.Value{path, int64(0)})
	if err != nil {
		t.Fatalf("ExcelToJson(0) err=%v", err)
	}
	var rows [][]string
	if err := json.Unmarshal([]byte(v.(string)), &rows); err != nil {
		t.Fatalf("ExcelToJson(0) 输出非法 json: %v (%q)", err, v)
	}
	if len(rows) != 3 || rows[0][0] != "name" || rows[2][1] != "20" {
		t.Fatalf("ExcelToJson(0) 内容错误: %v", rows)
	}

	v, err = excelToJson([]interpreter.Value{path, int64(1)})
	if err != nil {
		t.Fatalf("ExcelToJson(1) err=%v", err)
	}
	var maps []map[string]string
	if err := json.Unmarshal([]byte(v.(string)), &maps); err != nil {
		t.Fatalf("ExcelToJson(1) 输出非法 json: %v (%q)", err, v)
	}
	if len(maps) != 2 || maps[0]["name"] != "n1" {
		t.Fatalf("ExcelToJson(1) 内容错误: %v", maps)
	}

	v, err = excelToJson([]interpreter.Value{path, int64(2)})
	if err != nil {
		t.Fatalf("ExcelToJson(2) err=%v", err)
	}
	maps = nil
	if err := json.Unmarshal([]byte(v.(string)), &maps); err != nil {
		t.Fatalf("ExcelToJson(2) 输出非法 json: %v (%q)", err, v)
	}
	if len(maps) != 2 {
		t.Fatalf("ExcelToJson(2) 行数=%d want 2", len(maps))
	}

	if _, err := excelToJson([]interpreter.Value{path, int64(0), "Sheet1"}); err != nil {
		t.Fatalf("ExcelToJson sheet err=%v", err)
	}
	if _, err := excelToJson([]interpreter.Value{filepath.Join(dir, "no.xlsx"), int64(0)}); err == nil {
		t.Fatal("ExcelToJson 不存在文件应返回错误")
	}
	if _, err := excelToJson(nil); err == nil {
		t.Fatal("ExcelToJson 缺参数应返回错误")
	}
	if _, err := excelToJson([]interpreter.Value{int64(1), int64(0)}); err == nil {
		t.Fatal("ExcelToJson path 非字符串应返回错误")
	}
	if _, err := excelToJson([]interpreter.Value{path, "0"}); err == nil {
		t.Fatal("ExcelToJson rowHead 非整数应返回错误")
	}
	if _, err := excelToJson([]interpreter.Value{path, int64(0), int64(1)}); err == nil {
		t.Fatal("ExcelToJson sheetName 非字符串应返回错误")
	}

	// FromJson：对象 -> 写到 excel
	pathFrom := filepath.Join(dir, "from.xlsx")
	if v, err := excelFromJson([]interpreter.Value{pathFrom, `{"name":"n1","age":"18"}`}); err != nil || v != nil {
		t.Fatalf("ExcelFromJson: got=%v err=%v", v, err)
	}
	dv, err := excelReadDict([]interpreter.Value{pathFrom})
	if err != nil {
		t.Fatalf("ExcelFromJson 后读取失败: %v", err)
	}
	if dicts := dv.([]map[string]string); len(dicts) != 1 || dicts[0]["name"] != "n1" {
		t.Fatalf("ExcelFromJson 内容错误: %v", dicts)
	}
	// 带 sheetName
	pathFromSheet := filepath.Join(dir, "from2.xlsx")
	if _, err := excelFromJson([]interpreter.Value{pathFromSheet, `{"k":"v"}`, "Data"}); err != nil {
		t.Fatalf("ExcelFromJson(sheet) err=%v", err)
	}
	if got := biXExcelReadList(t, pathFromSheet, "Data"); len(got) != 2 || got[0][0] != "k" || got[1][0] != "v" {
		t.Fatalf("ExcelFromJson(sheet) 内容错误: %v", got)
	}
	// 非法 json / 非对象 json：返回 false, nil
	if v, err := excelFromJson([]interpreter.Value{pathFrom, "not json"}); err != nil || v != false {
		t.Fatalf("ExcelFromJson 非法 json: got=%v err=%v", v, err)
	}
	if v, err := excelFromJson([]interpreter.Value{pathFrom, `[{"a":1}]`}); err != nil || v != false {
		t.Fatalf("ExcelFromJson 数组 json: got=%v err=%v", v, err)
	}

	if _, err := excelFromJson(nil); err == nil {
		t.Fatal("ExcelFromJson 缺参数应返回错误")
	}
	if _, err := excelFromJson([]interpreter.Value{int64(1), "{}"}); err == nil {
		t.Fatal("ExcelFromJson path 非字符串应返回错误")
	}
	if _, err := excelFromJson([]interpreter.Value{pathFrom, int64(1)}); err == nil {
		t.Fatal("ExcelFromJson json 非字符串应返回错误")
	}
	if _, err := excelFromJson([]interpreter.Value{pathFrom, "{}", int64(1)}); err == nil {
		t.Fatal("ExcelFromJson sheetName 非字符串应返回错误")
	}
}

func TestBiXExcelShowAndNoArgErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "show.xlsx")
	biXExcelSaveBook(t, path, [][]string{{"a", "b"}})
	if _, err := excelShow([]interpreter.Value{path}); err != nil {
		t.Fatalf("ExcelShow err=%v", err)
	}
	if _, err := excelShow([]interpreter.Value{path, "Sheet1"}); err != nil {
		t.Fatalf("ExcelShow(sheet) err=%v", err)
	}
	// 不存在文件只打印错误
	if _, err := excelShow([]interpreter.Value{filepath.Join(dir, "none.xlsx")}); err != nil {
		t.Fatalf("ExcelShow 不存在文件不应返回 error: %v", err)
	}
	if _, err := excelShow(nil); err == nil {
		t.Fatal("ExcelShow 缺参数应返回错误")
	}
	if _, err := excelShow([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("ExcelShow path 非字符串应返回错误")
	}

	// 其余命令的缺参数分支
	fns := map[string]interpreter.Function{
		"ExcelInfo":      excelInfo,
		"ExcelSheetInfo": excelSheetInfo,
		"ExcelSheet":     excelSheet,
		"ExcelGetByCell": excelGetByCell,
	}
	for name, fn := range fns {
		if _, err := fn(nil); err == nil {
			t.Fatalf("%s 缺参数应返回错误", name)
		}
	}
}

func biXContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
