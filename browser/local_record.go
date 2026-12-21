package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
)

var (
	ChromeLocalRecordFilePath = ""
	fileMutex                 sync.Mutex
)

// init 只计算默认记录文件路径，不做任何磁盘 IO（避免仅导入包就创建 profiles 目录）。
func init() {
	wd, _ := os.Getwd()
	ChromeLocalRecordFilePath = filepath.Join(wd, "profiles", "record")
}

// ensureRecordDir 在真正读写记录前按需创建父目录。
func ensureRecordDir() error {
	if err := os.MkdirAll(filepath.Dir(ChromeLocalRecordFilePath), 0755); err != nil {
		return fmt.Errorf("创建记录目录失败: %w", err)
	}
	return nil
}

// readLocalRecordLocked 在调用方已持有 fileMutex 时读取记录（不存在/损坏都返回空 map）。
func readLocalRecordLocked() map[string]int {
	empty := func() map[string]int { return make(map[string]int) }
	if err := ensureRecordDir(); err != nil {
		fmt.Println(err)
		return empty()
	}

	file, err := os.OpenFile(ChromeLocalRecordFilePath, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		fmt.Printf("打开记录文件失败: %v\n", err)
		return empty()
	}
	defer file.Close()

	var data map[string]int
	if err := json.NewDecoder(file).Decode(&data); err != nil {
		// 文件为空/格式错误时返回空 map
		if errors.Is(err, os.ErrNotExist) || err.Error() == "EOF" {
			return empty()
		}
		fmt.Printf("解析记录文件失败: %v\n", err)
		return empty()
	}
	if data == nil {
		return empty()
	}
	return data
}

// writeLocalRecordLocked 在调用方已持有 fileMutex 时整体覆盖写入记录。
func writeLocalRecordLocked(data map[string]int) {
	if err := ensureRecordDir(); err != nil {
		fmt.Println(err)
		return
	}

	file, err := os.OpenFile(ChromeLocalRecordFilePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		fmt.Printf("打开记录文件写入失败: %v\n", err)
		return
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ") // 格式化JSON，便于阅读
	if err := encoder.Encode(&data); err != nil {
		fmt.Printf("写入记录文件失败: %v\n", err)
	}
}

// openLocalRecord 打开并读取记录（保留原函数名供包内调用）。
func openLocalRecord() map[string]int {
	fileMutex.Lock()
	defer fileMutex.Unlock()
	return readLocalRecordLocked()
}

// saveLocalRecord 保存记录（保留原函数名供包内调用）。
func saveLocalRecord(data map[string]int) {
	fileMutex.Lock()
	defer fileMutex.Unlock()
	writeLocalRecordLocked(data)
}

// AddLocalRecord 添加记录：读-改-写全程持有同一把锁，避免并发丢失更新。
func AddLocalRecord(userPath string, pid int) {
	if userPath == "" || pid <= 0 {
		fmt.Println("无效的记录参数：userPath为空或pid非法")
		return
	}
	fileMutex.Lock()
	defer fileMutex.Unlock()

	data := readLocalRecordLocked()
	data[userPath] = pid
	writeLocalRecordLocked(data)
}

// HasLocalRecord 检查记录：读-改-写全程持有同一把锁。
func HasLocalRecord(userPath string) bool {
	if userPath == "" {
		return false
	}
	fileMutex.Lock()
	defer fileMutex.Unlock()

	data := readLocalRecordLocked()
	pid, ok := data[userPath]
	if !ok {
		return false
	}
	if isRun, _ := isProcessRunning(pid); isRun {
		return true
	}
	delete(data, userPath)
	writeLocalRecordLocked(data)
	return false
}

// countDirectSubDirs 统计指定目录下的直接子目录数量
// 参数：
//
//	dirPath: 目标目录路径
//	skipHidden: 是否跳过隐藏目录（Windows/Linux/macOS通用）
//
// 返回值：
//
//	子目录数量 / 错误信息
func countDirectSubDirs(dirPath string, skipHidden bool) (int, error) {
	// 第一步：校验目录是否存在
	info, err := os.Stat(dirPath)
	if err != nil {
		return 0, fmt.Errorf("目录不存在或无访问权限: %w", err)
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("指定路径不是目录: %s", dirPath)
	}

	// 第二步：打开目录并读取所有条目
	dir, err := os.Open(dirPath)
	if err != nil {
		return 0, fmt.Errorf("打开目录失败: %w", err)
	}
	defer dir.Close()

	// 第三步：读取目录下的所有直接条目（不递归）
	entries, err := dir.ReadDir(-1) // -1 表示读取所有条目
	if err != nil {
		return 0, fmt.Errorf("读取目录条目失败: %w", err)
	}

	// 第四步：统计子目录数量
	count := 0
	for _, entry := range entries {
		// 过滤非目录条目
		if !entry.IsDir() {
			continue
		}

		// 可选：跳过隐藏目录
		if skipHidden && isHiddenDir(entry, dirPath) {
			continue
		}

		count++
	}

	return count, nil
}

// isHiddenDir 判断目录是否为隐藏目录（跨平台）
func isHiddenDir(entry os.DirEntry, parentDir string) bool {
	if runtime.GOOS == "windows" {
		// Windows：获取文件属性判断是否隐藏
		fullPath := filepath.Join(parentDir, entry.Name())
		info, err := os.Stat(fullPath)
		if err != nil {
			return false
		}
		// 获取Windows文件属性
		winAttr := info.Sys().(*syscall.Win32FileAttributeData)
		return winAttr.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
	} else {
		// Linux/macOS：目录名以.开头即为隐藏
		return len(entry.Name()) > 0 && entry.Name()[0] == '.'
	}
}
