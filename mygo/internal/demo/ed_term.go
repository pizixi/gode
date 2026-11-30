package demo

import (
	"fmt"
	"strings"
)

// TermLine / TermSeg 描述演示终端的一行(由 app 包转成 termLine)。
type TermLine struct {
	Segs []TermSeg
}
type TermSeg struct {
	Text string
	Kind byte // 0 默认 / p 成功 / e 错误 / d 暗 / b 粗 / u 下划线 / s 删除线 / r 反色 / a、c、v、l、j 彩色提示符
}

const TermPreviewError = "终端启动失败: 找不到 Shell，请在终端设置里指定可执行文件（演示）"
const TermGridTitle = "✳ Claude Code"
const TermSingleTabTitle = "✳ Claude Code · router-demo · 校对窄窗口的终端标题与操作按钮"

func TermReflowOutput() string {
	var output strings.Builder
	output.WriteString("\x1b[32m›\x1b[0m router-demo · 构建输出\r\n")
	for index := 1; index <= 24; index++ {
		fmt.Fprintf(&output, "%02d  \x1b[32m[完成]\x1b[0m 读取路由规则 · 中文 👩‍💻 é · src/handlers/router/normalize_and_validate_path.rs · \x1b[4m已保留行尾\x1b[0m\r\n", index)
	}
	output.WriteString("\x1b[32m›\x1b[0m 所有规则已校验 ")
	return output.String()
}

func TermGridLines() []TermLine {
	lines := make([]TermLine, 0, 48)
	for row := 1; row <= 36; row++ {
		lines = append(lines, TermLine{Segs: []TermSeg{{Text: fmt.Sprintf("%02d  构建输出 · router-demo", row)}}})
	}
	return append(lines, []TermLine{
		{Segs: []TermSeg{{Text: `PS C:\项目\demo> `, Kind: 'b'}, {Text: "运行示例（演示）"}}},
		{Segs: []TermSeg{{Text: "┌────────────────┐"}}},
		{Segs: []TermSeg{{Text: "│ "}, {Text: "中文", Kind: 'a'}, {Text: " 👩‍💻 ABC é  ", Kind: 'p'}, {Text: "│"}}},
		{Segs: []TermSeg{{Text: "└────────────────┘"}}},
		{Segs: []TermSeg{{Text: "下划线 中 👩‍💻 ", Kind: 'u'}, {Text: "  "}, {Text: "删除线 ABC", Kind: 's'}, {Text: "  "}, {Text: " 反色状态 ", Kind: 'r'}}},
		{Segs: []TermSeg{{Text: "╭────╮  ╒══╕  ▁▂▃▄▅▆▇█"}}},
		{Segs: []TermSeg{{Text: "╰────╯  ╘══╛  ▗▚▞▙▛▜▟"}}},
		{Segs: []TermSeg{{Text: "\ue0b6", Kind: 'c'}, {Text: " main ", Kind: 'a'}, {Text: "\ue0b4", Kind: 'c'}}},
		{Segs: []TermSeg{{Text: "\ue0b6", Kind: 'l'}, {Text: "\U000f035b 模型 Alpha", Kind: 'v'}, {Text: "\ue0b0", Kind: 'j'}, {Text: " main ", Kind: 'a'}, {Text: "\ue0b4", Kind: 'c'}}},
		{Segs: []TermSeg{{Text: "\ue0b6", Kind: 'c'}, {Text: "\U000f04c5 --  \U000f0150 11-30 15:15 ", Kind: 'a'}, {Text: "\ue0b4", Kind: 'c'}}},
		{Segs: []TermSeg{{Text: "进度 ████████░░░░ 67%", Kind: 'p'}}},
		{Segs: []TermSeg{{Text: `PS C:\项目\demo> `, Kind: 'b'}}},
	}...)
}

// TermDemoLines 演示模式底部终端的预设输出(非真 shell)。
func TermDemoLines() []TermLine {
	prompt := func(cmd string) TermLine {
		return TermLine{Segs: []TermSeg{{"➜ ", 'p'}, {"router-demo ", 'b'}, {"git:(", 'd'}, {"main", 'e'}, {") ", 'd'}, {cmd, 0}}}
	}
	var lines []TermLine
	lines = append(lines,
		prompt("cargo test router"),
		TermLine{Segs: []TermSeg{{"    Finished", 'd'}, {" test profile in 1.92s", 0}}},
		TermLine{Segs: []TermSeg{{"test matches_ignoring_case ... ", 0}, {"ok", 'p'}}},
		TermLine{Segs: []TermSeg{{"test matches_trailing_slash ... ", 0}, {"ok", 'p'}}},
		TermLine{Segs: []TermSeg{{"test result: ", 0}, {"ok", 'p'}, {". 12 passed; 0 failed", 0}}},
	)
	if !sandboxExtras { // 默认只留设计稿里的一次测试输出 + 光标行;颜色 / 宽字符 / 长输出压力数据随压力开关
		last := prompt("")
		last.Segs[len(last.Segs)-1].Text = ""
		return append(lines, last)
	}
	lines = append(lines, prompt("echo $'ANSI 颜色演示'"))
	lines = append(lines, TermLine{Segs: []TermSeg{{"ANSI 绿", 'p'}, {" ", 0}, {"黄", 'd'}}})
	lines = append(lines, TermLine{Segs: []TermSeg{{"进度 ", 'd'}, {"[", 0}, {"████████░░░░░░░░", 'p'}, {"] 52%", 0}}})
	lines = append(lines, TermLine{Segs: []TermSeg{{"超链接(演示数据;静态面板不支持点击): ", 'd'}, {"https://example.com", 'p'}}})
	lines = append(lines, TermLine{Segs: []TermSeg{{"路径链接: ", 'd'}, {"src/router.rs:16:10", 'p'}}})
	lines = append(lines, TermLine{Segs: []TermSeg{{"中文宽字符: ", 0}, {"汉字ＡＢ", 'b'}, {" 全角", 'd'}}})
	lines = append(lines, TermLine{Segs: []TermSeg{{"[清屏后]", 'd'}, {" 上一屏输出已滚出回看区(静态演示无法真 ESC[2J)", 0}}})
	lines = append(lines, prompt("yes | head -n 50000"))
	for i := 0; i < 80; i++ {
		lines = append(lines, TermLine{Segs: []TermSeg{{fmt.Sprintf("normalize output line %d", i+1), 0}}})
	}
	lines = append(lines, TermLine{Segs: []TermSeg{{"… 共 50000 行(演示静态终端仅渲染前 80 行)", 'd'}}})
	last := prompt("")
	last.Segs[len(last.Segs)-1].Text = ""
	lines = append(lines, last)
	return lines
}

// CmdView 是「在终端面板查看」的只读命令标签。
type CmdView struct {
	ID, Title, Output string
	Exit              *int
}

// CmdViews 额外只读命令标签(退出码、长输出、失败命令)。
func CmdViews() []CmdView {
	if !sandboxExtras { // 默认不额外开命令标签(设计稿只有 zsh + 工具卡里查看的那一个)
		return nil
	}
	fail := 101
	ok := 0
	long := strings.Builder{}
	long.WriteString("npm run build\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&long, "chunk %d normalize\n", i)
	}
	long.WriteString("Done.\n")
	return []CmdView{
		{
			ID: "cmd:normalize-scan", Title: "rg normalize samples/",
			Output: "samples/langs/go_demo.go:6:func Normalize\nsamples/langs/main.ts:4:export function normalizePath\n… (演示)",
			Exit:   &ok,
		},
		{
			ID: "cmd:long-build", Title: "npm run build",
			Output: long.String(),
			Exit:   &ok,
		},
		{
			ID: "cmd:flaky-test", Title: "cargo test edge::syntax",
			Output: "error: could not compile `router-demo`\n\nerror: expected `)`, found `{`",
			Exit:   &fail,
		},
	}
}
