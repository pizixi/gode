package app

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/olaure/chardet"
	"gode/internal/diag"
)

const (
	zeroByteSample        = 512
	encodingSample        = 64 << 10
	minEncodingConfidence = 0.7
)

func bomEncoding(raw string) string {
	for _, option := range fileEncodings {
		if option.mark != "" && strings.HasPrefix(raw, option.mark) {
			return option.name
		}
	}
	return ""
}

func decodeFileText(raw, name string) (string, fileEncoding, error) {
	if name == "" {
		name = bomEncoding(raw)
	}
	if name != "" {
		return decodeAs(raw, name)
	}
	if strings.IndexByte(raw, 0) >= 0 {
		if name := guessUTF16(raw); name != "" {
			return decodeAs(raw, name)
		}
		return "", fileEncoding{}, errNotText
	}
	if utf8.ValidString(raw) {
		return raw, fileEncoding{name: utf8Encoding}, nil
	}
	return decodeLegacyText(raw)
}

func guessUTF16(raw string) string {
	if len(raw)%2 != 0 {
		return ""
	}
	sample := raw[:min(len(raw), zeroByteSample)]
	var zeros [2]int
	lineBreak := false
	for index := 0; index < len(sample); index++ {
		if sample[index] != 0 {
			continue
		}
		paired := sample[index^1]
		if binaryControl(paired) {
			return ""
		}
		zeros[index%2]++
		lineBreak = lineBreak || paired == '\n' || paired == '\r'
	}
	count := max(zeros[0], zeros[1])
	if min(zeros[0], zeros[1]) != 0 || count < 2 || count*4 < len(sample) && !lineBreak {
		return ""
	}
	if zeros[0] > 0 {
		return utf16BE
	}
	return utf16LE
}

func binaryControl(value byte) bool {
	return value == 0x7f || value < ' ' && value != '\t' && value != '\n' && value != '\r' && value != '\f'
}

func decodeLegacyText(raw string) (string, fileEncoding, error) {
	if len(raw) < 2 {
		return "", fileEncoding{}, errNotText
	}
	defer diag.SpanSlow("ide", "检测文本编码", 50*time.Millisecond)()
	sample := raw[:min(len(raw), encodingSample)]
	letters, highBytes := 0, 0
	for index := 0; index < len(sample); index++ {
		value := sample[index]
		switch {
		case binaryControl(value):
			return "", fileEncoding{}, errNotText
		case value >= utf8.RuneSelf:
			highBytes++
		case value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z':
			letters++
		}
	}
	var candidate string
	if guess := chardet.Detect([]byte(sample)); guess != nil && guess.Confidence >= minEncodingConfidence {
		switch guess.Encoding {
		case big5, eucJP, eucKR:
			candidate = guess.Encoding
		case "SHIFT_JIS", "MS932":
			candidate = shiftJIS
		case "ISO-8859-1", windows1252:
			if letters >= 3 && letters > highBytes {
				candidate = windows1252
			}
		}
	}
	if candidate != "" && candidate != windows1252 {
		if text, format, err := decodeAs(raw, candidate); err == nil {
			return text, format, nil
		}
	}
	text, format, err := decodeAs(raw, gb18030)
	if err != nil && strings.IndexByte(raw, 0x80) >= 0 {
		text, format, err = decodeAs(raw, gbk)
	}
	if err != nil && candidate == windows1252 {
		return decodeAs(raw, windows1252)
	}
	return text, format, err
}
