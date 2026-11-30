package term

import (
	"bytes"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

const maxOSCTitleBytes = 64 * 1024

// oscTitleStream 保留 OSC 0/2 标题里的 UTF-8；下游解析器会把续字节 0x9C 误当作 ST。
type oscTitleStream struct {
	terminal *Term
	prefix   [3]byte
	prefixN  int
	active   bool
	payload  []byte
	utf8Left int
	overflow bool
}

func (stream *oscTitleStream) write(data []byte) {
	stream.terminal.screenMu.Lock()
	defer stream.terminal.screenMu.Unlock()
	defer func() { stream.terminal.ver++ }()
	if stream.prefixN > 0 {
		data = append(stream.prefix[:stream.prefixN:stream.prefixN], data...)
		stream.prefixN = 0
	}
	for len(data) > 0 {
		if stream.active {
			data = stream.readTitle(data)
			continue
		}
		start := oscTitleStart(data)
		if start < 0 {
			_, _ = stream.terminal.em.Write(data)
			return
		}
		if len(data)-start < 4 {
			_, _ = stream.terminal.em.Write(data[:start])
			stream.prefixN = copy(stream.prefix[:], data[start:])
			return
		}
		_, _ = stream.terminal.em.Write(data[:start+2])
		stream.active = true
		data = data[start+4:]
	}
}

func oscTitleStart(data []byte) int {
	for from := 0; from < len(data); {
		upcoming := bytes.Index(data[from:], []byte("\x1b]"))
		if upcoming < 0 {
			if data[len(data)-1] == ansi.ESC {
				return len(data) - 1
			}
			break
		}
		start := from + upcoming
		rest := data[start+2:]
		if len(rest) == 0 || (rest[0] == '0' || rest[0] == '2') && (len(rest) == 1 || rest[1] == ';') {
			return start
		}
		from = start + 2
	}
	return -1
}

func (stream *oscTitleStream) readTitle(data []byte) []byte {
	for index, code := range data {
		cancel := code == ansi.CAN || code == ansi.SUB
		if cancel || code == ansi.BEL || code == ansi.ESC || code == ansi.ST && stream.utf8Left == 0 {
			if !cancel && !stream.overflow && utf8.Valid(stream.payload) {
				stream.terminal.setTitle(string(stream.payload))
			}
			stream.payload = stream.payload[:0]
			stream.active, stream.overflow, stream.utf8Left = false, false, 0
			return data[index:]
		}
		if code < ansi.SP {
			continue
		}
		switch {
		case code >= 0xc2 && code <= 0xdf:
			stream.utf8Left = 1
		case code >= 0xe0 && code <= 0xef:
			stream.utf8Left = 2
		case code >= 0xf0 && code <= 0xf4:
			stream.utf8Left = 3
		case code >= 0x80 && code <= 0xbf:
			stream.utf8Left = max(0, stream.utf8Left-1)
		default:
			stream.utf8Left = 0
		}
		if len(stream.payload) < maxOSCTitleBytes {
			stream.payload = append(stream.payload, code)
		} else {
			stream.overflow = true
		}
	}
	return nil
}
