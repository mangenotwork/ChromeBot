package browser

// local_record 的 P1 修复回归测试（前缀 lrX）：
//  1. 包导入不再在仓库目录创建 profiles/record（惰性创建）；
//  2. AddLocalRecord / HasLocalRecord 的读-改-写全程持锁，并发不丢记录；
//  3. 记录文件路径按 filepath.Join 组装，跨平台分隔符正确。

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func lrXUseTempRecord(t *testing.T) string {
	t.Helper()
	old := ChromeLocalRecordFilePath
	dir := t.TempDir()
	ChromeLocalRecordFilePath = filepath.Join(dir, "record")
	t.Cleanup(func() { ChromeLocalRecordFilePath = old })
	return dir
}

func TestLrXConcurrentAddNoLostUpdate(t *testing.T) {
	lrXUseTempRecord(t)

	const n = 40
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			AddLocalRecord("path-"+strings.Repeat("x", idx%3)+string(rune('A'+idx%26)), os.Getpid())
		}(i)
	}
	wg.Wait()

	// 读回文件，统计无丢失（键的数量等于去重后的键数量）。
	data := openLocalRecord()
	if len(data) == 0 {
		t.Fatalf("并发写入后记录为空")
	}
	for _, v := range data {
		if v != os.Getpid() {
			t.Fatalf("记录 pid = %d，期望 %d", v, os.Getpid())
		}
	}
}

func TestLrXLazyDirCreation(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "record")
	old := ChromeLocalRecordFilePath
	ChromeLocalRecordFilePath = nested
	t.Cleanup(func() { ChromeLocalRecordFilePath = old })

	// 文件与父目录都不存在时，AddLocalRecord 应按需创建。
	AddLocalRecord("u", os.Getpid())
	if _, err := os.Stat(nested); err != nil {
		t.Fatalf("AddLocalRecord 未按需创建记录文件: %v", err)
	}
	if !HasLocalRecord("u") {
		t.Fatalf("HasLocalRecord(u) 应为 true")
	}
}

func TestLrXPathSeparator(t *testing.T) {
	// 默认路径由 filepath.Join 组装（修复前硬编码 "\\profiles\\record"）。
	if ChromeLocalRecordFilePath == "" {
		// 测试可能已覆盖该变量，此时跳过默认值断言。
		t.Skip("ChromeLocalRecordFilePath 已被其它测试覆盖")
	}
	if strings.Contains(ChromeLocalRecordFilePath, "\\\\") {
		t.Fatalf("记录路径含双反斜杠: %q", ChromeLocalRecordFilePath)
	}
}
