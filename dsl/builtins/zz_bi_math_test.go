package builtins

import (
	"ChromeBot/dsl/interpreter"
	"testing"
)

func TestBiXMathAbs(t *testing.T) {
	cases := []struct {
		name string
		arg  interpreter.Value
		want interpreter.Value
	}{
		{"int64 负数", int64(-5), int64(5)},
		{"int64 正数", int64(7), int64(7)},
		{"int64 零", int64(0), int64(0)},
		{"float 负数", float64(-3.5), float64(3.5)},
		{"float 正数", float64(2.25), float64(2.25)},
		{"float 零", float64(0), float64(0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mathAbs([]interpreter.Value{tc.arg})
			if err != nil {
				t.Fatalf("abs(%v) err=%v", tc.arg, err)
			}
			if got != tc.want {
				t.Fatalf("abs(%v)=%v want %v", tc.arg, got, tc.want)
			}
		})
	}

	if _, err := mathAbs(nil); err == nil {
		t.Fatal("abs() 无参数应返回错误")
	}
	if _, err := mathAbs([]interpreter.Value{int64(1), int64(2)}); err == nil {
		t.Fatal("abs 两个参数应返回错误")
	}
	// int（非 int64/float64）不在支持类型内
	if _, err := mathAbs([]interpreter.Value{int(3)}); err == nil {
		t.Fatal("abs(int) 应返回类型错误")
	}
	if _, err := mathAbs([]interpreter.Value{"3"}); err == nil {
		t.Fatal("abs(string) 应返回类型错误")
	}
}

func TestBiXMathMaxMin(t *testing.T) {
	// max/min 目前是未实现的 todo，参数校验收下返回 (nil, nil)。
	if v, err := mathMax([]interpreter.Value{int64(1), int64(2)}); err != nil || v != nil {
		t.Fatalf("max(1,2) 现状: got=%v err=%v", v, err)
	}
	if _, err := mathMax([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("max 单参数应返回错误")
	}
	if _, err := mathMax(nil); err == nil {
		t.Fatal("max 无参数应返回错误")
	}

	if v, err := mathMin([]interpreter.Value{int64(1), int64(2), int64(3)}); err != nil || v != nil {
		t.Fatalf("min(1,2,3) 现状: got=%v err=%v", v, err)
	}
	if _, err := mathMin([]interpreter.Value{int64(1)}); err == nil {
		t.Fatal("min 单参数应返回错误")
	}
	if _, err := mathMin(nil); err == nil {
		t.Fatal("min 无参数应返回错误")
	}
}
