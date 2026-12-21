package utils

import (
	"bytes"
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var IsDebug = false

func Debug(v ...interface{}) {
	if IsDebug {
		std.Log(2, fmt.Sprint(v...), 2)
	}
}

func Debugf(format string, v ...interface{}) {
	if IsDebug {
		std.Log(2, fmt.Sprintf(format, v...), 2)
	}
}

var std = newStd()

type logger struct {
	appName         string
	terminal        bool
	outFile         bool
	outFileWriter   *os.File
	storageMaxDay   int           // 日志最多保留天数
	dir             string        // 日志目录
	clearLogSecond  time.Duration // 清理日志的周期
	outService      bool          // 日志输出到服务
	outServiceIp    string
	outServicePort  int
	outServiceConn  *net.UDPConn
	outServiceLevel []int
}

func newStd() *logger {
	return &logger{
		terminal:        true,
		outFile:         false,
		outService:      false,
		outServiceLevel: []int{3, 4, 5},
	}
}

// SetLogFile 设置日志文件名称, 文件名称可含路径(绝对或相对)
func SetLogFile(dir, name string, maxDay int) {
	std.outFile = true
	std.dir = dir
	std.appName = name
	std.storageMaxDay = maxDay
	std.clearLogSecond = 3600 * 2 * time.Second

	if len(std.dir) == 0 {
		std.dir = "./"
	}
	if len(name) == 0 {
		std.appName = "app"
	}
	if std.storageMaxDay < 1 {
		std.storageMaxDay = 7
	}

	lastName := strings.Split(name, "/")
	if len(lastName) > 0 && len(lastName[len(lastName)-1]) > 0 {
		name = name + "_"
	}
	if _, err := os.Stat(std.dir); os.IsNotExist(err) {
		_ = os.Mkdir(std.dir, os.ModePerm)
	}
	name = std.dir + name

	std.outFileWriter, _ = os.OpenFile(name+time.Now().Format("20060102")+".log",
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)

	go func() {
		timer := time.NewTicker(std.clearLogSecond)
		defer timer.Stop()

		for range timer.C {
			clearLogFile()
		}
	}()
}

func clearLogFile() {
	files := getDirFiles(std.dir)
	now := time.Now()
	// 保留时长按“天”计算：仅清理超过 storageMaxDay 天的日志。
	// storageMaxDay<=0 时（正常流程会被 SetLogFile 兜底为 7）清理所有历史日志，保持原语义。
	keepDuration := time.Duration(std.storageMaxDay) * 24 * time.Hour
	if keepDuration < 0 {
		keepDuration = 0
	}
	for _, item := range files {
		modTime := item.ModTime
		if now.Sub(modTime) > keepDuration {
			_ = os.Remove(std.dir + item.Name)
		}
	}
}

type FileInfo struct {
	Name    string
	ModTime time.Time
	Size    int64
}

func getDirFiles(path string) (files []*FileInfo) {
	dir, err := ioutil.ReadDir(path)
	if err != nil {
		return
	}
	files = make([]*FileInfo, 0)
	for _, fi := range dir {
		if !fi.IsDir() {
			files = append(files, &FileInfo{
				Name:    fi.Name(),
				ModTime: fi.ModTime(),
				Size:    fi.Size(),
			})
		}
	}
	return
}

func Close() {
	std.terminal = false
	std.outFile = false
	std.outService = false
}

func DisableTerminal() {
	std.terminal = false
}

type Level int

var LevelMap = map[Level]string{
	0: "[Print] ",
	1: "[INFO]  ",
	2: "[DEBUG] ",
	3: "[WARN]  ",
	4: "[ERROR] ",
	5: "[PANIC] ",
	6: "[Http]",
}

func (l *logger) Log(level Level, args string, times int) {
	var buffer bytes.Buffer
	buffer.WriteString(time.Now().Format("2006-01-02 15:04:05.000 "))
	buffer.WriteString(LevelMap[level])
	_, file, line, _ := runtime.Caller(times)
	fileList := strings.Split(file, "/")
	// 最多显示两级路径
	if len(fileList) > 3 {
		fileList = fileList[len(fileList)-3:]
	}

	if times != -1 {
		buffer.WriteString(strings.Join(fileList, "/"))
		buffer.WriteString(":")
		buffer.WriteString(strconv.Itoa(line))
	}

	buffer.WriteString(" \t| ")
	buffer.WriteString(args)
	buffer.WriteString("\n")
	out := buffer.Bytes()
	if l.terminal {
		_, _ = buffer.WriteTo(os.Stdout)
	}
	// 输出到文件或远程日志服务
	if l.outFile {
		_, _ = l.outFileWriter.Write(out)
	}
	if l.outService {
		for _, v := range l.outServiceLevel {
			if Level(v) == level {
				out = append([]byte("1"+l.appName+"|"), out...)
				_, _ = l.outServiceConn.Write(out)
			}
		}
	}
}
