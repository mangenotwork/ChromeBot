# ChromeBot Script

> 语言 / Language: **English** | [简体中文](DSL_v0.1.md)

ChromeBot Script is a DSL based on ATS. It is mainly used for writing scripts that let ChromeBot execute automation tasks. Script files use the `.cbs` extension.

## Run
chromeBot.exe case.cbs

## Syntax

### SDL syntax design
- The goal is to make the script implementation process focus on precise process expression: the syntax should be simple, operations are mostly imperative, and scripts execute sequentially from top to bottom. Functional programming and object-oriented programming are omitted to simplify script writing, at the cost of reusability.
    I believe a script should focus only on the task logic that is executed in order at the moment; all script code is usable only in the current task and should not be reused by other tasks, which cleanly avoids coupling between scripts.
- Because it mainly writes automation scripts, the design is minimal: only number, string, boolean, list, and dict (key-value) types.
- Supports logical judgment (if else elif), loops (for while), branching (switch case), and operations.
- Comments are `#` or `//`.
- There are many built-in functions; when writing a script, refer to the documentation to find the method you need.
- Supports chained function calls; return values are passed automatically to the next function in turn.
- List and dict (key-value) types both take values by subscript.
- Supports for in and while in iteration over a list or dict.
- The http keyword performs all http-related operations.
- Chrome operation keywords: use these keywords in imperative syntax to write scripts that operate the browser.
- Every method and every command line in a script must produce feedback, and the feedback must also provide information and must be accurate and reasonable.

### Variables

Literally, a "variable" is used to store values that may change later;
Use the keyword var to declare a variable (var variable_name = value_to_assign), or assign directly to declare one (variable_name = value_to_assign);
A variable name must be a combination of upper- and lower-case English letters, digits, or underscores, must not start with a digit, and is case-sensitive.

```cbs
var a = 1
b = 1
```

Note: keywords cannot be used as variable names, such as chrome, for, continue, break, if, etc.


### Data types



#### Number type

Number types include integer and floating-point numbers.

```cbs
1
1.1
0
0.0001
999999999
```

#### String type

A string is a piece of text. It supports various encodings and can use double quotes, single quotes, or a backtick.

```cbs
str = "asdasdasd"
str = "escaped \"quote\" \\test \n\t 中文\""
str = ""
str = 'asdasdsad'
str = `asdasdsad`
```

#### Boolean type

true and false (true or false)

#### List type

The list type (list) is an ordered sequence structure; the elements in the sequence may use different data types.
It is enclosed in square brackets, elements are separated by commas, and elements can be numbers, strings, booleans, or lists.
If an element is a list, it is a multidimensional list.
Use subscripts to get list elements; traversal mostly uses loops.
The built-in function len can get the list length.

```cbs
[1,"a", true]
[[1,2,3],[1,2,3]]
len([1,2,3])
```

#### Dict type (key-value type)

A dict consists of one or more key-value pairs. It is enclosed in braces, key-value pairs are separated by commas, and keys and values are separated by colons. If multiple key-value pairs exist, they are separated by commas.
It is the same as a hash map or associative array in other programming languages.
Keys must be strings, and values can be of any type (number, string, boolean, list, dict).
Supports dot syntax or bracket syntax to access values in a dict.

```cbs
var person = { "name": "张三", "age": 25, "isStudent": false }
var config = { "timeout": 30, "retry": 3, "headers": { "User-Agent": "ChromeBot" } }

# 访问方式
person.name          #  "张三"
person["age"]        #  25
config.headers       #  { "User-Agent": "ChromeBot" }
config["timeout"]    #  30
```

### Operations

+ - * / % ++ --

### Logical judgment

Supports if, else if, else structure; the condition expression result is a boolean type.

```cbs
var score = 85
if score >= 90 {
    print("优秀")
} elif score >= 60 {
    print("及格")
} else {
    print("不及格")
}

# 支持嵌套
var a = 10
var b = 20
if a > 5 {
    if b > 15 {
        print("a>5 且 b>15")
    }
}
```

### Loops


#### for loop: iterate over a list or dict, or execute a specified number of iterations

```cbs
# 遍历列表
var list = [1, 2, 3, 4, 5]
for item in list {
    print(item)
}

# 遍历字典
var dict = { "a": 1, "b": 2, "c": 3 }
for key, value in dict {
    print(key + ": " + value)
}

# 指定次数循环
for i = 0; i < 5; i = i + 1 {
    print("第 " + i + " 次循环")
}
```

#### while loop: repeat the code block while the condition is satisfied

```cbs
var count = 0
while count < 5 {
    print("count: " + count)
    count = count + 1
}

# 无限循环（需谨慎使用）
while true {
    # 执行某些操作
    break  # 可使用 break 退出循环
}
```

#### break statement

The break statement exits the loop body.

```cbs
# 无限循环（需谨慎使用）
while true {
    # 执行某些操作
    break  # 可使用 break 退出循环
}
```


#### continue statement

The continue statement ends the current iteration and starts the next iteration.

```
# 跳过输出基数
var list = [1, 2, 3, 4, 5]
for item in list {
    if item % 2 == 0 {
        continue
    }
    print(item)
}
```


### Global directives and global constants

- @cron sets scheduled execution of the script; for syntax, see the cron core scheduling parameters overview.
```
@cron 0 0 0 * * *
```

- @conf_json sets an external JSON configuration file. After reading the JSON file, its values are stored in the global dict constant named by as, for global use in the script.  @conf_json path="" as=conf
```
@conf_json path="./_examples/case_conf.json" as=conf
```

- @conf_yaml sets an external YAML configuration file. After reading the YAML file, its values are stored in the global dict constant named by as, for global use in the script.  @conf_yaml path="" as=conf
```
@conf_yaml path="./_examples/case_conf.yaml" as=conf
```

- @conf_ini sets an external INI configuration file. After reading the INI file, its values are stored in the global dict constant named by as, for global use in the script.   @conf_ini path="" as=conf
```
@conf_ini path="./_examples/case_conf.ini" as=conf
```

- @chrome_check globally checks whether Chrome is supported. The check runs in advance, so if Chrome is not installed on the host it is detected early. Syntax: use it directly  @chrome_check
```
@chrome_check
```

- @network_check globally checks whether the network is OK. If the current host has no network, it is detected early. Syntax: the request address can be an IP or a domain name.
```
@network_check "www.baidu.com" 
@network_check "254.254.254.254"
```


### Chained calls

Supports connecting multiple function calls together; the return value of the previous function automatically becomes the argument of the next function.

```cbs
var s = "test";
var s1 = upper(s).repeat(2)
print(s1)
```



### Built-in functions

- print(arg1,arg2....) : print output in the terminal
```cbs
print("hello", " ", "word")
```

- int(arg) : type conversion; converts a numeric string to a numeric type
```
var a = "11"
var b = int(a)
print(b)
```

- str(arg) type conversion; converts to string type
```cbs
var a = 11
var b = str(a)
print(b)
```

- len(arg): gets the length of the passed type; arg is any type; returns the length
```cbs
var list = [1, 2, 3, 4, 5]
print(len(list))
```

- keys(arg)  gets the keys of a dict
```cbs
var d1 = {"one": 1, "two": 2}
print(keys(d1))
```

- values(arg)  gets the values of a dict
```cbs
var d1 = {"one": 1, "two": 2}
print(values(d1))
```

- items  gets all key-value pairs (each key-value pair is a list containing two elements)
```cbs
var d1 = {"one": 1, "two": 2}
print(items(d1))
```

- has whether an element exists in a dict or list; the first arg is the dict or list, the second is the element to find
```cbs
var d1 = {"one": 1, "two": 2}
print(has(d1, "one"))
print(has(d1, "aa"))
```

- delete deletes the specified element from a dict or list; the first arg is the dict or list, the second is the element to find
```cbs
var d2 = {"one": 1, "two": 2}
delete(d2, "one")
print(d2)
```

- type_of gets the variable type
```cbs
var d1 = {"one": 1, "two": 2}
print(type_of(d1))
```

- append(list, item) adds an element to the list
```
var a = []
a = append(a, {"a":1})
a = append(a, {"a":2})
print(a)
```

- exit() exits the program


### Built-in functions - math methods math

- abs calculates the absolute value
```cbs
abs(-1)
```

- max calculates the maximum value
```cbs
max(1,2)
```

- min calculates the minimum value
```cbs
min(1,2)
```

### Built-in functions - string methods str

-  upper converts the argument to a string and then to uppercase
```cbs
print("aa".upper())
```

- repeat repeats a string; the second argument must be an integer
```cbs
print("aa".repeat())
```

- lower converts a string to lowercase
```cbs
lower("aaaa")
```

- trim gets the first character
```cbs
trim("abc")
```

- split splits a string
```cbs
split("a/b", "/")
```

- replace replaces text in a string
```cbs
replace("hello@word", "@", " ")
```

- replaceN replaces text in a string, specifying how many replacements
```cbs
replaceN("hello@word@", "@", " ", 1)
```

- CleanWhitespace function: cleans carriage returns, newline characters, and leading/trailing spaces from a string
```cbs
CleanWhitespace("\n hello ")
```

- StrDeleteSpace function: deletes leading and trailing spaces from a string
```cbs
StrDeleteSpace("  hello ")
```

- UnicodeDec function: Unicode-encodes a string
```cbs
UnicodeDec("hello")
```

- UnescapeUnicode function: Unicode-decodes a string
```cbs
UnescapeUnicode("hello")
```

- Base64Encode function: Base64-encodes a string
```cbs
Base64Encode("hello")
```

- Base64Decode function: Base64-decodes a string
```cbs
Base64Decode("aGVsbG8=")
```

- UrlBase64Encode function: Base64-encodes a URL
```cbs
UrlBase64Encode("www.baidu.com?t=123")
```

- UrlBase64Decode function: Base64-decodes a URL
```cbs
UrlBase64Decode("d3d3LmJhaWR1LmNvbT90PTEyMw==")
```

- MD5 function: computes the MD5 of a string
```cbs
MD5("hello")
```

- MD516 function: computes the MD5 of a string and returns 16 characters
```cbs
MD516("hello")
```

- GBKToUTF8 function: converts a GBK-encoded string to UTF-8
```cbs
GBKToUTF8("hello")
```

- UTF8ToGBK function: converts a UTF-8-encoded string to GBK
```cbs
UTF8ToGBK("hello")
```

- TF8ToGB2312 function: converts UTF-8 to GB2312
```cbs
UTF8ToGB2312("hello")
```

- GB2312ToUTF8 function: converts GB2312 to UTF-8
```cbs
GB2312ToUTF8("hello")
```

- UTF8ToGB18030 function: converts UTF-8 to GB18030
```cbs
UTF8ToGB18030("hello")
```

- GB18030ToUTF8 function: converts GB18030 to UTF-8
```cbs
GB18030ToUTF8("hello")
```

- UTF8ToBIG5 function: converts UTF-8 to BIG5
```cbs
UTF8ToBIG5("hello")
```

- BIG5ToUTF8 function: converts BIG5 to UTF-8
```cbs
BIG5ToUTF8("hello")
```

- UTF8ToLatin1 function: converts UTF-8 to ISO-8859-1 (Latin1)
```cbs
UTF8ToLatin1("hello")
```

- Latin1ToUTF8 function: converts ISO-8859-1 to UTF-8
```cbs
Latin1ToUTF8("hello")
```

- Reg function: string regex; the first argument is the string, the second is the regex pattern
```cbs
Reg("<a>1</a>23<a>4</a>", `(?is:<a.*?</a>)`)
```

- RegHtml function: extracts HTML with regex; the first argument is the HTML string, the second is the tag
```cbs
RegHtmlText("<a>1</a>23<a>4</a>", "a")

全部标签: 
"a", "title", "keywords", "description", "tr", "input", "td", "p", "span", "src", "href", "h1", "h2", "h3", "h4", "h5",
"h6", "tbody", "video", "canvas", "code", "img", "ul", "li", "meta", "select", "table", "button", "tableOnly", "div",
"option",
```

- RegHtmlText function: extracts HTML with regex, matching only the text inside tags; the first argument is the HTML string, the second is the tag name
```cbs
RegHtmlText("<a>1</a>23<a>4</a>", "a")

全部标签: 
"a", "title", "keywords", "description", "tr", "input", "td", "p", "span", "src", "href", "h1", "h2", "h3", "h4", "h5",
"h6", "tbody", "video", "canvas", "code", "img", "ul", "li", "meta", "select", "table", "button", "tableOnly", "div",
"option",
```

- RegFn function: has many built-in methods for common regex-extraction scenarios; the first argument is the string, the second is the method name
```cbs
RegFn("aaa127.0.0.1aa", "RegIPv4")

全部方法名以及对应的正则: 
"RegTime":         `(?i)\d{1,2}:\d{2} ?(?:[ap]\.?m\.?)?|\d[ap]\.?m\.?`,
"RegLink":         `(?:(?:https?:\/\/)?(?:[a-z0-9.\-]+|www|[a-z0-9.\-])[.](?:[^\s()<>]+|\((?:[^\s()<>]+|(?:\([^\s()<>]+\)))*\))+(?:\((?:[^\s()<>]+|(?:\([^\s()<>]+\)))*\)|[^\s!()\[\]{};:\'".,<>?]))`,
"RegEmail":        `(?i)([A-Za-z0-9!#$%&'*+\/=?^_{|.}~-]+@(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)`,
"RegIPv4":         `(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)`,
"RegIPv6":         `(?:(?:(?:[0-9A-Fa-f]{1,4}:){7}(?:[0-9A-Fa-f]{1,4}|:))|(?:(?:[0-9A-Fa-f]{1,4}:){6}(?::[0-9A-Fa-f]{1,4}|(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(?:(?:[0-9A-Fa-f]{1,4}:){5}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,2})|:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(?:(?:[0-9A-Fa-f]{1,4}:){4}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,3})|(?:(?::[0-9A-Fa-f]{1,4})?:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){3}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,4})|(?:(?::[0-9A-Fa-f]{1,4}){0,2}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){2}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,5})|(?:(?::[0-9A-Fa-f]{1,4}){0,3}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){1}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,6})|(?:(?::[0-9A-Fa-f]{1,4}){0,4}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?::(?:(?:(?::[0-9A-Fa-f]{1,4}){1,7})|(?:(?::[0-9A-Fa-f]{1,4}){0,5}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:)))(?:%.+)?\s*`,
"RegIP":           `(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)|(?:(?:(?:[0-9A-Fa-f]{1,4}:){7}(?:[0-9A-Fa-f]{1,4}|:))|(?:(?:[0-9A-Fa-f]{1,4}:){6}(?::[0-9A-Fa-f]{1,4}|(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(?:(?:[0-9A-Fa-f]{1,4}:){5}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,2})|:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(?:(?:[0-9A-Fa-f]{1,4}:){4}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,3})|(?:(?::[0-9A-Fa-f]{1,4})?:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){3}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,4})|(?:(?::[0-9A-Fa-f]{1,4}){0,2}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){2}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,5})|(?:(?::[0-9A-Fa-f]{1,4}){0,3}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?:(?:[0-9A-Fa-f]{1,4}:){1}(?:(?:(?::[0-9A-Fa-f]{1,4}){1,6})|(?:(?::[0-9A-Fa-f]{1,4}){0,4}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(?::(?:(?:(?::[0-9A-Fa-f]{1,4}){1,7})|(?:(?::[0-9A-Fa-f]{1,4}){0,5}:(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(?:\.(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:)))(?:%.+)?\s*`,
"RegMD5Hex":       `[0-9a-fA-F]{32}`,
"RegSHA1Hex":      `[0-9a-fA-F]{40}`,
"RegSHA256Hex":    `[0-9a-fA-F]{64}`,
"RegGUID":         `[0-9a-fA-F]{8}-?[a-fA-F0-9]{4}-?[a-fA-F0-9]{4}-?[a-fA-F0-9]{4}-?[a-fA-F0-9]{12}`,
"RegMACAddress":   `(([a-fA-F0-9]{2}[:-]){5}([a-fA-F0-9]{2}))`,
"RegEmail2":       `^(((([a-zA-Z]|\\d|[!#\\$%&'\\*\\+\\-\\/=\\?\\^_`{\\|}~]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])+(\\.([a-zA-Z]|\\d|[!#\\$%&'\\*\\+\\-\\/=\\?\\^_`{\\|}~]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])+)*)|((\\x22)((((\\x20|\\x09)*(\\x0d\\x0a))?(\\x20|\\x09)+)?(([\\x01-\\x08\\x0b\\x0c\\x0e-\\x1f\\x7f]|\\x21|[\\x23-\\x5b]|[\\x5d-\\x7e]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])|(\\([\\x01-\\x09\\x0b\\x0c\\x0d-\\x7f]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}]))))*(((\\x20|\\x09)*(\\x0d\\x0a))?(\\x20|\\x09)+)?(\\x22)))@((([a-zA-Z]|\\d|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])|(([a-zA-Z]|\\d|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])([a-zA-Z]|\\d|-|\\.|_|~|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])*([a-zA-Z]|\\d|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])))\\.)+(([a-zA-Z]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])|(([a-zA-Z]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])([a-zA-Z]|\\d|-|_|~|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])*([a-zA-Z]|[\\x{00A0}-\\x{D7FF}\\x{F900}-\\x{FDCF}\\x{FDF0}-\\x{FFEF}])))\\.?$`,
"RegUUID3":        `^[0-9a-f]{8}-[0-9a-f]{4}-3[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$`,
"RegUUID4":        `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
"RegUUID5":        `^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
"RegUUID":         `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
"RegInt":          `^(?:[-+]?(?:0|[1-9][0-9]*))$`,
"RegFloat":        `^(?:[-+]?(?:[0-9]+))?(?:\\.[0-9]*)?(?:[eE][\\+\\-]?(?:[0-9]+))?$`,
"RegRGBColor":     `^rgb\\(\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*,\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*,\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*\\)$`,
"RegFullWidth":    `[^\u0020-\u007E\uFF61-\uFF9F\uFFA0-\uFFDC\uFFE8-\uFFEE0-9a-zA-Z]`,
"RegHalfWidth":    `[\u0020-\u007E\uFF61-\uFF9F\uFFA0-\uFFDC\uFFE8-\uFFEE0-9a-zA-Z]`,
"RegBase64":       `^(?:[A-Za-z0-9+\\/]{4})*(?:[A-Za-z0-9+\\/]{2}==|[A-Za-z0-9+\\/]{3}=|[A-Za-z0-9+\\/]{4})$`,
"RegLatitude":     `^[-+]?([1-8]?\\d(\\.\\d+)?|90(\\.0+)?)$`,
"RegLongitude":    `^[-+]?(180(\\.0+)?|((1[0-7]\\d)|([1-9]?\\d))(\\.\\d+)?)$`,
"RegDNSName":      `^([a-zA-Z0-9_]{1}[a-zA-Z0-9_-]{0,62}){1}(\.[a-zA-Z0-9_]{1}[a-zA-Z0-9_-]{0,62})*[\._]?$`,
"RegFullURL":      `^(?:ftp|tcp|udp|wss?|https?):\/\/[\w\.\/#=?&]+$`,
"RegURLSchema":    `((ftp|tcp|udp|wss?|https?):\/\/)`,
"RegURLUsername":  `(\S+(:\S*)?@)`,
"RegURLPath":      `((\/|\?|#)[^\s]*)`,
"RegURLPort":      `(:(\d{1,5}))`,
"RegURLIP":        `([1-9]\d?|1\d\d|2[01]\d|22[0-3])(\.(1?\d{1,2}|2[0-4]\d|25[0-5])){2}(?:\.([0-9]\d?|1\d\d|2[0-4]\d|25[0-4]))`,
"RegURLSubdomain": `((www\.)|([a-zA-Z0-9]+([-_\.]?[a-zA-Z0-9])*[a-zA-Z0-9]\.[a-zA-Z0-9]+))`,
"RegWinPath":      `^[a-zA-Z]:\\(?:[^\\/:*?"<>|\r\n]+\\)*[^\\/:*?"<>|\r\n]*$`,
"RegUnixPath":     `^(/[^/\x00]*)+/?$`,
```

- RegDel function: common deletion methods; supports deleting specified tag content from HTML; the first argument is the string, the second is the method name or tag name
```cbs
RegDel("<a>1</a>23<a>4</a>", "a")

全部标签: 
"html","number","a","title","tr","input","td","p","span","src","href","video","canvas","code","img","ul","li","meta",
"select","table","button","h1","h2","h3","h4","h5","h6","tbody",
```

- RegHas function: uses regex to determine whether some content exists; the first argument is the string, the second is the method name
```cbs
RegHas("123", "IsNumber")

全部方法名以及正则:
"IsNumber":        `^[0-9]*$`,
"IsNumber2Len":    `[0-9]{%d}`,
"IsNumber2Heard":  `^(%d)[0-9]*$`,
"IsFloat":         `^(-?\d+\.\d+)?$`,
"IsFloat2Len":     `^(-?\d+\.\d{%d})?$`,
"IsEngAll":        `^[A-Za-z]*$`,
"IsEngLen":        `^[A-Za-z]{%d}$`,
"IsEngNumber":     `^[A-Za-z0-9]*$`,
"IsLeastNumber":   `[0-9]{%d,}?`,
"IsLeastCapital":  `[A-Z]{%d,}?`,
"IsLeastLower":    `[a-z]{%d,}?`,
"IsLeastSpecial":  `[\f\t\n\r\v\123\x7F\x{10FFFF}\\\^\&\$\.\*\+\?\{\}\(\)\[\]\|\!\_\@\#\%\-\=]{%d,}?`,
"HaveNumber":      `[0-9]+`,
"HaveSpecial":     `[\f\t\n\r\v\123\x7F\x{10FFFF}\\\^\&\$\.\*\+\?\{\}\(\)\[\]\|\!\_\@\#\%\-\=]+`,
"IsEmail":         `^\w+([-+.]\w+)*@\w+([-.]\w+)*\.\w+([-.]\w+)*$`,
"IsDomain":        `[a-zA-Z0-9][-a-zA-Z0-9]{0,62}(/.[a-zA-Z0-9][-a-zA-Z0-9]{0,62})+/.?`,
"IsURL":           `//([\w-]+\.)+[\w-]+(/[\w-./?%&=]*)?$`,
"IsPhone":         `^(13[0-9]|14[5|7]|15[0|1|2|3|5|6|7|8|9]|18[0|1|2|3|5|6|7|8|9])\d{8}$`,
"IsLandline":      `^(\(?\d{3,4}-)?\d{7,8}$`,
"AccountRational": `^[a-zA-Z][a-zA-Z0-9_]{4,15}$`,
"IsXMLFile":       `^.*\.[xX][mM][lL]$`,
"IsUUID3":         `^[0-9a-f]{8}-[0-9a-f]{4}-3[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$`,
"IsUUID4":         `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
"IsUUID5":         `^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
"IsRGB":           `^rgb\\(\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*,\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*,\\s*(0|[1-9]\\d?|1\\d\\d?|2[0-4]\\d|25[0-5])\\s*\\)$`,
"IsFullWidth":     `[^\x{0020}-\x{007E}\x{FF61}-\x{FF9F}\x{FFA0}-\x{FFDC}\x{FFE8}-\x{FFEE}0-9a-zA-Z]`,
"IsHalfWidth":     `[\x{0020}-\x{007E}\x{FF61}-\x{FF9F}\x{FFA0}-\x{FFDC}\x{FFE8}-\x{FFEE}0-9a-zA-Z]`,
"IsBase64":        `^(?:[A-Za-z0-9+\\/]{4})*(?:[A-Za-z0-9+\\/]{2}==|[A-Za-z0-9+\\/]{3}=|[A-Za-z0-9+\\/]{4})$`,
"IsLatitude":      `^[-+]?([1-8]?\\d(\\.\\d+)?|90(\\.0+)?)$`,
"IsLongitude":     `^[-+]?(180(\\.0+)?|((1[0-7]\\d)|([1-9]?\\d))(\\.\\d+)?)$`,
"IsDNSName":       `^([a-zA-Z0-9_]{1}[a-zA-Z0-9_-]{0,62}){1}(\.[a-zA-Z0-9_]{1}[a-zA-Z0-9_-]{0,62})*[\._]?$`,
"IsIPv4":          `([1-9]\d?|1\d\d|2[01]\d|22[0-3])(\.(1?\d{1,2}|2[0-4]\d|25[0-5])){2}(?:\.([0-9]\d?|1\d\d|2[0-4]\d|25[0-4]))`,
"IsWindowsPath":   `^[a-zA-Z]:\\(?:[^\\/:*?"<>|\r\n]+\\)*[^\\/:*?"<>|\r\n]*$`,
"IsUnixPath":      `^(/[^/\x00]*)+/?$`,
```

### Built-in functions - time-related methods time

- now gets the timestamp of the current time
```cbs
now()
```

- sleep sleeps; unit ms
```cbs
sleep(2)
```

-  Timestamp timestamp
```cbs
Timestamp()
```

- TimestampMilli timestamp in milliseconds
```cbs
TimestampMilli()
```

- date gets the date
```cbs
date()
```

- TimestampToDate converts a timestamp to a date; one argument (timestamp)
```cbs
TimestampToDate(Timestamp())
```

- TimestampToDateAT specifies the time format; first argument (timestamp), second argument time format: YYYYMMDD YYYY-MM-DD YYYYMMDDHHmmss YYYY-MM-DD HH:mm:ss MMdd HHmmss
```cbs
TimestampToDateAT(Timestamp(), "YYYYMMDDHHmmss")
```

- BeginDayUnix gets the timestamp of 0:00 on the current day
```cbs
BeginDayUnix()
```

- EndDayUnix gets the timestamp of 24:00 on the current day
```cbs
EndDayUnix()
```

- MinuteAgo gets the timestamp of a given number of minutes ago; one argument
```cbs
MinuteAgo(4)
```

- HourAgo gets the timestamp of a given number of hours ago; one argument
```cbs
DayAgo(4)
```

- DayDiffAtUnix difference between two timestamps; both arguments are timestamps
```cbs
DayDiffAtUnix(Timestamp(), MinuteAgo(4))
```

- DayDiff date difference between two time strings, returned in days; both arguments are time strings formatted YYYY-MM-DD HH:mm:ss
```cbs
DayDiff(TimestampToDate(Timestamp()), TimestampToDate(MinuteAgo(4)))
```

- NowToEnd calculates how long remains until the end of the current day, in seconds
```cbs
NowToEnd()
```

- IsToday determines whether a timestamp is today and returns today's hour, minute, and second; one argument (timestamp)
```cbs
IsToday(Timestamp())
```

- Timestamp2Week which day of the week the passed timestamp is; one argument (timestamp)
```cbs
Timestamp2Week(Timestamp())
```

- Timestamp2WeekXinQi which weekday the passed timestamp is; one argument (timestamp)
```cbs
Timestamp2WeekXinQi(Timestamp())
```

### http keyword

http requests use imperative syntax, support all request types, can save the returned API response to a variable, and can also save it to a local file;
concurrent requests are additionally supported for stress-testing scenarios.

Parameters:

- method : request method get post put delete options head patch
- url : request URL; type must be str
- body : request body; type must be str, or a list or dict (parsed as form-data, JSON, etc. according to ctype)
- header : request header; type must be a dict or a JSON str
- ctype : request header key Content-Type; type must be str
- cookie : request cookie, the header key Cookie; type must be str (k=v;), or a list or dict (parsed as k=v;); a list is ["k1=v1", "k2=v2"...]
- timeout : sets the request timeout in milliseconds; type must be numeric
- proxy : sets the request proxy; currently only http/https proxies are supported; type must be str
- stress : stress request, the number of concurrent requests to set; type must be numeric
- save : specifies where to store the response content; type must be str, a local file path
- to : stores the request response in the specified variable - if the variable is not declared, it is declared automatically here
- save : stores the request response in the specified file

The following are relevant examples

```cbs
// 简单的get请求
http get url="www.baidu.com"

// 简单的post请求
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body="{\"id\": \"2b65775d-d68b-485a-af17-99f13ceb167a\"}"

// 请求参数变量
var b1 = {
    "id": "2b65775d-d68b-485a-af17-99f13ceb167a"
}
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body=b1

// 请求参数变量未List
var b2 = ["aaaa", "bbbb"]
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body=b2

// 带请求头
var h1="{\"id\":1}"
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" header=h1

// 请求头参数
var h2= {
    "id":1
}
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" header=h2

// 带很多参数的请求
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body="{\"id\": \"2b65775d-d68b-485a-af17-99f13ceb167a\"}" header="{\"id\":1}" ctype="application/json" cookie="language=zh-CN" timeout=5 proxy="127.0.0.1:9080"

// 将请求接口存储到变量
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body="{\"id\": \"2b65775d-d68b-485a-af17-99f13ceb167a\"}" to=rse

// 将请求参数存储到本地文件
http post url="https://api.ecosmos.cc/webapi/industrial/company2/share" body="{\"id\": \"2b65775d-d68b-485a-af17-99f13ceb167a\"}" save="D:\share.txt"

// 下载图片
http get url="https://resource.ecosmos.vip/AD/ad_h5.png?t=1772181855" save="D:\ad_h5.png"
```

### Chrome keyword

Browser automation commands in imperative syntax; the environment is isolated and does not affect the Chrome currently used by the user. Note: one ChromeBot process corresponds to one Chrome child process, and one command line supports only one operation.
To run multiple ChromeBot processes executing scripts concurrently, add the new parameter at startup for isolation. Pop-up window interaction is supported.

Parameters:

- init : initializes and opens the browser; if it is already open, a later init statement is ignored
- close : closes the browser
- size : sets the browser window size, used together with init; value: width*height (900*600) `<value type is string>`
- proxy : sets the browser proxy, used together with init `<value type is string>`
- userpath : sets the browser's local isolation directory, used together with init; corresponds to the browser's --user-data-dir; isolation is recommended `<value type is string>`
- new : sets the browser to create a new isolated environment, used together with init; when both it and userPath are present, userPath takes precedence
- tab : tab; values: get: get; set: specifies which tab to switch to the specified tab; new: create a new tab; 1`<number>`: the first tab; select: return the currently selected tab; note: if no tab is selected, subsequent operations use the current browser tab for operations `<value type is the specified string>`
- req :  request URL; value is a URL `<value type is string>`
- click : click operation; value is xpath `<value type is string>`
- xpath : the currently selected xpath; used when inputting
- input : input operation; input content `<value type is string>`
- check : check operation; checks whether the specified xpath exists on the page `<value type is string>`
- wait : by default it waits for the page to finish loading; this parameter sets the wait time for the given operation `<value type is number>`
- pause : by default it waits for the page to finish loading; this parameter sets the wait time for the given operation `<value type is number>`
- scroll : scroll operation; scrolls the page; positive scrolls down, negative scrolls up `<value type is number>` Note: this scrolling is limited to scrolling the root node; for precise scrolling in nested containers, use scrollxpath
- scrollpixel : scroll by pixel; scrolls to the specified coordinates; value is (x,y), e.g. (2000, 500); Note: this scrolling is limited to scrolling the root node; for precise scrolling in nested containers, use scrollxpath
- scrollxpath : scroll operation; scrolls to the specified xpath `<value type is string>`
- screenshot : screenshot operation; browser screenshot; value is the save location `<value type is string>`
- to : stores the HTML of the page for the current operation in the specified variable - if the variable is not declared, it is declared automatically here `<value type is string>`
- save : stores the HTML of the page for the current operation in the specified file `<value type is string>`
- info : gets Chrome information
- as : assigns the result of the instruction to a variable

The following are relevant examples
```cbs
// 例子1 ：简单访问百度进行查询最后截图保存操作
chrome init  // 打开浏览器
chrome req="www.baidu.com" // 访问 百度
chrome xpath=NowTabGetInputFirstXpath() input="ChromeBot" // 获取当前页面能输入的第一个输入框的xpath
chrome click=NowTabMatchDemoContentOP("百度一下") // 获取当前页面内容为“百度一下”可交互的xpath
chrome screenshot="D:\baidu5.png"  // 截图保存到本地
chrome close  // 关闭浏览器

// 例子2 ： 央视新闻网，获取每个分类标签下的新闻列表打印新闻的标题出来
// https://news.cctv.com/
chrome init  // 打开浏览器
chrome req="https://news.cctv.com/"
var label = ["新闻","国内","国际","经济","社会","法治","图片","文娱","科技","生活","军事","快看"]
for item in label {
    print("寻找 --> ", item)
    var xpath = NowTabMatchDemoContentOP(item)
    chrome click=xpath // 点击
    var newsList = NowTabGetPointIDHTML("ul", "newslist")
    var title = RegHtml(newsList, "h3")
    for titleItem in  title {
        print("新闻title : ", titleItem)
    }
    chrome pause=2
}
chrome close

// 例子3 ： 抖音交互下滑视频
// https://www.douyin.com/?recommend=1
chrome init
chrome req="https://www.douyin.com/?recommend=1 "
sleep(2000)

// 1. 关闭登录
chrome click=`//*[@id="douyin_login_comp_flat_panel"]/div/div[1]/div[2]`
sleep(1000)

// 2. 点击推荐  NowTabMatchDemoContentOP("推荐")
chrome click=NowTabMatchDemoContentOP("推荐")
sleep(1000)

// 3. 看5秒点击下一个
chrome click=`//*[@id="douyin-right-container"]/div[3]/div[1]/div/div/div[2]`
sleep(5000)

// 4. 截图，然后结束
chrome screenshot="D:\\douyin_1.png"
chrome close


// 例子4 ： 交互豆包问豆包问题
// https://www.doubao.com/chat/
chrome init
chrome req="https://www.doubao.com/chat/"
sleep(2000) // 加载完页面等两秒
chrome xpath=`//textarea[@data-testid='chat_input_input']` input="你好豆包，介绍一下你自己"
chrome click=`//*[@id='flow-end-msg-send']`
// 等待回复，检查是否回复完，最多44检查
var isWait = 0
for var wait= 0; wait < 45; wait++ {
    if isWait > 1 {
        print("已经回复完") // 回复完了截图
        chrome screenshot="D:\doubao_1.png"
        break
    }
    chrome check=`//div[contains(@class, 'send-btn-wrapper') and (contains(@class, '!hidden'))]` as=has
    if has == false {
        isWait++
    }
}
if isWait==0 {
    print("回复太慢，还在回复吗?请检查")
}
chrome close
```

### Related methods for Chrome automation scenarios

- ShowDemoTree displays the current demo tree
```
ShowDemoTree()
```

- MatchDemoContent gets the xpath matching tag content
```
MatchDemoContent(html, "首页")
```

- MatchDemoContentOP gets the xpath matching tag content, usable for operations
```
MatchDemoContentOP(html, "首页")
```

- NowTabMatchDemoContentOP gets the xpath matching tag content on the currently operated page, usable for operations
```
NowTabMatchDemoContentOP("首页")
```

- NowTabGetInputFirstXpath gets the xpath of the input-capable tag on the currently operated page, and returns the first match
```
NowTabGetInputFirstXpath()
```

- NowTabGetPointHTML gets the HTML at the specified location, located by tag, tag attribute, and attribute value
```
NowTabGetPointHTML(label, attr, val) // label:标签  attr:标签属性  val:属性值
```

- NowTabGetPointIDHTML gets the HTML at the specified location, located by tag, the tag attribute id, and attribute value
```
NowTabGetPointIDHTML(label, val) // label:标签 id的val:属性值
```

- NowTabGetPointClassHTML gets the HTML at the specified location, located by tag, the tag attribute class, and attribute value
```
NowTabGetPointClassHTML(label, val) // label:标签 class的val:属性值
```

- HTMLGetPoint(html, label, attr, val)  gets the HTML at the specified location, located by tag, tag attribute, and attribute value

- HTMLGetPointID(html, label, val) gets the HTML at the specified location, located by tag, the tag attribute id, and attribute value

- HTMLGetPointClass(html, label, val) gets the HTML at the specified location, located by tag, the tag attribute class, and attribute value

- HtmlToTableSaveExcel(html, path, optional parameter sheetName) extracts table data from HTML and saves it as Excel

### host system method keyword

host system method keyword, mainly used for writing system scripts, such as file management, system information queries, and other system-related methods, just like a system bat file script;
Note that one command executes only one parameter.

Parameters:

info : gets system information
name : gets the system name
ip : gets the system IP
to : stores the value returned by the current operation in the specified variable - if the variable is not declared, it is declared automatically here `<value type is string>`
disk : todo system disk information
ls : lists files or directories
file : operates on system files
  - s=`<search word>` root=`<path>` : searches files or directories
  - c=`<path>` : creates a file or directory
  - d=`<path>` : deletes a file or directory
  - m=`<path>` goto=`<path>` : moves a file or directory
  - cp=`<path>` goto=`<path>` : copies a file or directory
  - r=`<path>` to=`<arg>` : reads a file
  - renm=`<path>` goto=`<path>` : renames a file or directory; if the path differs, it is moved
  - info=`<path>` : file or directory information
  - w=`<path>` from=`<arg>` : writes file content to a file
  - a=`<path>` from=`<arg>` : appends file content to a file

ping : ping command
port : views open ports on the local machine
zip src=`<path>` dst=`<path>`  : zip compression
unzip src=`<path>` dst=`<path>` : unzip decompression

```
host info
```

### Website-related methods

- WebSiteScanBadLink(domain, depth) website dead-link check; depth is the depth of site traversal
```
WebSiteScanBadLink("www.baidu.com", 1)
```    

- WebCertificateInfo(domain) website certificate information
```
WebCertificateInfo("www.baidu.com")
```

- WebScanUrl(domain, depth) NewHostScanUrl creates a site scan
```
WebScanUrl("www.baidu.com", 1)
```

- WebScanExtLinks(domain, depth) creates site link collection; only get requests are supported
```
- WebScanExtLinks("www.baidu.com", 1) 
```

- WebPageSpeedCheck(domain, depth) creates speed tests for all URLs on the site; only get requests are supported
```
WebPageSpeedCheck("www.baidu.com", 1)
```


### Network-related methods

- NsLookUp(host) DNS lookup method
```
NsLookUp("www.baidu.com")
```

- Whois(host) Whois lookup method
```
Whois("www.baidu.com")
```

- SearchPort(ip) port scanning method
```
SearchPort("192.168.1.1")
```

### Json-related methods
- jsonDict(str) converts a JSON string to a dict
```
jsonDict("{'name':'zhangsan'}")
```

- json(arg) converts a dict to a JSON string
```
json([1,2,3,4])
```

- jsonFind(str, find) searches a JSON string; find is the query node, e.g. {a:[{b:1},{b:2}]}  find=/a/[0]  =>  {b:1}  find=a/[0]/b  =>  1
```
jsonFind("{'a':[{'b':1},{'b':2}]}", "a/[0]/b")
```  

- jsonIS(str) determines whether it is a JSON string
```
jsonIS("{'name':'zhangsan'}")
```

- jsonSave(arg, path) saves a variable to a local file, with JSON content (formatted output)
```
jsonSave([1,2,3,4], "D:\\json.txt")
```


### Excel-related methods
- ExcelSave(path, arg, optional parameter sheetName) saves a variable to Excel

- ExcelReadList(path, optional parameter sheetName) reads Excel and returns a two-dimensional list

- ExcelReadDict(path, optional parameter sheetName) reads Excel and returns a dict

- ExcelShow(path, optional parameter sheetName) displays Excel

- ExcelInfo(path) gets Excel information

- ExcelSheetInfo(path, sheetName) gets sheet information of Excel

- ExcelSheet(path) gets sheet information of Excel

- ExcelGetByCell(path, cell, optional parameter sheetName) gets Excel data by position label; cell label A1 B1 C1 ...

- ExcelGetByPos(path, row, col, optional parameter sheetName) gets Excel data by position

- ExcelSetByCell(path, cell, value, optional parameter sheetName) sets Excel data by position label; cell label A1 B1 C1 ...

- ExcelSetByPos(path, row, col, value, optional parameter sheetName) sets Excel data by position

- ExcelClearByCell(path, cell, optional parameter sheetName) clears Excel data by position label; cell label A1 B1 C1 ...

- ExcelClearByPos(path, row, col, optional parameter sheetName) clears Excel data by position

- ExcelReadRow(path, row, optional parameter sheetName)  reads the specified row data

- ExcelWriteRow(path, row, list, optional parameter sheetName)  writes the specified row data

- ExcelDeleteRow(path, row, optional parameter sheetName)  deletes the specified row data

- ExcelReadCol(path, col, optional parameter sheetName)  reads the specified column data

- ExcelWriteCol(path, col, list, optional parameter sheetName)  writes the specified column data

- ExcelDeleteCol(path, col, optional parameter sheetName)  deletes the specified column data

- ExcelReadCell(path, cell, optional parameter sheetName)  reads the column; cell label A B C ...

- ExcelWriteCell(path, cell, list, optional parameter sheetName)  writes the column; cell label A B C ...

- ExcelDeleteCell(path, cell, optional parameter sheetName)  deletes the specified column data; cell label A B C ...

- ExcelImg(path, cell, imgPath, optional parameter sheetName)   inserts an image; cell label A1 B1 C1 ...

- ExcelCellStyle(path, cell, style, optional parameter sheetName) sets the cell style; cell label A1 B1 C1 ...
```
style {
  	fontBold: 是否加粗
 	fontColor: 字体颜色（十六进制，如"FF0000"）
 	bgColor: 背景颜色（十六进制，如"E0E0E0"）
 	alignCenter: 是否居中
}

// 修改单元格样式
ExcelCellStyle("D:\\test4.xlsx", "A1", {"fontBold":true, "fontColor":"FF1234", "bgColor":"E0E0E0", "alignCenter":true})

```

- ExcelMergeCells(path, startCell, endCell, optional parameter sheetName) merges cells; cell label A1 B1 C1 ...

- ExcelSetFormula(path, cell, formula, optional parameter sheetName) sets a formula for the cell; label A1 B1 C1 ...; formula e.g. "SUM(A1:A3)"

- ExcelToJson(path, rowHead, optional parameter sheetName) rowHead: which row is used as key; if 0, the key defaults to label A1 B1 C1 ...

- ExcelFromJson(path, json, optional parameter sheetName) json: JSON string data

### todo....
