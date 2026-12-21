package builtins

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/interpreter"
	"fmt"
	"regexp"
	"strings"
	"time"

	gt "github.com/mangenotwork/gathertool"
)

// 时间相关的内置方法
var timeFn = map[string]interpreter.Function{
	"now":                 timeNow,                 // now 获取当前时间的时间戳
	"sleep":               timeSleep,               // sleep 休眠 一个参数 单位ms
	"Timestamp":           timeNow,                 // Timestamp 时间戳
	"TimestampMilli":      timeNowMilli,            // TimestampMilli 时间戳 milliseconds
	"date":                timeDate,                // date 获取日期
	"TimestampToDate":     timeTimestampToDate,     // TimestampToDate 时间戳转日期  一个参数（时间戳）
	"TimestampToDateAT":   timeTimestampToDateAT,   // TimestampToDateAT 指定时间格式 第一个参数(时间戳) 第二个参数时间格式 YYYYMMDD YYYY-MM-DD YYYYMMDDHHmmss YYYY-MM-DD HH:mm:ss MMdd HHmmss
	"BeginDayUnix":        timeBeginDayUnix,        // BeginDayUnix 获取当天0点的时间戳
	"EndDayUnix":          timeEndDayUnix,          // EndDayUnix 获取当天24点的时间戳
	"MinuteAgo":           timeMinuteAgo,           // MinuteAgo 获取多少分钟前的时间戳  一个参数
	"HourAgo":             timeHourAgo,             // HourAgo 获取多少小时前的时间戳  一个参数
	"DayAgo":              timeDayAgo,              // DayAgo 获取多少天前的时间戳  一个参数
	"DayDiffAtUnix":       timeDayDiffAtUnix,       // DayDiffAtUnix 两个时间戳的插值  两个参数都是时间戳
	"DayDiff":             timeDayDiff,             // DayDiff 两个时间字符串的日期差, 返回的是天 两个参数都是时间字符串，格式是 YYYY-MM-DD HH:mm:ss
	"NowToEnd":            timeNowToEnd,            // NowToEnd 计算当前时间到这天结束还有多久,单位秒
	"IsToday":             timeIsToday,             // IsToday 判断时间戳是否是今天，返回今天的时分秒  一个参数（时间戳）
	"Timestamp2Week":      timeTimestamp2Week,      // Timestamp2Week 传入的时间戳是周几  一个参数（时间戳）
	"Timestamp2WeekXinQi": timeTimestamp2WeekXinQi, // Timestamp2WeekXinQi 传入的时间戳是星期几  一个参数（时间戳）
}

func timeNow(args []interpreter.Value) (interpreter.Value, error) {
	return time.Now().Unix(), nil
}

func timeSleep(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("sleep(int) 需要一个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("sleep(int) %s", err.Error())
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return nil, nil
}

// milliseconds
func timeNowMilli(args []interpreter.Value) (interpreter.Value, error) {
	return time.Now().UnixMilli(), nil
}

func timeDate(args []interpreter.Value) (interpreter.Value, error) {
	return time.Now().Format(gt.TimeTemplate), nil
}

func getInt(arg interpreter.Value) (int, error) {
	var value int
	switch v := arg.(type) {
	case int:
		value = v
	case int64:
		value = int(v)
	case float64:
		value = int(v)
	case ast.Integer:
		value = int(v.Value)
	default:
		return 0, fmt.Errorf("需要数字参数")
	}
	return value, nil
}

func getInt64(arg interpreter.Value) (int64, error) {
	var value int64
	switch v := arg.(type) {
	case int:
		value = int64(v)
	case int64:
		value = v
	case float64:
		value = int64(v)
	case ast.Integer:
		value = v.Value
	default:
		return 0, fmt.Errorf("需要数字参数")
	}
	return value, nil
}

func timeTimestampToDate(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("TimestampToDate(int) 需要一个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("TimestampToDate(int) %s", err.Error())
	}
	return gt.Timestamp2Date(ms), nil
}

func timeTimestampToDateAT(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("TimestampToDateAT(timestamp,template) 需要两个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("TimestampToDateAT(timestamp,template) %s", err.Error())
	}
	template, ok := args[1].(string)
	if !ok {
		return nil, fmt.Errorf("TimestampToDateAT(timestamp,template) 第二个参数要求是字符串 ")
	}
	format, err := getGoTimeFormat(template)
	if err != nil {
		return nil, fmt.Errorf("TimestampToDateAT(timestamp,template) 不支持%s格式, 正确格式如 YYYY-MM-DD, YYYYMMDDHHmmss ... ", template)
	}
	tm := time.Unix(ms, 0)
	return tm.Format(format), nil
}

// 通用时间格式符号 → Go时间格式模板 映射表
var timeFormatMap = map[string]string{
	// 基础日期格式
	"YYYYMMDD":    "20060102",
	"YYYY-MM-DD":  "2006-01-02",
	"YYYY/MM/DD":  "2006/01/02",
	"YYYY年MM月DD日": "2006年01月02日",
	"MMDD":        "0102",
	"MM-DD":       "01-02",
	"MM/DD":       "01/02",
	"YYYYMM":      "200601",
	"YYYY-MM":     "2006-01",

	// 基础时间格式
	"HHmmss":   "150405",
	"HH:mm:ss": "15:04:05",
	"HHmm":     "1504",
	"HH:mm":    "15:04",
	"mmss":     "0405",
	"mm:ss":    "04:05",

	// 组合格式（最常用）
	"YYYYMMDDHHmmss":      "20060102150405",
	"YYYY-MM-DD HH:mm:ss": "2006-01-02 15:04:05",
	"YYYY/MM/DD HH:mm:ss": "2006/01/02 15:04:05",
	"YYYY-MM-DD HH:mm":    "2006-01-02 15:04",
	"YYYYMMDDHHmm":        "200601021504",

	// 带毫秒格式
	"YYYY-MM-DD HH:mm:ss.SSS": "2006-01-02 15:04:05.000",
	"YYYYMMDDHHmmssSSS":       "20060102150405000",

	// 12小时制格式
	"YYYY-MM-DD hh:mm:ss": "2006-01-02 03:04:05", // 12小时制（需配合AM/PM）
}

// timeFormatTokens 通用时间格式符号 → Go时间格式模板。
//
// 注意大小写语义（文档约定）：
//   - MM 为月份（2位），M/m 为月份（1位）；
//   - mm 为分钟（2位），m 为月份（1位），因此不能先 ToUpper 再替换；
//   - ss 为秒（2位），s 为秒（1位）；
//   - HH 为24小时制（2位），hh 为12小时制（2位），H 为24小时制（1位），h 为12小时制（1位）。
//
// 切片必须按 token 长度从长到短排列，保证 YYYY 优先于 YY/y、MM 优先于 M、mm 优先于 m。
var timeFormatTokens = []struct {
	token string
	goFmt string
}{
	{"YYYY", "2006"}, // 4位年份
	{"yyyy", "2006"},
	{"SSS", "000"}, // 毫秒
	{"HH", "15"},   // 24小时制
	{"hh", "03"},   // 12小时制
	{"MM", "01"},   // 月份（2位）
	{"mm", "04"},   // 分钟（2位）
	{"DD", "02"},   // 日期（2位）
	{"dd", "02"},
	{"ss", "05"}, // 秒（2位）
	{"YY", "06"}, // 2位年份
	{"yy", "06"},
	{"M", "1"},  // 月份（1位）
	{"m", "1"},  // 单字符 m 为月份（与 mm=分钟 区分）
	{"D", "2"},  // 日期（1位）
	{"H", "15"}, // 24小时制（1位）
	{"d", "2"},
	{"h", "3"},  // 12小时制（1位）
	{"s", "5"},  // 秒（1位）
	{"y", "06"}, // 单字符 y 为2位年份
}

// 将通用时间格式符号转换为Go的时间格式模板。
//
// 先按精确格式查表，未命中时按 token 逐段替换；替换从原字符串当前下标开始做最长匹配，
// 不做全字符串 ReplaceAll，避免 "mm" 被先替换成月份后无法再识别分钟。
func getGoTimeFormat(inputFormat string) (string, error) {
	normalizedFormat := strings.TrimSpace(inputFormat)
	if normalizedFormat == "" {
		return "", fmt.Errorf("不支持的时间格式：%s", inputFormat)
	}

	if goFormat, ok := timeFormatMap[normalizedFormat]; ok {
		return goFormat, nil
	}

	var builder strings.Builder
	builder.Grow(len(normalizedFormat))
	for i := 0; i < len(normalizedFormat); {
		matched := false
		for _, rule := range timeFormatTokens {
			if strings.HasPrefix(normalizedFormat[i:], rule.token) {
				builder.WriteString(rule.goFmt)
				i += len(rule.token)
				matched = true
				break
			}
		}
		if !matched {
			builder.WriteByte(normalizedFormat[i])
			i++
		}
	}

	goFormat := builder.String()
	// 验证替换后的格式是否合法（避免无意义格式）
	if isInvalidFormat(goFormat) {
		return "", fmt.Errorf("不支持的时间格式：%s", inputFormat)
	}

	return goFormat, nil
}

// 简单验证Go时间格式是否合法（避免空/纯符号）
func isInvalidFormat(format string) bool {
	// 匹配仅包含符号的格式（无时间占位符）
	reg := regexp.MustCompile(`^[^\d]+$`)
	return format == "" || reg.MatchString(format)
}

// 通用时间格式化函数（封装常用逻辑）
func formatTime(t time.Time, inputFormat string) (string, error) {
	goFormat, err := getGoTimeFormat(inputFormat)
	if err != nil {
		return "", err
	}
	return t.Format(goFormat), nil
}

// 通用时间解析函数（将字符串转time.Time）
func parseTime(timeStr, inputFormat string) (time.Time, error) {
	goFormat, err := getGoTimeFormat(inputFormat)
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(goFormat, timeStr)
}

func timeBeginDayUnix(args []interpreter.Value) (interpreter.Value, error) {
	return gt.BeginDayUnix(), nil
}

func timeEndDayUnix(args []interpreter.Value) (interpreter.Value, error) {
	return gt.EndDayUnix(), nil
}

func timeMinuteAgo(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("MinuteAgo(int) 需要一个参数")
	}
	ms, err := getInt(args[0])
	if err != nil {
		return nil, fmt.Errorf("MinuteAgo(int) %s", err.Error())
	}
	return gt.MinuteAgo(ms), nil
}

func timeHourAgo(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("HourAgo(int) 需要一个参数")
	}
	ms, err := getInt(args[0])
	if err != nil {
		return nil, fmt.Errorf("HourAgo(int) %s", err.Error())
	}
	return gt.HourAgo(ms), nil
}

func timeDayAgo(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("DayAgo(int) 需要一个参数")
	}
	ms, err := getInt(args[0])
	if err != nil {
		return nil, fmt.Errorf("DayAgo(int) %s", err.Error())
	}
	return gt.DayAgo(ms), nil
}

func timeDayDiffAtUnix(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("DayDiffAtUnix(int, int) 需要两个参数")
	}
	ms1, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("DayDiffAtUnix(int, int) %s", err.Error())
	}
	ms2, err := getInt64(args[1])
	if err != nil {
		return nil, fmt.Errorf("DayDiffAtUnix(int, int) %s", err.Error())
	}

	return gt.DayDiffAtUnix(ms1, ms2), nil
}

func timeDayDiff(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("DayDiff(str, str) 需要两个参数")
	}
	s1, ok := args[0].(string)
	if !ok {
		return nil, fmt.Errorf("DayDiff(str, str) 参数要求是字符串 ")
	}
	s2, ok := args[1].(string)
	if !ok {
		return nil, fmt.Errorf("DayDiff(str, str) 参数要求是字符串 ")
	}

	return gt.DayDiff(s1, s2), nil
}

func timeNowToEnd(args []interpreter.Value) (interpreter.Value, error) {
	res, err := gt.NowToEnd()
	if err != nil {
		return nil, fmt.Errorf("NowToEnd出现错误%s", err.Error())
	}
	return res, nil
}

func timeIsToday(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("DayAgo(int) 需要一个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("DayAgo(int) %s", err.Error())
	}
	return gt.IsToday(ms), nil
}

func timeTimestamp2Week(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("DayAgo(int) 需要一个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("DayAgo(int) %s", err.Error())
	}
	return gt.Timestamp2Week(ms), nil
}

func timeTimestamp2WeekXinQi(args []interpreter.Value) (interpreter.Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("DayAgo(int) 需要一个参数")
	}
	ms, err := getInt64(args[0])
	if err != nil {
		return nil, fmt.Errorf("DayAgo(int) %s", err.Error())
	}
	return gt.Timestamp2WeekXinQi(ms), nil
}
