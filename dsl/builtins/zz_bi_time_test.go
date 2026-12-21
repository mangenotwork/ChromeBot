package builtins

import (
	"ChromeBot/dsl/ast"
	"ChromeBot/dsl/interpreter"
	"strings"
	"testing"
	"time"

	gt "github.com/mangenotwork/gathertool"
)

func biXWeekday(ts int64) (string, string) {
	switch time.Unix(ts, 0).Weekday() {
	case time.Sunday:
		return "周天", "星期天"
	case time.Monday:
		return "周一", "星期一"
	case time.Tuesday:
		return "周二", "星期二"
	case time.Wednesday:
		return "周三", "星期三"
	case time.Thursday:
		return "周四", "星期四"
	case time.Friday:
		return "周五", "星期五"
	case time.Saturday:
		return "周六", "星期六"
	}
	return "周一", "星期一"
}

func TestBiXTimeNowDate(t *testing.T) {
	before := time.Now().Unix()
	got, err := timeNow(nil)
	if err != nil {
		t.Fatalf("now err=%v", err)
	}
	ts, ok := got.(int64)
	if !ok {
		t.Fatalf("now 返回类型=%T", got)
	}
	after := time.Now().Unix()
	if ts < before-1 || ts > after+1 {
		t.Fatalf("now=%d 超出上下界 [%d,%d]", ts, before, after)
	}
	if v, err := timeNow([]interpreter.Value{int64(1)}); err != nil || v.(int64) < before {
		t.Fatalf("Timestamp(多参数) 现状: got=%v err=%v", v, err)
	}
	mv, merr := timeNowMilli(nil)
	if merr != nil {
		t.Fatalf("TimestampMilli err=%v", merr)
	}
	ms, ok := mv.(int64)
	if !ok || ms < time.Now().Add(-120*time.Second).UnixMilli() || ms > time.Now().Add(120*time.Second).UnixMilli() {
		t.Fatalf("TimestampMilli=%v 超出 ±120s", mv)
	}

	dateVal, err := timeDate(nil)
	if err != nil {
		t.Fatalf("date err=%v", err)
	}
	parsed, err := time.ParseInLocation(gt.TimeTemplate, dateVal.(string), time.Local)
	if err != nil {
		t.Fatalf("date 返回值无法解析: %v (%q)", err, dateVal)
	}
	if d := time.Since(parsed); d < -120*time.Second || d > 120*time.Second {
		t.Fatalf("date=%q 与当前时间偏差超 ±120s: %v", dateVal, d)
	}
}

func TestBiXTimeSleep(t *testing.T) {
	start := time.Now()
	v, err := timeSleep([]interpreter.Value{int64(50)})
	elapsed := time.Since(start)
	if err != nil || v != nil {
		t.Fatalf("sleep(50): got=%v err=%v", v, err)
	}
	if elapsed < 40*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("sleep(50) 耗时=%v 不在 [40ms,2s]", elapsed)
	}

	// 0 参数 / 类型错误 / 参数过多
	if _, err := timeSleep(nil); err == nil {
		t.Fatal("sleep() 无参数应返回错误")
	}
	if _, err := timeSleep([]interpreter.Value{"abc"}); err == nil {
		t.Fatal("sleep(string) 应返回类型错误")
	}
	if _, err := timeSleep([]interpreter.Value{int64(1), int64(2)}); err == nil {
		t.Fatal("sleep 两个参数应返回错误")
	}
}

func TestBiXTimeFormatConvert(t *testing.T) {
	ts := int64(1700000000)
	if got, err := timeTimestampToDate([]interpreter.Value{ts}); err != nil || got != time.Unix(ts, 0).Format(gt.TimeTemplate) {
		t.Fatalf("TimestampToDate: got=%v err=%v", got, err)
	}
	if _, err := timeTimestampToDate(nil); err == nil {
		t.Fatal("TimestampToDate 缺参数应返回错误")
	}
	if _, err := timeTimestampToDate([]interpreter.Value{"1700000000"}); err == nil {
		t.Fatal("TimestampToDate(string) 应返回类型错误")
	}

	cases := []struct {
		ts       int64
		template string
		goFormat string
	}{
		{ts, "YYYY-MM-DD", "2006-01-02"},
		{ts, "YYYYMMDD", "20060102"},
		{ts, "YYYY/MM/DD", "2006/01/02"},
		{ts, "YYYY\u5e74MM\u6708DD\u65e5", "2006\u5e7401\u670802\u65e5"},
		{ts, "MMDD", "0102"},
		{ts, "HH:mm:ss", "15:04:05"},
		{ts, "YYYY-MM-DD HH:mm:ss", "2006-01-02 15:04:05"},
		{ts, "YYYYMMDDHHmmss", "20060102150405"},
	}
	for _, tc := range cases {
		got, err := timeTimestampToDateAT([]interpreter.Value{tc.ts, tc.template})
		want := time.Unix(tc.ts, 0).Format(tc.goFormat)
		if err != nil || got != want {
			t.Fatalf("TimestampToDateAT(%q): got=%v want=%v err=%v", tc.template, got, want, err)
		}
	}

	// 可选数字类型分支
	if got, err := timeTimestampToDateAT([]interpreter.Value{float64(ts), "YYYY-MM-DD"}); err != nil || got != time.Unix(ts, 0).Format("2006-01-02") {
		t.Fatalf("TimestampToDateAT(float64): got=%v err=%v", got, err)
	}
	if got, err := timeTimestampToDateAT([]interpreter.Value{ast.Integer{Value: ts}, "YYYY-MM-DD"}); err != nil || got != time.Unix(ts, 0).Format("2006-01-02") {
		t.Fatalf("TimestampToDateAT(ast.Integer): got=%v err=%v", got, err)
	}

	if _, err := timeTimestampToDateAT([]interpreter.Value{ts, "abc"}); err == nil {
		t.Fatal("TimestampToDateAT 非法格式应返回错误")
	}
	if _, err := timeTimestampToDateAT([]interpreter.Value{ts, int64(1)}); err == nil {
		t.Fatal("TimestampToDateAT 第二个参数非字符串应返回错误")
	}
	if _, err := timeTimestampToDateAT([]interpreter.Value{"x", "YYYY-MM-DD"}); err == nil {
		t.Fatal("TimestampToDateAT 时间戳类型错误应返回错误")
	}
	if _, err := timeTimestampToDateAT([]interpreter.Value{ts}); err == nil {
		t.Fatal("TimestampToDateAT 缺参数应返回错误")
	}
}

func TestBiXTimeGoFormat(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"YYYY-MM-DD", "2006-01-02"},
		{"yyyy-MM-dd", "2006-01-02"},
		{"yyyy-mm-dd", "2006-04-02"}, // 小写 mm 为分钟（文档约定，与 MM=月份 区分）
		{"  YYYY/MM/DD  ", "2006/01/02"},
		{"MMDD", "0102"},
		{"MMdd", "0102"},
		{"MM", "01"},
		{"mm", "04"},
		{"m", "1"},
		{"HH:mm:ss", "15:04:05"},
		{"hh:mm:ss", "03:04:05"},
		{"YYYY-MM-DD HH:mm:ss", "2006-01-02 15:04:05"},
		{"YYYYMMDDHHmmss", "20060102150405"},
		{"YYYYMMDDHHmmssSSS", "20060102150405000"},
	}
	for _, tc := range cases {
		got, err := getGoTimeFormat(tc.in)
		if err != nil {
			t.Fatalf("getGoTimeFormat(%q) err=%v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("getGoTimeFormat(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "abc", "   "} {
		if got, err := getGoTimeFormat(bad); err == nil {
			t.Fatalf("getGoTimeFormat(%q) 应返回错误, got=%q", bad, got)
		}
	}
	if isInvalidFormat("") != true || isInvalidFormat("abc") != true || isInvalidFormat("2006") != false {
		t.Fatal("isInvalidFormat 判定错误")
	}

	// formatTime / parseTime
	ft, err := formatTime(time.Unix(0, 0), "YYYY-MM-DD")
	if err != nil || ft != time.Unix(0, 0).Format("2006-01-02") {
		t.Fatalf("formatTime: got=%v err=%v", ft, err)
	}
	if _, err := formatTime(time.Now(), "abc"); err == nil {
		t.Fatal("formatTime 非法格式应返回错误")
	}
	pt, err := parseTime("2023-01-02", "YYYY-MM-DD")
	if err != nil {
		t.Fatalf("parseTime err=%v", err)
	}
	if pt.Year() != 2023 || pt.Month() != time.January || pt.Day() != 2 {
		t.Fatalf("parseTime=%v", pt)
	}
	if _, err := parseTime("2023-01-02", "abc"); err == nil {
		t.Fatal("parseTime 非法格式应返回错误")
	}
}

func TestBiXTimeDayBorders(t *testing.T) {
	now := time.Now()
	v, err := timeBeginDayUnix(nil)
	if err != nil {
		t.Fatalf("BeginDayUnix err=%v", err)
	}
	begin := v.(int64)
	wantBegin := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix()
	if begin != wantBegin {
		t.Fatalf("BeginDayUnix=%d want=%d", begin, wantBegin)
	}
	v, err = timeEndDayUnix(nil)
	if err != nil {
		t.Fatalf("EndDayUnix err=%v", err)
	}
	ending := v.(int64)
	if ending-begin != 86400 {
		t.Fatalf("EndDayUnix-BeginDayUnix=%d want 86400", ending-begin)
	}
	if now.Unix() < begin || now.Unix() > ending {
		t.Fatalf("当前时间 %d 不在 [%d,%d]", now.Unix(), begin, ending)
	}
}

func TestBiXTimeAgoAndDiff(t *testing.T) {
	offsets := []struct {
		name string
		sec  int64
		fn   interpreter.Function
	}{
		{"MinuteAgo", 5 * 60, timeMinuteAgo},
		{"HourAgo", 3 * 3600, timeHourAgo},
		{"DayAgo", 2 * 86400, timeDayAgo},
	}
	for _, tc := range offsets {
		got, err := tc.fn([]interpreter.Value{int64(tc.sec / (map[string]int64{"MinuteAgo": 60, "HourAgo": 3600, "DayAgo": 86400})[tc.name])})
		if err != nil {
			t.Fatalf("%s err=%v", tc.name, err)
		}
		after := time.Now().Unix()
		if d := after - tc.sec - got.(int64); d < -2 || d > 2 {
			t.Fatalf("%s 返回值偏差 %ds", tc.name, d)
		}
		// int 类型参数也支持
		if _, err := tc.fn([]interpreter.Value{int(1)}); err != nil {
			t.Fatalf("%s(int) err=%v", tc.name, err)
		}
		if _, err := tc.fn(nil); err == nil {
			t.Fatalf("%s 缺参数应返回错误", tc.name)
		}
		if _, err := tc.fn([]interpreter.Value{"x"}); err == nil {
			t.Fatalf("%s(string) 应返回类型错误", tc.name)
		}
	}

	if v, err := timeDayDiffAtUnix([]interpreter.Value{int64(1000), int64(1000 + 2*86400)}); err != nil || v != 2 {
		t.Fatalf("DayDiffAtUnix: got=%v err=%v", v, err)
	}
	if v, err := timeDayDiffAtUnix([]interpreter.Value{int64(1000 + 2*86400), int64(1000)}); err != nil || v != -2 {
		t.Fatalf("DayDiffAtUnix 反向: got=%v err=%v", v, err)
	}
	if v, err := timeDayDiffAtUnix([]interpreter.Value{int64(1000), int64(1000)}); err != nil || v != 0 {
		t.Fatalf("DayDiffAtUnix 相同: got=%v err=%v", v, err)
	}
	if _, err := timeDayDiffAtUnix([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("DayDiffAtUnix 缺参数应返回错误")
	}
	if _, err := timeDayDiffAtUnix([]interpreter.Value{"a", int64(1)}); err == nil {
		t.Fatal("DayDiffAtUnix 类型错误应返回错误")
	}

	if v, err := timeDayDiff([]interpreter.Value{"2023-01-01", "2023-01-03"}); err != nil || v != 2 {
		t.Fatalf("DayDiff: got=%v err=%v", v, err)
	}
	if v, err := timeDayDiff([]interpreter.Value{"2023-01-03", "2023-01-01"}); err != nil || v != -2 {
		t.Fatalf("DayDiff 反向: got=%v err=%v", v, err)
	}
	if v, err := timeDayDiff([]interpreter.Value{"2023-01-01", "2023-01-01"}); err != nil || v != 0 {
		t.Fatalf("DayDiff 相同: got=%v err=%v", v, err)
	}
	if _, err := timeDayDiff([]interpreter.Value{"2023-01-01"}); err == nil {
		t.Fatal("DayDiff 缺参数应返回错误")
	}
	if _, err := timeDayDiff([]interpreter.Value{int64(1), "2023-01-01"}); err == nil {
		t.Fatal("DayDiff 类型错误应返回错误")
	}
}

func TestBiXTimeNowToEndIsTodayWeek(t *testing.T) {
	if v, err := timeNowToEnd(nil); err != nil || v.(int64) < 0 || v.(int64) > 86400 {
		t.Fatalf("NowToEnd: got=%v err=%v", v, err)
	}

	nowToday, err := timeIsToday([]interpreter.Value{time.Now().Unix()})
	if err != nil {
		t.Fatalf("IsToday err=%v", err)
	}
	if s := nowToday.(string); !strings.HasPrefix(s, "今天 ") {
		t.Fatalf("IsToday(now)=%q 应以 \"今天 \" 开头", s)
	}
	yesterday := time.Now().Add(-25 * time.Hour).Unix()
	if v, err := timeIsToday([]interpreter.Value{yesterday}); err != nil {
		t.Fatalf("IsToday(yesterday) err=%v", err)
	} else if s := v.(string); s != time.Unix(yesterday, 0).Format(gt.TimeTemplate) {
		t.Fatalf("IsToday(yesterday)=%q want %q", s, time.Unix(yesterday, 0).Format(gt.TimeTemplate))
	}
	if _, err := timeIsToday(nil); err == nil {
		t.Fatal("IsToday 缺参数应返回错误")
	}
	if _, err := timeIsToday([]interpreter.Value{"x"}); err == nil {
		t.Fatal("IsToday 类型错误应返回错误")
	}

	ts := int64(1700000000)
	wantWeek, wantXinQi := biXWeekday(ts)
	if v, err := timeTimestamp2Week([]interpreter.Value{ts}); err != nil || v != wantWeek {
		t.Fatalf("Timestamp2Week: got=%v want=%v err=%v", v, wantWeek, err)
	}
	if v, err := timeTimestamp2WeekXinQi([]interpreter.Value{ts}); err != nil || v != wantXinQi {
		t.Fatalf("Timestamp2WeekXinQi: got=%v want=%v err=%v", v, wantXinQi, err)
	}
	// 覆盖一周全部星期映射
	for d := int64(0); d < 7; d++ {
		tsd := ts + d*86400
		wWeek, wXinQi := biXWeekday(tsd)
		if v, err := timeTimestamp2Week([]interpreter.Value{tsd}); err != nil || v != wWeek {
			t.Fatalf("Timestamp2Week(%d): got=%v want=%v err=%v", tsd, v, wWeek, err)
		}
		if v, err := timeTimestamp2WeekXinQi([]interpreter.Value{tsd}); err != nil || v != wXinQi {
			t.Fatalf("Timestamp2WeekXinQi(%d): got=%v want=%v err=%v", tsd, v, wXinQi, err)
		}
	}
	if _, err := timeTimestamp2Week(nil); err == nil {
		t.Fatal("Timestamp2Week 缺参数应返回错误")
	}
	if _, err := timeTimestamp2Week([]interpreter.Value{"x"}); err == nil {
		t.Fatal("Timestamp2Week 类型错误应返回错误")
	}
	if _, err := timeTimestamp2WeekXinQi(nil); err == nil {
		t.Fatal("Timestamp2WeekXinQi 缺参数应返回错误")
	}
	if _, err := timeTimestamp2WeekXinQi([]interpreter.Value{"x"}); err == nil {
		t.Fatal("Timestamp2WeekXinQi 类型错误应返回错误")
	}
}
