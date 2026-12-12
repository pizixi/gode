package app

import (
	"strings"
	"testing"

	"gode/internal/workspace"
)

func TestFileEncodingAutoDetect(test *testing.T) {
	for _, sample := range []struct {
		name, raw, text, encoding, bom string
	}{
		{"空文件", "", "", utf8Encoding, ""},
		{"纯英文", "hello\n", "hello\n", utf8Encoding, ""},
		{"优先使用合法的 UTF-8", "中文", "中文", utf8Encoding, ""},
		{"UTF-8 标记", utf8Mark + "中文", "中文", utf8Encoding, utf8Mark},
		{"小端标记", "\xff\xfe\x2d\x4e\x87\x65", "中文", utf16LE, "\xff\xfe"},
		{"大端标记", "\xfe\xff\x4e\x2d\x65\x87", "中文", utf16BE, "\xfe\xff"},
		{"无标记小端", "A\x00B\x00", "AB", utf16LE, ""},
		{"无标记大端", "\x00A\x00B", "AB", utf16BE, ""},
		{"无标记中英混排", "A\x00\x2d\x4e\x87\x65\r\x00\n\x00", "A中文\r\n", utf16LE, ""},
		{"简体中文短文本", "\xd6\xd0\xce\xc4", "中文", gb18030, ""},
		{"含单字节欧元符号的 GBK", "\xd6\xd0\xce\xc4 \x80", "中文 €", gbk, ""},
	} {
		test.Run(sample.name, func(test *testing.T) {
			text, format, err := decodeFileText(sample.raw, "")
			if err != nil || text != sample.text || format.name != sample.encoding || format.bom != sample.bom {
				test.Fatalf("自动识别结果：%q，%+v，%v", text, format, err)
			}
			if written, err := format.encode(text); err != nil || written != sample.raw {
				test.Fatalf("重新编码未保留原始字节：%x，%v", written, err)
			}
		})
	}
}

func TestFileEncodingLegacyCandidates(test *testing.T) {
	for _, sample := range []struct{ encoding, text string }{
		{big5, "這是一份繁體中文的文件，請確認所有的文字都能正常顯示。"},
		{shiftJIS, "これは日本語で書かれたテキストです。正しく表示されますか。"},
		{eucJP, "これは日本語で書かれたテキストです。正しく表示されますか。"},
		{eucKR, "이 문서는 한국어로 작성된 문서입니다. 글자가 올바르게 표시되는지 확인합니다."},
		{windows1252, "The café serves coffee and crème brûlée every day.\r\n"},
	} {
		test.Run(sample.encoding, func(test *testing.T) {
			raw, err := fileEncoding{name: sample.encoding}.encode(sample.text)
			if err != nil {
				test.Fatal(err)
			}
			text, format, err := decodeFileText(raw, "")
			if err != nil || format.name != sample.encoding || text != sample.text {
				test.Fatalf("自动识别结果：%s，%q，%v", format.label(), text, err)
			}
		})
	}
}

func TestFileEncodingRejectsInvalidOrBinary(test *testing.T) {
	for _, raw := range []string{
		"\xff", "\xe9", "\x01\x02\xd6\xd0", "BIN\x00NOT\x00TEXT", "A\x00B\x00C", "\x00\x01\x00\x02",
		"A\x00\x00B", "A\x00B\x00\x00\x00", "\xff\xfe\x00\xd8", utf8Mark + "\xd6\xd0\xce\xc4",
	} {
		if _, _, err := decodeFileText(raw, ""); err == nil {
			test.Errorf("不能自动打开损坏或二进制内容：%x", raw)
		}
	}
	if _, _, err := decodeFileText("\xd6\xd0\xce\xc4", utf8Encoding); err == nil {
		test.Fatal("手动选择 UTF-8 后不能回退到自动识别")
	}
	if text, _, err := decodeFileText("\xe9", windows1252); err != nil || text != "é" {
		test.Fatal("证据不足的短文本仍应允许手动指定编码")
	}
}

func TestFileEncodingValidatesBeyondSample(test *testing.T) {
	prefix := strings.Repeat("a", encodingSample)
	raw, err := fileEncoding{name: gb18030}.encode(prefix + "中文😀")
	if err != nil {
		test.Fatal(err)
	}
	if text, format, err := decodeFileText(raw, ""); err != nil || text != prefix+"中文😀" || format.name != gb18030 {
		test.Fatal("取样范围外的四字节字符也应正确解码")
	}
	if _, _, err := decodeFileText(raw[:len(raw)-1], ""); err == nil {
		test.Fatal("取样成功不能掩盖不完整的文件尾部")
	}
}

func TestFileEncodingOpenReopenAndSave(test *testing.T) {
	const filename = "legacy.txt"
	app := New(Options{})
	fs := workspace.NewMem("项目", map[string]string{filename: "\xd6\xd0\xce\xc4\r\n"})
	app.ide.useFS(fs, nil, nil)
	tab := app.openPickedFile(filename, true)
	if tab.buf == nil || tab.buf.String() != "中文\n" || tab.encoding.name != gb18030 || tab.encodingIssue || tab.dirty() {
		test.Fatal("打开时应直接显示正文且没有未保存修改")
	}
	app.readFileEncoding(tab, utf8Encoding)
	if tab.buf.String() != "中文\n" || tab.encoding.name != gb18030 {
		test.Fatal("按错误编码重开不应覆盖原文")
	}
	app.readFileEncoding(tab, gbk)
	if tab.encoding.name != gbk {
		test.Fatal("应保留用户手动选择的编码")
	}
	app.readFileEncoding(tab, "")
	if tab.encoding.name != gb18030 || tab.eolNow() != eolCRLF {
		test.Fatal("重新自动检测应恢复识别到的编码与行尾")
	}
	tab.buf.Set("中文!\n")
	if err := app.ide.saveTab(tab); err != nil {
		test.Fatal(err)
	}
	if raw, err := fs.Read(filename); err != nil || raw != "\xd6\xd0\xce\xc4!\r\n" || tab.dirty() {
		test.Fatalf("保存没有沿用磁盘编码和行尾：%x，%v", raw, err)
	}
}
