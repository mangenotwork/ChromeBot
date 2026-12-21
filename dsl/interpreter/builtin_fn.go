package interpreter

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"html/template"
	"os"
	"reflect"
	"strings"
)

// 注册内置函数
func (i *Interpreter) registerBuiltins() {

	builtinFnMap := map[string]Function{
		"print":   builtinPrint,  // print 打印函数
		"int":     builtinInt,    // int 类型转换 数值字符串转换数值类型
		"str":     builtinStr,    // str 类型转换 转换为字符串类型
		"len":     builtinLen,    // len 获取传入类型的长度，arg是任意类型，返回长度
		"keys":    builtinKeys,   // keys  获取字典的keys
		"values":  builtinValues, // values  获取字典的values
		"items":   builtinItems,  // items  获取所有键值对（每个键值对是一个包含两个元素的列表）
		"has":     builtinHas,    // has 字典或列表是否存在元素, arg第一个是字典或列表， 第二个是要找的元素
		"delete":  builtinDelete, // delete 删除字典或列表的指定元素, arg第一个是字典或列表， 第二个是要找的元素
		"type_of": builtinTypeOf, // type_of 获取变量类型
		"copy":    builtinCopy,   // copy 深拷贝变量
		"append":  builtAppend,   // append(list, item) 给List增加元素
		"exit":    builtExit,     // exit 退出程序
		"tpl":     builtTpl,      // tpl(str, dict) 字符串模板拼接  tpl("hello {{.word}}", {"word":"小红"}) ->  hello 小红
	}
	for name, fn := range builtinFnMap {
		i.global.SetFunc(name, fn)
	}
}

func builtinPrint(args []Value) (Value, error) {
	if len(args) == 0 {
		fmt.Println()
		return nil, nil
	}
	// 打印所有参数
	for i, arg := range args {
		if i > 0 {
			fmt.Print(" ")
		}
		switch arg := arg.(type) {
		case DictType, []Value, map[interface{}]interface{}, []map[interface{}]interface{}, []map[string]string:
			fmt.Print(dictToString(arg))

		default:
			fmt.Print(arg)
		}
	}
	fmt.Println()
	// 为了支持链式调用，返回最后一个参数
	// 如果没有参数，返回 nil
	if len(args) > 0 {
		return args[len(args)-1], nil
	}
	return nil, nil
}

func dictToString(data Value) string {
	if data == nil {
		return "nil"
	}

	//fmt.Printf("%T \n", data)

	switch data := data.(type) {
	case DictType:
		return formatMap(data)
	case []map[string]string:
		return formatStringMapArr(data)
	case map[string]string:
		return formatStringMap(data)
	case []Value:
		return formatSlice(data)
	}

	return fmt.Sprint(data)
}

// 辅助函数：处理 DictType
func formatMap(data DictType) string {
	if data == nil {
		return "dict[]"
	}

	var sb strings.Builder
	sb.WriteString("dict[")

	first := true
	for key, value := range data {
		if !first {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprint(key))
		sb.WriteString(":")
		sb.WriteString(dictToString(value))
		first = false
	}

	sb.WriteString("]")
	return sb.String()
}

// 辅助函数：处理 map[string]string
func formatStringMapArr(data []map[string]string) string {
	if data == nil {
		return "dict[]"
	}

	var sb strings.Builder
	sb.WriteString("dict[")

	first := true
	for key, value := range data {
		if !first {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprint(key))
		sb.WriteString(":")
		sb.WriteString(dictToString(value))
		first = false
	}

	sb.WriteString("]")
	return sb.String()
}

func formatStringMap(data map[string]string) string {
	if data == nil {
		return "dict[]"
	}

	var sb strings.Builder
	sb.WriteString("dict[")

	first := true
	for key, value := range data {
		if !first {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprint(key))
		sb.WriteString(":")
		sb.WriteString(dictToString(value))
		first = false
	}

	sb.WriteString("]")
	return sb.String()
}

// 辅助函数：处理切片
func formatSlice(data []Value) string {
	var sb strings.Builder
	sb.WriteString("[")

	first := true
	for _, elem := range data {
		if !first {
			sb.WriteString(", ")
		}
		sb.WriteString(dictToString(elem))
		first = false
	}

	sb.WriteString("]")
	return sb.String()
}

func builtinInt(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("int() 需要一个参数")
	}
	switch v := args[0].(type) {
	case int64:
		return v, nil
	case float64:
		return int64(v), nil
	case string:
		var result int64
		_, err := fmt.Sscanf(v, "%d", &result)
		if err != nil {
			return nil, fmt.Errorf("无法转换字符串为int: %s", v)
		}
		return result, nil
	case bool:
		if v {
			return int64(1), nil
		}
		return int64(0), nil
	default:
		return nil, fmt.Errorf("无法转换为int: %T", args[0])
	}
}

func builtinStr(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("str() 需要一个参数")
	}
	return fmt.Sprintf("%v", args[0]), nil
}

func builtinLen(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("len() 需要一个参数")
	}
	switch v := args[0].(type) {
	case string:
		return int64(len(v)), nil
	case []Value: // 添加对列表的支持
		return int64(len(v)), nil
	case DictType: // 字典
		return int64(len(v)), nil
	default:
		return nil, fmt.Errorf("len() 不支持的类型: %T", args[0])
	}
}

func builtinKeys(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("keys() 需要一个参数")
	}
	dict, ok := args[0].(DictType)
	if !ok {
		return nil, fmt.Errorf("keys() 只支持字典，得到: %T", args[0])
	}
	keys := make([]Value, 0, len(dict))
	for key := range dict {
		keys = append(keys, key)
	}
	return keys, nil
}

func builtinValues(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("values() 需要一个参数")
	}
	dict, ok := args[0].(DictType)
	if !ok {
		return nil, fmt.Errorf("values() 只支持字典，得到: %T", args[0])
	}
	values := make([]Value, 0, len(dict))
	for _, value := range dict {
		values = append(values, value)
	}
	return values, nil
}

func builtinItems(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("items() 需要一个参数")
	}
	dict, ok := args[0].(DictType)
	if !ok {
		return nil, fmt.Errorf("items() 只支持字典，得到: %T", args[0])
	}
	items := make([]Value, 0, len(dict))
	for key, value := range dict {
		pair := []Value{key, value}
		items = append(items, pair)
	}
	return items, nil
}

func builtinHas(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("has_key() 需要两个参数: dict, key")
	}

	var exists Value

	switch args[0].(type) {
	case DictType:
		dict := args[0].(DictType)
		_, exists = dict[args[1]]
	case []Value:
		exists = false
		for _, v := range args[0].([]Value) {
			// 使用深度比较，避免对切片/字典等不可比较类型使用 == 触发 panic
			if reflect.DeepEqual(v, args[1]) {
				exists = true
				break
			}
		}
	default:
		return nil, fmt.Errorf("has_key() 第一个参数必须是字典或者是列表，得到: %T", args[0])

	}

	return exists, nil
}

func builtinDelete(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("delete() 需要两个参数: dict, key")
	}
	dict, ok := args[0].(DictType)
	if !ok {
		return nil, fmt.Errorf("delete() 第一个参数必须是字典，得到: %T", args[0])
	}

	// todo List类型也要支持

	delete(dict, args[1])
	return nil, nil
}

func builtinTypeOf(args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("type_of() 需要一个参数")
	}
	switch v := args[0].(type) {
	case int64:
		return "int", nil
	case float64:
		return "float", nil
	case string:
		return "string", nil
	case bool:
		return "bool", nil
	case []Value: // 优先匹配 []Value（如果切片元素类型是 Value）
		return "list", nil
	case []interface{}: // 匹配通用 []interface{} 切片
		return "list", nil
	case map[Value]Value: // 优先匹配 map[Value]Value（如果Map的键值都是 Value）
		return "dict", nil
	case map[interface{}]interface{}: // 匹配通用 map[interface{}]interface{}
		return "dict", nil
	case DictType:
		return "dict", nil
	default:
		switch fmt.Sprintf("%T", v) {
		case "[]int", "[]string", "[]bool": // 常见基础类型切片
			return "list", nil
		case "map[string]interface{}", "map[int]interface{}": // 常见基础类型键Map
			return "dict", nil
		default:
			return "unknown", nil
		}
	}
}

func builtinCopy(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("copy(arg,arg) 需要两个参数")
	}

	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(args[0]); err != nil {
		return nil, nil
	}
	_ = gob.NewDecoder(bytes.NewBuffer(buf.Bytes())).Decode(args[1])
	return nil, nil
}

func builtAppend(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("append(list, item) 需要两个参数")
	}

	list, ok := args[0].([]Value)
	if !ok {
		return nil, fmt.Errorf("append(list, item) 第一个参数必须是列表，得到: %T", args[0])
	}

	return append(list, args[1]), nil
}

// ExitFunc 是 exit() 内置函数使用的退出钩子，默认行为与 os.Exit(0) 一致；
// 作为库嵌入或测试时可替换为不终止进程的实现。
var ExitFunc = os.Exit

func builtExit(args []Value) (Value, error) {
	ExitFunc(0)
	return nil, nil
}

func builtTpl(args []Value) (Value, error) {
	if len(args) != 2 {
		fmt.Println("tpl(str, dict) 要求两个参数")
		return "", fmt.Errorf(("tpl(str, dict) 要求两个参数"))
	}

	str, strOk := args[0].(string)
	if !strOk {
		fmt.Println("tpl(str, dict) 要求第一个参数是字符串")
		return "", fmt.Errorf(("tpl(str, dict) 要求第一个参数是字符串"))
	}

	dict, dictOK := args[1].(DictType)
	if !dictOK {
		fmt.Println("tpl(str, dict) 要求第二个参数是字典")
		return "", fmt.Errorf(("tpl(str, dict) 要求第二个参数是字典"))
	}

	t, err := template.New("").Parse(str)
	if err != nil {
		return "", fmt.Errorf("tpl: 模板解析失败: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, dict); err != nil {
		return "", fmt.Errorf("tpl: 模板执行失败: %w", err)
	}
	return buf.String(), nil
}
