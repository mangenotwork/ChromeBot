# ChromeBot

[简体中文](README.md) | **English**

ChromeBot is a Google Chrome automation platform. It drives Chrome through instructions or scripts (`ChromeBot Script`, `.cbs`) via the Chrome DevTools Protocol (CDP). It also supports HTTP requests (curl-like), system-level script interaction, and common automation scenarios such as automated testing, API testing, crawling, system scripts, and custom simulated-operation bots.

- The original idea

![The original idea](_doc/ef1b8cdd-e942-482c-9b0c-fd2d01a468c4.jpg "The original idea")

- The final goal

![The final goal](_doc/a63349d6-7d19-4049-adfe-d32eb5f25665.jpg "The final goal")

## Requirements and usage
- OS: Windows only for now.
- Browser: Chrome only; Chrome must be installed on the machine.
- `chromeBot.exe` is portable and needs no installation:
    1. Run `chromeBot.exe` to enter REPL mode.
    2. Run `chromeBot.exe script.cbs` to execute a `.cbs` script.

# ChromeBot Script v0.1

ChromeBot Script is a DSL based on ATS. It is the scripting language used by ChromeBot to perform Chrome automation tasks. Script files use the `.cbs` extension.

Documentation index: [`_doc/README.md`](_doc/README.md) (Chinese default, with English links)

Documentation:

- 简体中文: [ChromeBot Script v0.1 (Chinese)](_doc/DSL_v0.1.md)
- English: [ChromeBot Script v0.1 (English)](_doc/DSL_v0.1_en.md)

## Run

```bat
chromeBot.exe case.cbs
```

Examples:

- [Visit Baidu and search](_examples/case_chrome_2.cbs)
- [Visit Eastmoney, open the official site, click rankings and save the ranking list locally](_examples/eastmoney_1.cbs)
- [Collect Xinhua "Focus" news, open each article and save screenshots](_examples/xinhuanet_1.cbs)
- [Collect CCTV news lists per category tab and print the headlines](_examples/newscctv_1.cbs)
- [Collect all university information from Sunshine College Entrance Examination](_examples/gaokaochsi_1.cbs)
- [Chat with Doubao](_examples/doubao_1.cbs)
- [Generate random mobile numbers on a website and collect them](_examples/zzttop_1.cbs)
- [Collect Toutiao today's headlines, visit them and save screenshots](_examples/toutiao_1.cbs)
- [Interact with Douyin and swipe videos](_examples/douyin_1.cbs)
- [Periodically monitor website certificate expiry](_examples/check_domain_ssl.cbs)
- [Periodically check a website for dead links](_examples/check_domain_badlink.cbs)
- [Periodically scan ports](_examples/search_port.cbs)
- [Periodically interact with a website through Chrome](_examples/case_cron.cbs)
- [Collect Eastmoney ranking data into an Excel file](_examples/eastmoney_2.cbs)
- [Collect Sunshine College Entrance Examination school data into an Excel file](_examples/gaokaochsi_2.cbs)
- [Collect China Sports Lottery Super Lotto historical draw data into an Excel file](_examples/lottery_1.cbs)
- [Collect the Douban movie chart into an Excel file](_examples/douban_1.cbs)
- todo...

Example:

```cbs
// baidu.cbs — Example 1: visit Baidu, search, and save a screenshot

// Launch the browser and visit Baidu
chrome init
chrome req="www.baidu.com"

// Get the XPath of the first input field on the current page and type "ChromeBot"
var a = NowTabGetInputFirstXpath()
print("XPath of the first input field on the current page:", a)
chrome xpath=a input="ChromeBot"

// Get the XPath of the clickable element whose content is "百度一下" (Baidu Search) and click it
var b = NowTabMatchDemoContentOP("百度一下")
print("XPath of the clickable element whose content is '百度一下':", b)
chrome click=b

// Save a screenshot locally and close the browser
chrome screenshot="D:\baidu4.png"
chrome close
```

# Running ChromeBot directly enters the REPL

## Run

```bat
chromeBot.exe
```

```
_________
|       |
|  o o  |
|   c   |\
|_______| \_chrome

Welcome to ChromeBot v0.0.1
https://github.com/mangenotwork/ChromeBot
Type code and press Enter to execute. Press Ctrl+Z (Windows) to exit.
Use the 'exit' or 'quit' command to quit.
===================================================================
>>> a
a
>>> BayBay.
```

> Note: the CLI banner, help and prompts are currently Chinese by default.
> The block above shows the translated text; the actual terminal output is Chinese.

`-h`

```
ChromeBot v0.0.1 ( https://github.com/mangenotwork/ChromeBot )

Introduction:
  Google Chrome automation platform. Drives Chrome through instructions or scripts (ChromeBot Script).

Usage:
  chromebot [options] [file]

Options:
  -h    Show ChromeBot help
  -v    Show ChromeBot version

Examples:
  chromebot          # Start the interactive REPL
  chromebot test.cbs # Execute the script test.cbs
  chromebot -v       # Show version
  chromebot -h       # Show help
```

`-v`

```
v0.0.1
```
